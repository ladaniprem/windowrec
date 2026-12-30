package framegeometry

import (
	"windowrec.local/compositor/config"
	"windowrec.local/compositor/cursor"
	"windowrec.local/compositor/regions"
	"windowrec.local/compositor/scene"
	"windowrec.local/compositor/zoom"
)

// LiveParams are the continuous values driven by the inspector.
type LiveParams struct {
	BgColor           [4]float32
	ShadowScale       float32
	RadiusScale       float32
	Padding           float32
	WebcamSizeScale   float32
	WebcamMirror      bool
	WebcamShape       uint32
	CursorSizeScale   float32
	CursorBounceScale float32
	CursorMotionBlur  float32
	CursorModel3d     bool
	CursorAutoHide    bool
	HasWebcam         bool
}

// DefaultLiveParams reproduces the current default render.
func DefaultLiveParams() LiveParams {
	return LiveParams{
		BgColor:           [4]float32{0.10, 0.11, 0.14, 1.0},
		ShadowScale:       1,
		RadiusScale:       1,
		Padding:           0,
		WebcamSizeScale:   1,
		WebcamMirror:      false,
		WebcamShape:       3,
		CursorSizeScale:   1,
		CursorBounceScale: 1,
		CursorMotionBlur:  0,
		CursorModel3d:     false,
		CursorAutoHide:    false,
		HasWebcam:         true,
	}
}

// LiveParamsFromScene builds the export's one-shot LiveParams from a scene.
func LiveParamsFromScene(s *scene.Scene) LiveParams {
	p := DefaultLiveParams()
	p.ShadowScale = s.Effects.Shadow
	p.Padding = s.Effects.Padding
	p.WebcamSizeScale = s.Layout.WebcamSize
	p.WebcamMirror = s.Layout.WebcamMirror
	p.WebcamShape = WebcamShapeCode(s.Layout.WebcamShape)
	p.CursorSizeScale = s.Cursor.Size
	p.CursorBounceScale = s.Cursor.ClickBounce
	p.CursorMotionBlur = s.Cursor.MotionBlur
	p.CursorModel3d = s.Cursor.Model3d
	p.CursorAutoHide = s.Cursor.AutoHide
	return p
}

// CursorAlpha is the cursor opacity: show switch × auto-hide × zoom-region hideCursor.
func CursorAlpha(s *scene.Scene, cfg *config.Cfg, live *LiveParams, track *cursor.CursorTrack, t float32) float32 {
	show := cfg.Cursor
	if s != nil {
		show = s.Cursor.Show
	}
	if !show {
		return 0
	}
	idle := track.OpacityAt(t, live.CursorAutoHide)
	zoomAlpha := float32(1)
	if s != nil {
		clock := regions.NewScreenClock(s.SpeedRegions, s.ActiveClipIndex)
		zoomAlpha = zoom.ZoomCursorAlpha(s.ZoomRegions, t, clock)
	}
	return idle * zoomAlpha
}

// CursorPlanePoint maps normalized cursor position p into cut UVs as 0..1 per axis;
// ok=false outside the cut.
func CursorPlanePoint(cut [4]float32, uvMax [2]float32, p [2]float32) ([2]float32, bool) {
	hu := (cut[2] - cut[0]) * 0.5
	hv := (cut[3] - cut[1]) * 0.5
	if hu == 0 || hv == 0 {
		return [2]float32{}, false
	}
	fx := (p[0]*uvMax[0] - cut[0]) / (2 * hu)
	fy := (p[1]*uvMax[1] - cut[1]) / (2 * hv)
	if fx >= 0 && fx <= 1 && fy >= 0 && fy <= 1 {
		return [2]float32{fx, fy}, true
	}
	return [2]float32{}, false
}

// ClickImpactAt evaluates click impact and press with the scene-dependent gates.
func ClickImpactAt(s *scene.Scene, cfg *config.Cfg, live *LiveParams, track *cursor.CursorTrack, t float32, cut [4]float32, uvMax [2]float32) ([3]float32, float32) {
	if s.ActiveClipIndex < 0 || s.ActiveClipIndex >= len(s.Clips) {
		return [3]float32{}, 0
	}
	clip := s.Clips[s.ActiveClipIndex]
	for _, a := range s.Annotations {
		if a.Kind == "blur" && a.Blur != nil && float64(t) >= a.StartSec && float64(t) < a.EndSec {
			return [3]float32{}, 0
		}
	}
	speed := regions.SpeedAt(s.SpeedRegions, s.ActiveClipIndex, float64(t))
	speedWeight := clamp(float32(2-float64(speed)), 0, 1)
	weight := CursorAlpha(s, cfg, live, track, t) * speedWeight
	if weight <= 0 {
		return [3]float32{}, 0
	}
	window := [2]float32{float32(clip.SourceStartSec), float32(clip.SourceEndSec)}
	aim := func(x, y float32) ([2]float32, bool) {
		return CursorPlanePoint(cut, uvMax, [2]float32{x, y})
	}
	impact := zoom.ClickImpact(t, track, window, aim)
	press := zoom.ClickPress(t, track, window, aim)
	for i := range impact {
		impact[i] *= weight
	}
	return impact, press * weight
}
