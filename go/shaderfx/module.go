package shaderfx

import (
	"fmt"
	"math"

	"windowrec.local/compositor/framegeometry"
	"windowrec.local/compositor/scene"
)

const (
	MaxImageSide                  = 4096
	ImageCache                    = 16
	MaxClicks                     = 4
	ClickWindowS          float32 = 2.0
	MaxIterationsPerPixel         = 4096
	ParamsBufferBytes             = 32 * 16
)

// ModuleSource is the complete module naga compiles: the agent's code first so its
// line numbers stay in errors, then FxParams, the v1 prelude, and the image prelude
// when the effect has an image.
func ModuleSource(user string, params []scene.ShaderParamDecl, image bool) string {
	imagePrelude := ""
	if image {
		imagePrelude = PreludeImage
	}
	return user + "\n" + ParamsSource(params) + PreludeV1 + imagePrelude
}

var reservedParamNames = map[string]bool{"unused": true}

// CheckParams validates parameter declarations like the Rust compiler: snake_case,
// lowercase first letter, at most 32 chars, no reserved or duplicate names.
func CheckParams(params []scene.ShaderParamDecl) error {
	seen := make(map[string]bool, len(params))
	for _, p := range params {
		valid := len(p.Name) <= 32 && len(p.Name) > 0
		if valid {
			first := p.Name[0]
			if first < 'a' || first > 'z' {
				valid = false
			}
			for i := 0; i < len(p.Name); i++ {
				c := p.Name[i]
				if !((c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '_') {
					valid = false
					break
				}
			}
		}
		if !valid {
			return fmt.Errorf("parameter `%s`: names are snake_case, a-z first, at most 32 characters", p.Name)
		}
		if reservedParamNames[p.Name] || seen[p.Name] {
			return fmt.Errorf("parameter `%s` is declared twice or reserved", p.Name)
		}
		seen[p.Name] = true
	}
	return nil
}

// FootageCopyPx is the resolution of the footage copy for `footage()`: the
// content cut at the texture resolution, clamped to 1..4096 per side.
func FootageCopyPx(contentCut [4]float32, texPx [2]float32) (uint32, uint32) {
	side := func(a, b, px float32) uint32 {
		v := math.Round(float64(math.Abs(float64(b-a))) * float64(px))
		if v < 1 {
			v = 1
		}
		if v > 4096 {
			v = 4096
		}
		return uint32(v)
	}
	return side(contentCut[0], contentCut[2], texPx[0]), side(contentCut[1], contentCut[3], texPx[1])
}

// FxContext is the `ctx` constant buffer layout (208 bytes).
type FxContext struct {
	Resolution     [2]float32
	Time           float32
	Aspect         float32
	Region         [4]float32
	Cursor         [4]float32
	Clicks         [MaxClicks][4]float32
	Footage        [4]float32
	Camera         [4]float32
	FootageCorners [2][4]float32
	FootageAspect  float32
	FootageWarp    float32
	Pad            [2]float32
	Image          [4]float32
}

// WithImage sets the effect image dimensions in the context.
func (c FxContext) WithImage(width, height uint32) FxContext {
	w, h := float32(width), float32(height)
	c.Image = [4]float32{w, h, w / float32(math.Max(float64(h), 1)), 1}
	return c
}

// FxClick is a recent click seen by effects: point in output uv and age seconds.
type FxClick struct {
	Point [2]float32
	Age   float32
}

// FxFrameInputs is what the cursor plan and frame geometry give effects.
type FxFrameInputs struct {
	Cursor        *[2]float32
	Clicks        []FxClick
	Footage       framegeometry.FootageQuad
	FootageAspect float32
	Camera        *[4]float32
}

// Tier is the indicative cost tier of an effect (never a refusal).
type Tier int

const (
	TierLight Tier = iota
	TierMedium
	TierHeavy
	TierVeryHeavy
)

// TierOf maps frame reads per pixel to a tier.
func TierOf(frameReads uint64) Tier {
	switch {
	case frameReads <= 8:
		return TierLight
	case frameReads <= 32:
		return TierMedium
	case frameReads <= 128:
		return TierHeavy
	default:
		return TierVeryHeavy
	}
}

// Name returns the tier string name.
func (t Tier) Name() string {
	switch t {
	case TierLight:
		return "light"
	case TierMedium:
		return "medium"
	case TierHeavy:
		return "heavy"
	default:
		return "very-heavy"
	}
}

// EffectReport is what validation knows about an accepted effect.
type EffectReport struct {
	FrameReads uint64
	Iterations uint64
	Tier       Tier
}

// Region returns ctx.region: progress over the whole pill in programme time when the
// app supplies it, otherwise over the fragment in source time.
func Region(effect scene.SceneShaderEffect, sourceT, programmeT float32) [4]float32 {
	var start, end, now float64
	if effect.ProgrammeStartSec != nil && effect.ProgrammeEndSec != nil {
		start, end, now = *effect.ProgrammeStartSec, *effect.ProgrammeEndSec, float64(programmeT)
	} else {
		start, end, now = effect.StartSec, effect.EndSec, float64(sourceT)
	}
	span := math.Max(end-start, 1e-6)
	since := math.Max(now-start, 0)
	return [4]float32{
		float32(clampF64(since/span, 0, 1)),
		float32(span),
		float32(since),
		0,
	}
}

// Context builds the FxContext for an effect at a frame.
func Context(effect scene.SceneShaderEffect, sourceT, programmeT float32, resolution [2]float32, inputs FxFrameInputs) FxContext {
	tl, tr, br, bl := inputs.Footage.Corners[0], inputs.Footage.Corners[1], inputs.Footage.Corners[2], inputs.Footage.Corners[3]
	var clicks [MaxClicks][4]float32
	for i := 0; i < len(inputs.Clicks) && i < MaxClicks; i++ {
		c := inputs.Clicks[i]
		clicks[i] = [4]float32{c.Point[0], c.Point[1], c.Age, 1}
	}
	cursor := [4]float32{}
	if inputs.Cursor != nil {
		cursor = [4]float32{inputs.Cursor[0], inputs.Cursor[1], 1, 0}
	}
	camera := [4]float32{}
	if inputs.Camera != nil {
		camera = *inputs.Camera
	}
	warp := float32(0)
	if inputs.Footage.Projective {
		warp = 1
	}
	return FxContext{
		Resolution: resolution,
		Time:       programmeT,
		Aspect:     resolution[0] / maxF32(resolution[1], 1),
		Region:     Region(effect, sourceT, programmeT),
		Cursor:     cursor,
		Clicks:     clicks,
		Footage:    Bounds(inputs.Footage.Corners),
		Camera:     camera,
		FootageCorners: [2][4]float32{
			{tl[0], tl[1], tr[0], tr[1]},
			{br[0], br[1], bl[0], bl[1]},
		},
		FootageAspect: inputs.FootageAspect,
		FootageWarp:   warp,
	}
}

func clampF64(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func maxF32(a, b float32) float32 {
	if a > b {
		return a
	}
	return b
}
