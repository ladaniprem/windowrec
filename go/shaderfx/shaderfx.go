// Package shaderfx ports the pure-CPU parts of
// crates/compositor/src/shader_fx.rs: parameter packing, keyframe sampling,
// spring easing, active-effect filtering, bounds, cache hashing and eviction.
// WGSL/HLSL/MSL compilation stays in the native layer.
package shaderfx

import (
	"hash/fnv"
	"math"
	"sort"

	"windowrec.local/compositor/regions"
	"windowrec.local/compositor/scene"
)

// Contract is the shader-effect contract version this compiler knows.
const Contract uint32 = 1

// ParamsSource generates the FxParams struct and binding from declarations.
func ParamsSource(params []scene.ShaderParamDecl) string {
	out := "struct FxParams {\n"
	if len(params) == 0 {
		out += "    unused: f32,\n"
	}
	for _, p := range params {
		out += "    " + p.Name + ": " + p.Type.WGSL() + ",\n"
	}
	out += "};\n@group(0) @binding(3) var<uniform> params: FxParams;\n"
	return out
}

// SourceHash hashes contract, code, params and image presence (deterministic
// FNV-1a in Go; the Rust DefaultHasher value is not an external contract).
func SourceHash(effect scene.SceneShaderEffect) uint64 {
	h := fnv.New64a()
	write := func(s string) { _, _ = h.Write([]byte(s)); _, _ = h.Write([]byte{0}) }
	write(string(rune(effect.Contract)))
	write(effect.Code)
	for _, p := range effect.Params {
		write(p.Name)
		write(string(p.Type))
	}
	if effect.Image != nil {
		write("img")
	}
	return h.Sum64()
}

// EvictionVictim picks the least-recently-used cache entry the scene does not
// use; ok is false if every entry is shown.
func EvictionVictim(entries map[uint64]uint64, effects []scene.SceneShaderEffect) (uint64, bool) {
	shown := make(map[uint64]bool, len(effects))
	for _, e := range effects {
		shown[SourceHash(e)] = true
	}
	type kv struct{ key, used uint64 }
	var candidates []kv
	for key, used := range entries {
		if !shown[key] {
			candidates = append(candidates, kv{key, used})
		}
	}
	if len(candidates) == 0 {
		return 0, false
	}
	sort.Slice(candidates, func(i, j int) bool { return candidates[i].used < candidates[j].used })
	return candidates[0].key, true
}

// ActiveEffects returns effects active at source time t.
func ActiveEffects(effects []scene.SceneShaderEffect, t float32) []*scene.SceneShaderEffect {
	var out []*scene.SceneShaderEffect
	for i := range effects {
		if t >= float32(effects[i].StartSec) && t < float32(effects[i].EndSec) {
			out = append(out, &effects[i])
		}
	}
	return out
}

// Bounds returns the (x, y, w, h) bounding box of a quad in output uv.
func Bounds(corners [4][2]float32) [4]float32 {
	x0, y0 := float32(math.MaxFloat32), float32(math.MaxFloat32)
	x1, y1 := float32(-math.MaxFloat32), float32(-math.MaxFloat32)
	for _, c := range corners {
		x0 = min32(x0, c[0])
		y0 = min32(y0, c[1])
		x1 = max32(x1, c[0])
		y1 = max32(y1, c[1])
	}
	return [4]float32{x0, y0, x1 - x0, y1 - y0}
}

// SampleTrack returns the value of a keyframe track at t (seconds since the
// pill start): holds before the first and after the last, interpolates between
// two, component by component, using the first keyframe's curve.
func SampleTrack(track []scene.ShaderKeyframe, t float32) []float32 {
	if len(track) == 0 {
		return nil
	}
	i := -1
	for k := len(track) - 1; k >= 0; k-- {
		if track[k].AtSec <= t {
			i = k
			break
		}
	}
	if i < 0 {
		return track[0].Value.Floats()
	}
	a := track[i]
	if i+1 >= len(track) {
		return a.Value.Floats()
	}
	b := track[i+1]
	span := b.AtSec - a.AtSec
	if a.Hold || span <= 0 {
		return a.Value.Floats()
	}
	x := clamp01((t - a.AtSec) / span)
	var k float32
	switch {
	case a.Bezier != nil:
		k = regions.CubicBezier(a.Bezier[0], a.Bezier[1], a.Bezier[2], a.Bezier[3], x)
	case a.Spring != nil:
		k = springValue(*a.Spring, x)
	default:
		k = x
	}
	from, to := a.Value.Floats(), b.Value.Floats()
	out := make([]float32, 0, minInt(len(from), len(to)))
	for idx := 0; idx < len(from) && idx < len(to); idx++ {
		out = append(out, from[idx]+(to[idx]-from[idx])*k)
	}
	return out
}

// springValue is a spring on [0,1]: critical when bounce is 0, underdamped
// (zeta = 1-bounce) at the same omega, with the end error corrected linearly.
func springValue(bounce, t float32) float32 {
	zeta := 1.0 - clamp32(bounce, 0, 0.9)
	if zeta >= 0.999 {
		return regions.EaseSpring(t)
	}
	w := regions.SpringOmegaT
	wd := w * sqrt32(1.0-zeta*zeta)
	x := func(t float32) float32 {
		return 1.0 - exp32(-zeta*w*t)*(cos32(wd*t)+zeta*w/wd*sin32(wd*t))
	}
	return x(t) + (1.0-x(1.0))*t
}

// PackParams packs the region parameters like the generated FxParams struct
// (WGSL alignment rules) in 4-byte words. Missing values are 0; an animated
// parameter takes its track value at regionSec.
func PackParams(effect scene.SceneShaderEffect, regionSec float32) []float32 {
	var words []float32
	offset := 0
	for _, p := range effect.Params {
		size, align := p.Type.SizeAlign()
		offset = (offset + align - 1) / align * align
		end := offset + size
		need := end / 4
		if len(words) < need {
			words = append(words, make([]float32, need-len(words))...)
		}
		value := []float32{}
		if track, ok := effect.Animate[p.Name]; ok && len(track) > 0 {
			value = SampleTrack(track, regionSec)
		} else if v, ok := effect.Values[p.Name]; ok {
			value = v.Floats()
		}
		for i := 0; i < len(value) && i < size/4; i++ {
			words[offset/4+i] = value[i]
		}
		offset = end
	}
	total := (offset + 15) / 16 * 4
	if total < 4 {
		total = 4
	}
	if len(words) < total {
		words = append(words, make([]float32, total-len(words))...)
	}
	return words
}

func clamp01(v float32) float32 { return min32(max32(v, 0), 1) }
func clamp32(v, lo, hi float32) float32 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
func min32(a, b float32) float32 {
	if a < b {
		return a
	}
	return b
}
func max32(a, b float32) float32 {
	if a > b {
		return a
	}
	return b
}
func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
func sqrt32(v float32) float32 { return float32(math.Sqrt(float64(v))) }
func exp32(v float32) float32  { return float32(math.Exp(float64(v))) }
func cos32(v float32) float32  { return float32(math.Cos(float64(v))) }
func sin32(v float32) float32  { return float32(math.Sin(float64(v))) }
