package framegeometry

import (
	"math"
	"sort"

	"windowrec.local/compositor/cursor"
	"windowrec.local/compositor/regions"
)

// LayerCB is the per-layer constant block (176 bytes in the native layout).
type LayerCB struct {
	Dst      [4]float32
	Src      [4]float32
	QuadPx   [2]float32
	RadiusPx float32
	Mode     float32
	Color    [4]float32
	Fx       [4]float32
	SrcPrev  [4]float32
	DstPrev  [4]float32
	Mb       [4]float32
	TrailA   [4]float32
	TrailB   [4]float32
	TrailMb  [4]float32
}

// NeedsModels reports whether the layer needs the models shader variant.
func (cb LayerCB) NeedsModels() bool {
	return (cb.Mode > 14.5 && cb.Mode < 17.5) || (cb.Mode > 18.5 && cb.Mode < 19.5)
}

// CachedPremulBlit builds a cached pre-multiplied quad blit (mode 20).
func CachedPremulBlit(dst, clip [4]float32, alpha float32) LayerCB {
	return LayerCB{
		Dst:     dst,
		Src:     [4]float32{0, 0, 1, 1},
		Mode:    20,
		Color:   [4]float32{1, 1, 1, alpha},
		DstPrev: clip,
	}
}

// CursorSculptGroup maps a sculpted cursor id to its shader specialization group.
func CursorSculptGroup(sculptID float32) int {
	id := int(math.Round(float64(sculptID)))
	if id <= 0 {
		return 0
	}
	switch (id - 1) / 2 {
	case 1:
		return 2
	case 3:
		return 3
	case 5:
		return 4
	default:
		return 1
	}
}

// CursorPlacement is where the cursor is drawn and in which frame.
type CursorPlacement struct {
	Tilted   bool
	Center   [2]float32 // Upright: output 0..1 centre
	PlanePt  [2]float32 // Tilted: pivot 0..1 in the plane
	Quad     regions.TiltedQuad
	CenterPx [2]float32 // Tilted: plane centre in output px (quad corners are relative)
	ScreenPx [2]float32 // Tilted: untitled screen rect size in px
	RenderPx [2]float32 // Tilted: render target size in px
}

// UprightPlacement is an upright cursor placement at center.
func UprightPlacement(center [2]float32) CursorPlacement {
	return CursorPlacement{Center: center}
}

// Lerp interpolates between two placements (for motion-blur trail copies).
func (p CursorPlacement) Lerp(other CursorPlacement, f float32) CursorPlacement {
	if p.Tilted && other.Tilted {
		var out CursorPlacement
		out.Tilted = true
		out.PlanePt = [2]float32{lerpF(p.PlanePt[0], other.PlanePt[0], f), lerpF(p.PlanePt[1], other.PlanePt[1], f)}
		q := p.Quad
		qb := other.Quad
		for i := 0; i < 4; i++ {
			q.Corners[i] = [2]float32{
				lerpF(p.Quad.Corners[i][0], qb.Corners[i][0], f),
				lerpF(p.Quad.Corners[i][1], qb.Corners[i][1], f),
			}
		}
		q.Scale = lerpF(p.Quad.Scale, qb.Scale, f)
		q.DepthK = [2]float32{lerpF(p.Quad.DepthK[0], qb.DepthK[0], f), lerpF(p.Quad.DepthK[1], qb.DepthK[1], f)}
		for i := 0; i < 3; i++ {
			q.Rot[i] = lerpF(p.Quad.Rot[i], qb.Rot[i], f)
		}
		q.Perspective = lerpF(p.Quad.Perspective, qb.Perspective, f)
		q.Offset = [2]float32{lerpF(p.Quad.Offset[0], qb.Offset[0], f), lerpF(p.Quad.Offset[1], qb.Offset[1], f)}
		q.Projective = p.Quad.Projective
		q.Lamp = p.Quad.Lamp
		out.Quad = q
		out.CenterPx = [2]float32{lerpF(p.CenterPx[0], other.CenterPx[0], f), lerpF(p.CenterPx[1], other.CenterPx[1], f)}
		out.ScreenPx = [2]float32{lerpF(p.ScreenPx[0], other.ScreenPx[0], f), lerpF(p.ScreenPx[1], other.ScreenPx[1], f)}
		out.RenderPx = p.RenderPx
		return out
	}
	a := p.UprightCenter()
	b := other.UprightCenter()
	return CursorPlacement{Center: [2]float32{a[0] + (b[0]-a[0])*f, a[1] + (b[1]-a[1])*f}}
}

// UprightCenter returns the output-space centre regardless of placement kind.
func (p CursorPlacement) UprightCenter() [2]float32 {
	if !p.Tilted {
		return p.Center
	}
	px, py := p.Quad.PointPx(p.PlanePt[0], p.PlanePt[1])
	return [2]float32{(p.CenterPx[0] + px) / p.RenderPx[0], (p.CenterPx[1] + py) / p.RenderPx[1]}
}

// CursorSpriteDst returns the sprite rect keeping hotspot on the designated pixel.
func CursorSpriteDst(center [2]float32, w, h float32, hotspot [2]float32) [4]float32 {
	return [4]float32{center[0] - w*hotspot[0], center[1] - h*hotspot[1], w, h}
}

// CursorSpriteCB builds the cursor sprite LayerCB (mode 7 upright, mode 13 tilted).
func CursorSpriteCB(placement CursorPlacement, spritePx, hotspot [2]float32, alpha float32, clip [4]float32, renderPx [2]float32) LayerCB {
	pw, ph := spritePx[0], spritePx[1]
	rw, rh := renderPx[0], renderPx[1]
	if !placement.Tilted {
		return LayerCB{
			Dst:   CursorSpriteDst(placement.Center, pw/rw, ph/rh, hotspot),
			Src:   [4]float32{0, 0, 1, 1},
			Mode:  7,
			Color: [4]float32{1, 1, 1, alpha},
			Fx:    clip,
		}
	}
	wf := pw / placement.ScreenPx[0]
	hf := ph / placement.ScreenPx[1]
	x0 := placement.PlanePt[0] - hotspot[0]*wf
	y0 := placement.PlanePt[1] - hotspot[1]*hf
	fxs := [4][2]float32{{x0, y0}, {x0 + wf, y0}, {x0 + wf, y0 + hf}, {x0, y0 + hf}}
	var corners [4][2]float32
	minX, maxX := float32(math.MaxFloat32), float32(-math.MaxFloat32)
	minY, maxY := float32(math.MaxFloat32), float32(-math.MaxFloat32)
	for i, c := range fxs {
		px, py := placement.Quad.PointPx(c[0], c[1])
		x, y := placement.CenterPx[0]+px, placement.CenterPx[1]+py
		corners[i] = [2]float32{x, y}
		if x < minX {
			minX = x
		}
		if x > maxX {
			maxX = x
		}
		if y < minY {
			minY = y
		}
		if y > maxY {
			maxY = y
		}
	}
	bw := float32(math.Max(float64(maxX-minX), 1))
	bh := float32(math.Max(float64(maxY-minY), 1))
	local := func(c [2]float32) [2]float32 { return [2]float32{c[0] - minX, c[1] - minY} }
	tl := local(corners[0])
	tr := local(corners[1])
	br := local(corners[2])
	bl := local(corners[3])
	return LayerCB{
		Dst:     [4]float32{minX / rw, minY / rh, bw / rw, bh / rh},
		QuadPx:  [2]float32{bw, bh},
		Mode:    13,
		Color:   [4]float32{1, 1, 1, alpha},
		Fx:      [4]float32{tl[0], tl[1], tr[0], tr[1]},
		SrcPrev: [4]float32{br[0], br[1], bl[0], bl[1]},
		DstPrev: clip,
		Mb:      [4]float32{placement.Quad.WarpFlag(), 0, 0, 0},
	}
}

func lerpF(a, b, t float32) float32 { return a + (b-a)*t }

// Cursor pose-model constants (mirror of the shader constants).
const (
	ModelBevel          = 0.045
	ModelHover          = 0.35
	ModelLeadS          = 0.3
	ModelLift           = 0.4
	ModelDiveS          = 0.12
	ModelHoldS          = 0.08
	ModelReleaseS       = 0.14
	ModelOvershoot      = 0.15
	ModelSettleS        = 0.2
	ModelPitchIdleDeg   = 18.0
	ModelPitchDiveDeg   = 8.0
	ModelPitchLiftDeg   = 5.0
	ModelClickBounceRef = 1.0
	ModelYawMaxDeg      = 25.0
	ModelYawSpeed       = 0.8
	ModelYawHalfWindowS = 0.1
	ModelAimS           = 0.3
	ModelPointingLo     = 0.3
	ModelPointingHi     = 0.75
	ModelSoftness       = 6.0
	ModelShadowPad      = 0.45
	ModelContactRadius  = 0.12
	ImpactDelayS        = 0.0495
	ImpactS             = 0.4
	ImpactExtent        = 0.7
)

// ModelLight is the model-space light direction.
var ModelLight = [3]float32{-0.4194, -0.5792, 0.6990}

// ModelBox returns the sprite bounding box over its full thickness.
func (s SpriteShape) ModelBox() ([3]float32, [3]float32) {
	o := s.Origin()
	return [3]float32{o[0], o[1], -s.Thick},
		[3]float32{o[0] + s.Size[0], o[1] + s.Size[1], s.MaxHeight}
}

// ContactLift is the hotspot-top height when the lowest point of the model pitched by
// pitch just touches the plane.
func (s SpriteShape) ContactLift(pitch float32) float32 {
	yTop := (s.Top - s.Hotspot[1]) * s.Size[1]
	return s.Thick*float32(math.Cos(float64(pitch))) - yTop*float32(math.Sin(float64(pitch)))
}

// PointingFactor is how much the sprite points, from its hotspot alone (0..1).
func PointingFactor(hotspot [2]float32) float32 {
	r := 2 * math.Max(math.Abs(float64(hotspot[0]-0.5)), math.Abs(float64(hotspot[1]-0.5)))
	u := clamp(float32((r-float64(ModelPointingLo))/float64(ModelPointingHi-ModelPointingLo)), 0, 1)
	return u * u * (3 - 2*u)
}

// CursorPose is the modelled cursor pose at one instant.
type CursorPose struct {
	Clearance float32
	Pitch     float32
	Yaw       float32
}

func smoothstepF(x float32) float32 {
	u := clamp(x, 0, 1)
	return u * u * (3 - 2*u)
}

func clickHeight(tau, s float32) float32 {
	top := float32(ModelHover + ModelLift*(1+float64(s))*0.5)
	over := float32(ModelHover + ModelOvershoot*float64(s))
	dive := float32(ModelDiveS * (1.2 - 0.2*math.Max(float64(s), 1)))
	release := float32(ModelHoldS + ModelReleaseS)
	var full float32
	switch {
	case tau < -dive:
		full = float32(ModelHover) + (top-float32(ModelHover))*smoothstepF((tau+float32(ModelLeadS))/(float32(ModelLeadS)-dive))
	case tau < 0:
		u := (tau + dive) / dive
		full = top * (1 - u*u)
	case tau < float32(ModelHoldS):
		full = 0
	case tau < release:
		u := 1 - (tau-float32(ModelHoldS))/float32(ModelReleaseS)
		full = over * (1 - u*u)
	default:
		full = over + (float32(ModelHover)-over)*smoothstepF((tau-release)/float32(ModelSettleS))
	}
	return float32(ModelHover) + (full-float32(ModelHover))*float32(math.Min(float64(s), 1))
}

// CursorPoseAt evaluates the pure pose function at t.
func CursorPoseAt(track *cursor.CursorTrack, t, clickBounce, pointing float32) CursorPose {
	strength := clamp(clickBounce/ModelClickBounceRef, 0, 2)
	near := make([]float32, 0, 2)
	if tc, ok := track.LastClickAt(t); ok {
		near = append(near, tc)
	}
	if cs := track.ClicksBetween(t, t+ModelLeadS); len(cs) > 0 {
		near = append(near, cs[0])
	}
	var lift, press float32
	for _, tc := range near {
		dh := clickHeight(t-tc, strength) - float32(ModelHover)
		lift = float32(math.Max(float64(lift), float64(dh)))
		press = float32(math.Max(float64(press), float64(-dh/float32(ModelHover))))
	}
	clearance := (float32(ModelHover) + lift) * (1 - press)
	dh := clearance - float32(ModelHover)
	var tilt float32
	if dh < 0 {
		tilt = -dh / float32(ModelHover) * float32(ModelPitchDiveDeg) * strength
	} else {
		tilt = -dh / float32(ModelLift) * float32(ModelPitchLiftDeg)
	}
	pitch := pointing * float32((float64(ModelPitchIdleDeg)+float64(tilt))*math.Pi/180)

	h := float32(ModelYawHalfWindowS)
	var v float32
	ax, _, oka := track.FollowAt(t - h)
	bx, _, okb := track.FollowAt(t + h)
	if oka && okb {
		v = (bx - ax) / (2 * h)
	}
	aim := float32(math.Min(float64(strength), 1))
	if hx, _, ok := track.FollowAt(t); ok {
		for _, c := range track.ClicksWithPoints(t-regions.ClickImpactWindowS, t+ModelAimS) {
			w := 1 - smoothstepF((t-c.T)/regions.ClickImpactWindowS)
			if c.T > t {
				w = smoothstepF(1 - (c.T-t)/ModelAimS)
			}
			v += aim * w * (c.Point[0] - hx) / ModelAimS
		}
	}
	yaw := pointing * float32(ModelYawMaxDeg*math.Pi/180) * float32(math.Tanh(float64(v/ModelYawSpeed)))
	return CursorPose{Clearance: clearance, Pitch: pitch, Yaw: yaw}
}

// Impact is the click impact ring and pressure spot parameters.
type Impact struct {
	RingR float32
	RingW float32
	RingA float32
	HaloA float32
	SpotR float32
	SpotA float32
}

// ImpactAt evaluates the click impact at age seconds after the click.
func ImpactAt(age, strength float32) (Impact, bool) {
	u := (age - ImpactDelayS) / ImpactS
	if !(u >= 0 && u < 1) {
		return Impact{}, false
	}
	smooth := func(a, b, x float32) float32 {
		v := clamp((x-a)/(b-a), 0, 1)
		return v * v * (3 - 2*v)
	}
	grow := 1 - float32(math.Pow(float64(1-u), 3))
	st := float32(math.Min(float64(strength), 1))
	fade := float32(math.Pow(float64(1-u), 2)) * smooth(0, 0.05, u) * st
	return Impact{
		RingR: 0.12 + 0.68*grow,
		RingW: 0.05 * (1 - 0.5*grow),
		RingA: 0.9 * fade,
		HaloA: 0.3 * fade,
		SpotR: 0.3,
		SpotA: 0.3 * (1 - smooth(0, 0.45, u)) * smooth(0, 0.05, u) * st,
	}, true
}

// CursorTapWeight is the normalized motion-blur tap weight (0.25 tail .. 1 head).
func CursorTapWeight(k, taps uint32) float32 {
	if taps <= 1 {
		return 1
	}
	t := float32(k) / float32(taps-1)
	ramp := 0.25 + 0.75*t
	sum := float32(taps) * 0.625
	return ramp / sum
}

// LruEntry is one texture-cache entry (key, bytes, usage tick).
type LruEntry struct {
	Key   string
	Bytes uint64
	Tick  uint64
}

// LruEvictions returns keys to evict to get under budget, LRU first. Entries
// touched at or after protectFrom are untouchable.
func LruEvictions(entries []LruEntry, budget, protectFrom uint64) []string {
	var total uint64
	for _, e := range entries {
		total += e.Bytes
	}
	if total <= budget {
		return nil
	}
	cands := make([]LruEntry, 0, len(entries))
	for _, e := range entries {
		if e.Tick < protectFrom {
			cands = append(cands, e)
		}
	}
	sort.SliceStable(cands, func(i, j int) bool { return cands[i].Tick < cands[j].Tick })
	var out []string
	for _, e := range cands {
		if total <= budget {
			break
		}
		total -= e.Bytes
		out = append(out, e.Key)
	}
	return out
}
