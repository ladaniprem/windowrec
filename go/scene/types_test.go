package scene

import (
	"encoding/json"
	"testing"
)

func ip(v int) *int { return &v }

func TestSceneFrameHelpers(t *testing.T) {
	if !FrameLaptop.IsDevice() || FramePhone.IsDevice() != true || FrameMonitor.IsDevice() != true {
		t.Error("device frames wrong")
	}
	if FrameWindow.IsDevice() || FrameNone.IsDevice() {
		t.Error("window/none are not devices")
	}
	if FrameWindowLight.Resolved() != FrameWindow || FrameWindowDark.Resolved() != FrameWindow {
		t.Error("legacy frames must resolve to window")
	}
	if th, ok := FrameWindowDark.ThemeOverride(); !ok || th != ThemeDark {
		t.Error("window-dark must override to dark")
	}
	if _, ok := FrameWindow.ThemeOverride(); ok {
		t.Error("window has no theme override")
	}
	var f SceneFrame
	if err := json.Unmarshal([]byte(`"teleporter"`), &f); err != nil || f != FrameNone {
		t.Errorf("unknown frame = %q err=%v, want none", f, err)
	}
}

func TestSceneEffectsBlurSwitchAndDefaults(t *testing.T) {
	var e SceneEffects
	if err := json.Unmarshal([]byte(`{"padding":0.1,"blur":true}`), &e); err != nil {
		t.Fatal(err)
	}
	if e.Blur != 0.5 {
		t.Errorf("legacy blur true = %v, want 0.5", e.Blur)
	}
	if !e.DepthOfField {
		t.Error("depthOfField default must be true")
	}
	var e2 SceneEffects
	if err := json.Unmarshal([]byte(`{"padding":0.1,"blur":0.3,"depthOfField":false}`), &e2); err != nil {
		t.Fatal(err)
	}
	if e2.Blur != 0.3 || e2.DepthOfField {
		t.Errorf("blur=%v dof=%v", e2.Blur, e2.DepthOfField)
	}
	var e3 SceneEffects
	if err := json.Unmarshal([]byte(`{"blur":false}`), &e3); err != nil || e3.Blur != 0 {
		t.Errorf("legacy blur false = %v", e3.Blur)
	}
}

func TestSceneBackgroundJSON(t *testing.T) {
	raw := []byte(`{"kind":"gradient","angleDeg":45,"stops":["#fff","#000"],"offsets":[0,1],"motion":"aurora"}`)
	var b SceneBackground
	if err := json.Unmarshal(raw, &b); err != nil {
		t.Fatal(err)
	}
	if b.Kind != "gradient" || b.AngleDeg != 45 || len(b.Stops) != 2 || b.Motion != MotionAurora {
		t.Errorf("background = %+v", b)
	}
	var m WallpaperMotion
	_ = json.Unmarshal([]byte(`"bogus"`), &m)
	if m != MotionNone {
		t.Errorf("unknown motion = %v, want none", m)
	}
}

func TestAnnotationAnchorRectAndFrameSpace(t *testing.T) {
	a := SceneAnnotation{Kind: "text", X: 0.1, Y: 0.2}
	rect := [4]float32{0.1, 0.1, 0.8, 0.8}
	if a.InFrameSpace() || a.AnchorRect(rect) != rect {
		t.Error("screen-space annotation must use screen rect")
	}
	frame := "frame"
	a.Space = &frame
	if !a.InFrameSpace() || a.AnchorRect(rect) != ([4]float32{0, 0, 1, 1}) {
		t.Error("frame-space annotation must use output rect")
	}
}

func TestWebcamEffectShaderCode(t *testing.T) {
	for _, c := range []struct {
		mode string
		want float32
	}{{"none", 0}, {"transparent", 1}, {"blur", 2}, {"custom", 3}, {"other", 0}} {
		if got := (SceneWebcamEffect{Mode: c.mode}).ShaderCode(); got != c.want {
			t.Errorf("%s shader code = %v, want %v", c.mode, got, c.want)
		}
	}
}

func TestForClipWindowFiltersByClipIndexAndCopiesPerClipLayout(t *testing.T) {
	shape := "circle"
	s := &Scene{
		Clips: []SceneClip{
			{ScreenPath: "a.mp4", SourceStartSec: 0, SourceEndSec: 10},
			{ScreenPath: "b.mp4", SourceStartSec: 0, SourceEndSec: 5},
		},
		Layout: SceneLayout{
			LayoutByClip: []*ResolvedClipLayout{
				nil,
				{ScreenRect: SceneRect{X: 0.1, Width: 0.8, Height: 0.8}, ScreenCover: true, WebcamShape: &shape},
			},
			WebcamShape: "rectangle",
		},
		ZoomRegions: []SceneZoomRegion{
			{ClipIndex: ip(0), StartSec: 0, EndSec: 10, Scale: 2},
			{ClipIndex: ip(1), StartSec: 1, EndSec: 2, Scale: 3},
			{StartSec: 1, EndSec: 2, Scale: 4}, // legacy: no clipIndex, overlaps clip 1
			{StartSec: 20, EndSec: 21, Scale: 5},
		},
		SpeedRegions:            []SceneSpeedRegion{{ClipIndex: ip(1), StartSec: 0, EndSec: 5, Speed: 2}, {ClipIndex: ip(0), StartSec: 1, EndSec: 2, Speed: 3}},
		CameraFullscreenRegions: []SceneCameraFullscreenRegion{{ClipIndex: ip(1), StartSec: 0, EndSec: 5}},
		Annotations:             []SceneAnnotation{{ClipIndex: ip(0), StartSec: 0, EndSec: 5, Kind: "text"}, {ClipIndex: ip(1), StartSec: 1, EndSec: 3, Kind: "blur"}},
		ShaderEffects:           []SceneShaderEffect{{ClipIndex: ip(0), StartSec: 0, EndSec: 2, Code: "a"}, {ClipIndex: ip(1), StartSec: 2, EndSec: 4, Code: "b"}},
	}
	got := s.ForClipWindow(1, 0, 5)
	if len(got.ZoomRegions) != 2 || got.ZoomRegions[0].Scale != 3 || got.ZoomRegions[1].Scale != 4 {
		t.Errorf("zoom regions = %+v", got.ZoomRegions)
	}
	if len(got.SpeedRegions) != 1 || got.SpeedRegions[0].Speed != 2 {
		t.Errorf("speed regions = %+v", got.SpeedRegions)
	}
	if len(got.Annotations) != 1 || got.Annotations[0].Kind != "blur" {
		t.Errorf("annotations = %+v", got.Annotations)
	}
	if len(got.ShaderEffects) != 1 || got.ShaderEffects[0].Code != "b" {
		t.Errorf("shader effects = %+v", got.ShaderEffects)
	}
	if got.Layout.WebcamShape != "circle" || !got.Layout.ScreenCover || got.Layout.ScreenRect == nil || got.Layout.ScreenRect.X != 0.1 {
		t.Errorf("layout not copied from per-clip: %+v", got.Layout)
	}
	if got.ActiveClipIndex != 1 {
		t.Errorf("active clip = %d", got.ActiveClipIndex)
	}
	// Original must stay untouched (copy).
	if len(s.ZoomRegions) != 4 || s.ActiveClipIndex != 0 {
		t.Error("ForClipWindow mutated the source scene")
	}
}
