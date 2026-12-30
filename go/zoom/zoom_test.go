package zoom

import (
	"math"
	"testing"

	"windowrec.local/compositor/camera"
	"windowrec.local/compositor/cursor"
	"windowrec.local/compositor/regions"
	"windowrec.local/compositor/scene"
)

func s(v string) *string { return &v }

func near(a, b, tol float32) bool { return float32(math.Abs(float64(a-b))) < tol }

func reg(start, end, scale float32) scene.SceneZoomRegion {
	return scene.SceneZoomRegion{ID: "r" + string(rune('a'+int(start))), StartSec: float64(start), EndSec: float64(end), Scale: scale, FocusX: 0.5, FocusY: 0.5}
}

func TestIdentityOutsideRegions(t *testing.T) {
	regs := []scene.SceneZoomRegion{reg(2, 4, 2)}
	got := ZoomStateAt(regs, 0, nil)
	if got.Scale != 1 || got.Strength != 0 || got.Focus != ([2]float32{0.5, 0.5}) {
		t.Errorf("outside regions: %+v", got)
	}
	if got := ZoomStateAt(nil, 1, nil); got != regions.IdentityZoom {
		t.Errorf("empty regions must be identity: %+v", got)
	}
}

func TestIndependentRegionStrengthAndScale(t *testing.T) {
	regs := []scene.SceneZoomRegion{reg(2, 4, 2)}
	full := ZoomStateAt(regs, 3, nil)
	if !near(full.Strength, 1, 1e-6) || !near(full.Scale, 2, 1e-4) {
		t.Errorf("full region: %+v", full)
	}
	if full.Focus != ([2]float32{0.5, 0.5}) {
		t.Errorf("centre focus = %v", full.Focus)
	}
	window := regions.ZoomTransitionS(2)
	mid := ZoomStateAt(regs, 2-window*0.5, nil)
	if !(mid.Strength > 0 && mid.Strength < 1) {
		t.Errorf("mid ease-in strength = %v", mid.Strength)
	}
	if !(mid.Scale > 1 && mid.Scale < 2) {
		t.Errorf("mid ease-in scale = %v", mid.Scale)
	}
}

func TestConnectedPanBlendsRegions(t *testing.T) {
	a := reg(0, 2, 2)
	a.ID = "a"
	b := reg(2.5, 4.5, 4)
	b.ID = "b"
	regs := []scene.SceneZoomRegion{a, b}
	clock := regions.ScreenClock{}
	// transition runs from screen 2 to 3 (gap 0.5 <= 1.5): midpoint 2.5
	mid := ZoomStateAt(regs, 2.5, nil)
	if !near(mid.Strength, 1, 1e-6) {
		t.Errorf("chained transition strength = %v, want 1", mid.Strength)
	}
	if !(mid.Scale > 2 && mid.Scale < 4) {
		t.Errorf("transition scale = %v, want between 2 and 4", mid.Scale)
	}
	// Hold plateau at 3.3 before region b officially starts at 2.5? (b starts 2.5 so t=4.6 is after end+...)
	// Instead test a gap of 3 seconds does not chain.
	far := reg(5, 7, 3)
	regs2 := []scene.SceneZoomRegion{reg(0, 2, 2), far}
	if pairs := connectedPairs(regs2, clock); len(pairs) != 0 {
		t.Errorf("far regions must not chain: %+v", pairs)
	}
}

func TestUnderTrimRegionsDoNotChain(t *testing.T) {
	a := reg(0, 2, 2)
	trimmed := reg(1, 1.5, 3)
	trimmed.UnderTrim = true
	if pairs := connectedPairs([]scene.SceneZoomRegion{a, trimmed}, regions.ScreenClock{}); len(pairs) != 0 {
		t.Errorf("under-trim region must not participate in chaining: %+v", pairs)
	}
}

func TestAutoFocusFollowsCursorInView(t *testing.T) {
	var samples []cursor.Sample
	for i := 0; i <= 300; i++ {
		tt := float32(i) / 30
		// pointer drifts far right: view must clamp inside dead zone
		samples = append(samples, cursor.Sample{T: tt, X: 0.2 + 0.7*(tt/10), Y: 0.5})
	}
	track := cursor.New(samples, nil, nil)
	r := reg(0, 10, 2)
	r.FocusMode = s("auto")
	focus := ResolveFocus(r, 5, track, cursor.WholeFrame, regions.ScreenClock{})
	if !(focus[0] > 0.35 && focus[0] != 0.5) {
		t.Errorf("auto focus should track the pointer away from fixed, got %v", focus)
	}
	// Orbit camera ignores 2D focus, returns centre.
	r.Rotation = s("orbit")
	if got := ResolveFocus(r, 5, track, cursor.WholeFrame, regions.ScreenClock{}); got != ([2]float32{0.5, 0.5}) {
		t.Errorf("orbit focus = %v, want centre", got)
	}
}

func TestCameraFullscreenProgressAndShape(t *testing.T) {
	clock := regions.ScreenClock{}
	regs := []scene.SceneCameraFullscreenRegion{{StartSec: 0, EndSec: 4}}
	if got := CameraFullscreenProgressAt(regs, 0, clock); got != 0 {
		t.Errorf("progress at start = %v, want 0", got)
	}
	if got := CameraFullscreenProgressAt(regs, 2, clock); !near(got, 1, 1e-5) {
		t.Errorf("progress mid = %v, want 1", got)
	}
	if got := CameraFullscreenProgressAt(regs, 4, clock); got != 0 {
		t.Errorf("progress at end = %v, want 0", got)
	}
	if got := CameraFullscreenShapeAt(regs, 2, clock); got != 0 {
		// phase 1 -> smoothstep(0.5,1,1)=1 -> shape 0
		t.Errorf("shape mid = %v, want 0", got)
	}
	if got := CameraFullscreenShapeAt(regs, 0, clock); got != 1 {
		t.Errorf("shape at start = %v, want 1", got)
	}
	// continuesBefore: no leading ramp, full at t=0.
	cont := []scene.SceneCameraFullscreenRegion{{StartSec: 0, EndSec: 4, ContinuesBefore: true}}
	if got := CameraFullscreenProgressAt(cont, 0, clock); !near(got, 1, 1e-5) {
		t.Errorf("continuesBefore progress at start = %v, want 1", got)
	}
}

func TestZoomContinuesSinceChains(t *testing.T) {
	clock := regions.ScreenClock{}
	a := reg(0, 2, 2)
	b := reg(2.5, 4.5, 2)
	if !ZoomContinuesSince([]scene.SceneZoomRegion{a, b}, 1, 3.2, clock) {
		t.Error("chained zoom should continue")
	}
	if ZoomContinuesSince([]scene.SceneZoomRegion{a, b}, 1, 10, clock) {
		t.Error("after zoom settled must not continue")
	}
	if ZoomContinuesSince([]scene.SceneZoomRegion{a}, 3, 4, clock) {
		t.Error("t < since must not continue")
	}
}

func TestZoomCursorAlphaHidesDuringHiddenRegion(t *testing.T) {
	r := reg(0, 4, 2)
	r.HideCursor = true
	clock := regions.ScreenClock{}
	if got := ZoomCursorAlpha([]scene.SceneZoomRegion{r}, 2, clock); got != 0 {
		t.Errorf("hidden cursor opacity = %v, want 0", got)
	}
	plain := reg(0, 4, 2)
	if got := ZoomCursorAlpha([]scene.SceneZoomRegion{plain}, 2, clock); got != 1 {
		t.Errorf("cursor opacity when not hidden = %v, want 1", got)
	}
	if got := ZoomCursorAlpha(nil, 2, clock); got != 1 {
		t.Errorf("no regions opacity = %v, want 1", got)
	}
}

func TestOrbitRegionSetsCameraAndAim(t *testing.T) {
	r := reg(0, 4, 2)
	r.Rotation = s("orbit")
	got := ZoomStateAt([]scene.SceneZoomRegion{r}, 2, nil)
	if !near(got.Camera, 1, 1e-5) {
		t.Errorf("camera weight = %v, want 1", got.Camera)
	}
	if got.Aim != ([2]float32{0.5, 0.5}) || got.Orbit != ([2]float32{0.5, 0.5}) {
		t.Errorf("aim/orbit without track = %v %v", got.Aim, got.Orbit)
	}
	// With an orbit track in auto focus the aim moves.
	var samples []cursor.Sample
	for i := 0; i <= 300; i++ {
		samples = append(samples, cursor.Sample{T: float32(i) / 30, X: 0.9, Y: 0.5})
	}
	track := cursor.New(samples, nil, nil)
	r.FocusMode = s("auto")
	frame := camera.CameraFrame{Track: track, Crop: cursor.WholeFrame, Window: [2]float32{0, 10}}
	got2 := ZoomStateIn([]scene.SceneZoomRegion{r}, 1, track, &frame, regions.ScreenClock{})
	if got2.Camera <= 0 || got2.Aim[0] <= 0.5 {
		t.Errorf("orbit auto aim = %v camera=%v", got2.Aim, got2.Camera)
	}
}
