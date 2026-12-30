package scene

// Layout-related scene types, ported from crates/compositor/src/scene.rs.
// Covers SceneRect, ResolvedClipLayout, SceneLayoutRegion.Sample, SceneLayout
// anchor fractions, and Scene.LayoutAt/ScreenTurned.

// SceneRect is a normalised 0..1 rect of the output frame: x,y top-left; width,height.
type SceneRect struct {
	X      float32 `json:"x"`
	Y      float32 `json:"y"`
	Width  float32 `json:"width"`
	Height float32 `json:"height"`
}

// WebcamPosition is a normalised 0..1 webcam centre.
type WebcamPosition struct {
	Cx float32 `json:"cx"`
	Cy float32 `json:"cy"`
}

// ResolvedClipLayout is the half of the layout that depends on the source shape,
// resolved for one clip.
type ResolvedClipLayout struct {
	ScreenRect       SceneRect  `json:"screenRect"`
	WebcamRect       *SceneRect `json:"webcamRect"`
	ScreenRadiusFrac *float32   `json:"screenRadiusFrac"`
	WebcamRadiusFrac *float32   `json:"webcamRadiusFrac"`
	WebcamShape      *string    `json:"webcamShape"`
	ScreenCover      bool       `json:"screenCover"`
}

// SceneLayoutRegion is one source-time fragment of the layout partition.
type SceneLayoutRegion struct {
	ClipIndex              int                 `json:"clipIndex"`
	StartSec               float32             `json:"startSec"`
	EndSec                 float32             `json:"endSec"`
	Preset                 string              `json:"preset"`
	Layout                 ResolvedClipLayout  `json:"layout"`
	WebcamReactiveZoom     bool                `json:"webcamReactiveZoom"`
	FromLayout             *ResolvedClipLayout `json:"fromLayout"`
	FromPreset             *string             `json:"fromPreset"`
	FromWebcamReactiveZoom *bool               `json:"fromWebcamReactiveZoom"`
	KeepScreenClipFromSec  *float32            `json:"keepScreenClipFromSec"`
	TransitionStartSec     float32             `json:"transitionStartSec"`
	TransitionSec          float32             `json:"transitionSec"`
}

// SampledLayout is the interpolated layout state at one time.
type SampledLayout struct {
	Preset                string
	Layout                ResolvedClipLayout
	FromLayout            *ResolvedClipLayout
	HardCut               bool
	Progress              float32
	ScreenCoverMix        float32
	WebcamReactiveZoom    float32
	WebcamShadow          float32
	KeepScreenClipFromSec *float32
}

// Sample interpolates the region's layout at time t.
func (r SceneLayoutRegion) Sample(t float32) SampledLayout {
	linear := float32(1.0)
	if r.FromLayout != nil && r.TransitionSec > 0 {
		linear = clampF((t-r.TransitionStartSec)/r.TransitionSec, 0, 1)
	}
	progress := linear * linear * (3 - 2*linear)
	mix := func(a, b float32) float32 {
		if progress <= 0 {
			return a
		}
		if progress >= 1 {
			return b
		}
		return a + (b-a)*progress
	}
	enabled := func(on bool) float32 {
		if on {
			return 1
		}
		return 0
	}
	shadow := func(preset string) float32 {
		if preset == "picture-in-picture" {
			return 1
		}
		return 0
	}
	layout := r.Layout
	screenCoverMix := enabled(layout.ScreenCover)
	reactive := enabled(r.WebcamReactiveZoom)
	webcamShadow := shadow(r.Preset)
	if from := r.FromLayout; from != nil {
		screenCoverMix = mix(enabled(from.ScreenCover), screenCoverMix)
		fromReactive := r.WebcamReactiveZoom
		if r.FromWebcamReactiveZoom != nil {
			fromReactive = *r.FromWebcamReactiveZoom
		}
		reactive = mix(enabled(fromReactive), reactive)
		fromPreset := r.Preset
		if r.FromPreset != nil {
			fromPreset = *r.FromPreset
		}
		webcamShadow = mix(shadow(fromPreset), webcamShadow)
		if linear < 1 {
			rect := func(a, b SceneRect) SceneRect {
				return SceneRect{
					X: mix(a.X, b.X), Y: mix(a.Y, b.Y),
					Width: mix(a.Width, b.Width), Height: mix(a.Height, b.Height),
				}
			}
			collapsed := func(rc SceneRect) SceneRect {
				return SceneRect{X: rc.X + rc.Width/2, Y: rc.Y + rc.Height/2}
			}
			layout.ScreenRect = rect(from.ScreenRect, layout.ScreenRect)
			switch {
			case from.WebcamRect != nil && layout.WebcamRect != nil:
				w := rect(*from.WebcamRect, *layout.WebcamRect)
				layout.WebcamRect = &w
			case from.WebcamRect == nil && layout.WebcamRect != nil:
				w := rect(collapsed(*layout.WebcamRect), *layout.WebcamRect)
				layout.WebcamRect = &w
			case from.WebcamRect != nil && layout.WebcamRect == nil:
				w := rect(*from.WebcamRect, collapsed(*from.WebcamRect))
				layout.WebcamRect = &w
			}
			layout.ScreenCover = from.ScreenCover || layout.ScreenCover
			switch {
			case from.WebcamRect != nil && r.Layout.WebcamRect == nil:
				layout.WebcamRadiusFrac = from.WebcamRadiusFrac
			case from.WebcamRect == nil && r.Layout.WebcamRect != nil:
				layout.WebcamRadiusFrac = r.Layout.WebcamRadiusFrac
			default:
				a, b := float32(0), float32(0)
				if from.WebcamRadiusFrac != nil {
					a = *from.WebcamRadiusFrac
				}
				if layout.WebcamRadiusFrac != nil {
					b = *layout.WebcamRadiusFrac
				}
				m := mix(a, b)
				layout.WebcamRadiusFrac = &m
			}
			rectShape := "rectangle"
			layout.WebcamShape = &rectShape
		}
	}
	return SampledLayout{
		Preset:                r.Preset,
		Layout:                layout,
		FromLayout:            r.FromLayout,
		HardCut:               r.FromLayout == nil || r.TransitionSec <= 0,
		KeepScreenClipFromSec: r.KeepScreenClipFromSec,
		Progress:              progress,
		ScreenCoverMix:        screenCoverMix,
		WebcamReactiveZoom:    reactive,
		WebcamShadow:          webcamShadow,
	}
}

// SceneLayout is the camera placement (preset + settings).
type SceneLayout struct {
	Preset             string                `json:"preset"`
	WebcamSize         float32               `json:"webcamSize"`
	WebcamShape        string                `json:"webcamShape"`
	WebcamMirror       bool                  `json:"webcamMirror"`
	WebcamPosition     *WebcamPosition       `json:"webcamPosition"`
	WebcamReactiveZoom bool                  `json:"webcamReactiveZoom"`
	WebcamAnchor       *string               `json:"webcamAnchor"`
	WebcamCrop         *SceneCrop            `json:"webcamCrop"`
	WebcamRect         *SceneRect            `json:"webcamRect"`
	ScreenRect         *SceneRect            `json:"screenRect"`
	ScreenRadiusFrac   *float32              `json:"screenRadiusFrac"`
	ScreenCover        bool                  `json:"screenCover"`
	ScreenFollow       bool                  `json:"screenFollow"`
	LayoutByClip       []*ResolvedClipLayout `json:"layoutByClip"`
	WebcamRadiusFrac   *float32              `json:"webcamRadiusFrac"`
}

// WebcamAnchorFractions returns the camera anchor in fractions of its box per
// axis: 0, 0.5 or 1, the share of free room it leaves on one side.
func (l SceneLayout) WebcamAnchorFractions() [2]float32 {
	if l.WebcamAnchor == nil {
		return [2]float32{0.5, 0.5}
	}
	anchor := *l.WebcamAnchor
	side := func(low, high bool) float32 {
		if low {
			return 0
		}
		if high {
			return 1
		}
		return 0.5
	}
	return [2]float32{
		side(hasSuffix(anchor, "left"), hasSuffix(anchor, "right")),
		side(hasPrefix(anchor, "top"), hasPrefix(anchor, "bottom")),
	}
}

// LayoutAt returns the sampled layout region for the active clip at t, if any.
func (s *Scene) LayoutAt(t float32) (SampledLayout, bool) {
	for _, r := range s.LayoutRegions {
		if r.ClipIndex == s.ActiveClipIndex && t >= r.StartSec && t < r.EndSec {
			return r.Sample(t), true
		}
	}
	return SampledLayout{}, false
}

// ScreenTurned reports whether the clip being composed is turned by 180 degrees.
func (s *Scene) ScreenTurned() bool {
	return s.ActiveClipIndex >= 0 && s.ActiveClipIndex < len(s.RotationByClip) &&
		s.RotationByClip[s.ActiveClipIndex] == 180
}

func hasPrefix(s, p string) bool {
	return len(s) >= len(p) && s[:len(p)] == p
}
func hasSuffix(s, p string) bool {
	return len(s) >= len(p) && s[len(s)-len(p):] == p
}
func clampF(v, lo, hi float32) float32 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
