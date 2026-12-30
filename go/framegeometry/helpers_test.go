package framegeometry

import (
	"math"
	"testing"

	"windowrec.local/compositor/scene"
)

func close4(got, want [4]float32) bool {
	for i := range got {
		if math.Abs(float64(got[i]-want[i])) > 1e-5 {
			return false
		}
	}
	return true
}

func TestParseHexAndCSSColors(t *testing.T) {
	cases := []struct {
		in     string
		want   [4]float32
		wantOK bool
	}{
		{"#fff", [4]float32{1, 1, 1, 1}, true},
		{"#0a00ff", [4]float32{10.0 / 255, 0, 1, 1}, true},
		{"transparent", [4]float32{0, 0, 0, 0}, true},
		{"rgba(255, 0, 128, 0.55)", [4]float32{1, 0, 128.0 / 255, 0.55}, true},
		{"rgb(10,20,30)", [4]float32{10.0 / 255, 20.0 / 255, 30.0 / 255, 1}, true},
		{"RGBA( 0 , 0 , 0 , 1 )", [4]float32{0, 0, 0, 1}, true},
		{"rgba(0,0,0,2)", [4]float32{}, false},
		{"#12", [4]float32{}, false},
		{"notacolor", [4]float32{}, false},
		{"#éé", [4]float32{}, false},
	}
	for _, c := range cases {
		got, ok := ParseHex(c.in)
		if ok != c.wantOK {
			t.Errorf("%q ok=%v want %v", c.in, ok, c.wantOK)
			continue
		}
		if ok && !close4(got, c.want) {
			t.Errorf("%q = %v want %v", c.in, got, c.want)
		}
	}
}

func TestDecodeDataURI(t *testing.T) {
	got := DecodeDataURI("data:image/png;base64,SGVsbG8=")
	if string(got) != "Hello" {
		t.Errorf("decoded %q, want Hello", got)
	}
	if DecodeDataURI("data:text/plain,hello") != nil {
		t.Error("non-base64 data URI must return nil")
	}
	if DecodeDataURI("http://x") != nil {
		t.Error("non-data URI must return nil")
	}
}

func TestScreenSourceRectCropAndZoom(t *testing.T) {
	full := ScreenSourceRect(1, 1, nil, 1, [2]float32{0.5, 0.5})
	if !close4(full, [4]float32{0, 0, 1, 1}) {
		t.Errorf("full = %v", full)
	}
	crop := &scene.SceneCrop{X: 0.25, Y: 0.25, Width: 0.5, Height: 0.5}
	cut := ScreenSourceRect(1, 1, crop, 2, [2]float32{0.5, 0.5})
	if !close4(cut, [4]float32{0.375, 0.375, 0.625, 0.625}) {
		t.Errorf("zoomed cut = %v", cut)
	}
	// Focus toward top-left gets clamped at the crop edge.
	edge := ScreenSourceRect(1, 1, nil, 2, [2]float32{0, 0})
	if !close4(edge, [4]float32{0, 0, 0.5, 0.5}) {
		t.Errorf("edge cut = %v", edge)
	}
}

func TestRemapBoxAndFocusInCut(t *testing.T) {
	base := [4]float32{0.1, 0.1, 0.8, 0.8}
	cutRef := [4]float32{0.25, 0.25, 0.75, 0.75}
	cut := [4]float32{0.5, 0.5, 0.75, 0.75}
	got := RemapBox(base, cutRef, cut)
	if !close4(got, [4]float32{0.5, 0.5, 0.4, 0.4}) {
		t.Errorf("remap = %v", got)
	}
	if RemapBox(base, [4]float32{1, 1, 1, 1}, cut) != base {
		t.Error("degenerate cutRef must return base")
	}
	f := FocusInCut(1, 1, nil, [2]float32{0.25, 0.75}, [4]float32{0.5, 0, 1, 1})
	if math.Abs(float64(f[0]-0)) > 1e-5 || math.Abs(float64(f[1]-0.75)) > 1e-5 {
		t.Errorf("focus in cut = %v", f)
	}
}

func TestCoverUVRectAndFollow(t *testing.T) {
	tex := [2]float32{100, 100}
	uv := [4]float32{0, 0, 1, 1}
	got := CoverUVRect(uv, tex, 2.0)
	if !close4(got, [4]float32{0, 0.25, 1, 0.75}) {
		t.Errorf("cover wider box = %v", got)
	}
	got = CoverUVRect(uv, [2]float32{200, 100}, 2.0)
	if !close4(got, uv) {
		t.Errorf("matching ratio must be unchanged, got %v", got)
	}
	square := [4]float32{0.2, 0.2, 0.8, 0.8}
	followed := FollowCoverUVRect(square, [2]float32{100, 100}, 1, [2]float32{0, 1})
	if !close4(followed, square) {
		t.Errorf("follow = %v, want clamped to uv", followed)
	}
	crop := &scene.SceneCrop{X: 0, Y: 0, Width: 0.5, Height: 1}
	w := WebcamSourceRect([2]float32{100, 100}, [2]float32{100, 100}, crop, 1)
	if !close4(w, [4]float32{0, 0.25, 0.5, 0.75}) {
		t.Errorf("webcam cover = %v", w)
	}
	if got := CoverCropUV([2]float32{200, 100}, [2]float32{200, 200}, 1); !close4(got, [4]float32{0.25, 0, 0.75, 0.5}) {
		t.Errorf("cover crop with texture padding = %v", got)
	}
}

func TestBlurAndDof(t *testing.T) {
	if _, _, ok := BackgroundBlurSteps(0); ok {
		t.Error("amount 0 must be disabled")
	}
	l, sp, ok := BackgroundBlurSteps(0.5)
	if !ok || l != 3 || math.Abs(float64(sp-2.2)) > 1e-5 {
		t.Errorf("0.5 -> levels=%v spread=%v ok=%v, want 3 / 2.2", l, sp, ok)
	}
	l, _, _ = BackgroundBlurSteps(0.05)
	if l != 1 {
		t.Errorf("tiny blur levels=%v want 1", l)
	}
	if DofPyramidLevels(1920, 1080) != 5 || DofPyramidLevels(8, 8) != 4 || DofPyramidLevels(1, 1) != 1 {
		t.Errorf("dof levels wrong: %v %v %v", DofPyramidLevels(1920, 1080), DofPyramidLevels(8, 8), DofPyramidLevels(1, 1))
	}
}

func TestFrameAndDeviceMargins(t *testing.T) {
	if DeviceBodyMargins(scene.FrameWindow) != ([4]float32{}) {
		t.Error("window has no device body margins")
	}
	m := DeviceBodyMargins(scene.FrameLaptop)
	if m[0] != DevBezelLaptop+DevRim || m[3] != DevBezelLaptopBottom+DevRim {
		t.Errorf("laptop margins = %v", m)
	}
	wm := WindowFrameMargins([2]float32{1000, 500}, 100)
	want := [4]float32{0.12 / 1000, 4.0 / 500, 0.12 / 1000, 0.12 / 500}
	if !close4(wm, want) {
		t.Errorf("window margins = %v want %v", wm, want)
	}
	r, ok := DeviceShellRadius(scene.FrameLaptop)
	if !ok || r != ([2]float32{0.046, 0.0074}) {
		t.Errorf("laptop shell = %v ok=%v", r, ok)
	}
	if _, ok := DeviceShellRadius(scene.FramePhone); ok {
		t.Error("phone shell follows slider, has no fixed radius")
	}
	if FrameRoundnessCap(scene.FramePhone) != 0.08 || FrameRoundnessCap(scene.FrameNone) != 0 {
		t.Error("roundness caps wrong")
	}
	if FrameUnitPx([2]float32{800, 600}, [2]float32{1920, 1080}) != 600 {
		t.Errorf("frame unit = %v, want 600", FrameUnitPx([2]float32{800, 600}, [2]float32{1920, 1080}))
	}
	if ScreenUnitPx([2]float32{800, 600}, 1.0) != 600 || ConcentricRadius(10, 2, 4) != 13 {
		t.Error("screen unit / concentric radius wrong")
	}
	if ScreenCornerRadiusPx(50, [2]float32{40, 100}) != 20 || ScreenCornerRadiusPx(-3, [2]float32{40, 100}) != 0 {
		t.Error("corner radius clamp wrong")
	}
}

func TestAnnotationsWebcamAndSlider(t *testing.T) {
	dst := AnnotationDstIn([4]float32{0, 0, 1, 1}, 0.1, 0.2, 0.3, 0.4)
	if !close4(dst, [4]float32{0.1, 0.2, 0.3, 0.4}) {
		t.Errorf("annotation dst = %v", dst)
	}
	if !WebcamIsReal("cam.mp4", "screen.mp4") || WebcamIsReal("", "screen.mp4") || WebcamIsReal("C:\\A.MP4", "c:\\a.mp4") {
		t.Error("webcam_is_real wrong")
	}
	if WebcamShapeCode("circle") != 1 || WebcamShapeCode("unknown") != 3 {
		t.Error("webcam shape code wrong")
	}
	s := &scene.Scene{Effects: scene.SceneEffects{RoundnessFrac: 32.0 / 1080}}
	if p := RoundnessSliderPosition(s); math.Abs(float64(p-0.5)) > 1e-5 {
		t.Errorf("slider position = %v want 0.5", p)
	}
}
