package framegeometry

import (
	"math"
	"testing"

	"windowrec.local/compositor/config"
	"windowrec.local/compositor/cursor"
	"windowrec.local/compositor/scene"
)

func TestBackgroundKeyStaticVsAnimated(t *testing.T) {
	fallback := [4]float32{0, 0, 0, 1}
	size := [2]float32{1920, 1080}
	stops := []string{"#000", "#fff"}
	still := &scene.SceneBackground{Kind: "gradient", Stops: stops, Motion: scene.MotionNone}
	key, ok := BackgroundKeyOf(still, 0, fallback, size)
	if !ok {
		t.Fatal("still background must have a key")
	}
	if !key.Matches(still, 0, fallback, size) {
		t.Error("same background must match")
	}
	if key.Matches(still, 0.5, fallback, size) {
		t.Error("different blur must not match")
	}
	if key.Matches(still, 0, [4]float32{1, 0, 0, 1}, size) {
		t.Error("different fallback must not match")
	}
	if key.Matches(still, 0, fallback, [2]float32{1280, 720}) {
		t.Error("different size must not match")
	}
	if key.Matches(nil, 0, fallback, size) {
		t.Error("nil scene background must not match")
	}
	other := &scene.SceneBackground{Kind: "gradient", Stops: []string{"#000", "#00f"}, Motion: scene.MotionNone}
	if key.Matches(other, 0, fallback, size) {
		t.Error("different stops must not match")
	}
	drifting := &scene.SceneBackground{Kind: "image", Path: "/w/1.jpg", Motion: scene.MotionDrift}
	if _, ok := BackgroundKeyOf(drifting, 0, fallback, size); ok {
		t.Error("animated image must not be cached")
	}
	if _, ok := BackgroundKeyOf(&scene.SceneBackground{Kind: "gradient", Stops: stops, Motion: scene.MotionAurora}, 0, fallback, size); ok {
		t.Error("animated gradient must not be cached")
	}
	if _, ok := BackgroundKeyOf(nil, 0, fallback, size); !ok {
		t.Error("nil background uses the fallback and is cacheable")
	}
}

func TestWallpaperMotionSlots(t *testing.T) {
	fx, mb := WallpaperMotionSlots(scene.MotionNone, 50, 1.5)
	if fx != ([2]float32{}) || mb != ([4]float32{}) {
		t.Errorf("none must return zero slots: %v %v", fx, mb)
	}
	fx, mb = WallpaperMotionSlots(scene.MotionAurora, 250, 1.5)
	if fx != ([2]float32{10, 2}) || mb != ([4]float32{1.5, 0, 0, 0}) {
		t.Errorf("aurora slots = %v %v", fx, mb)
	}
	fx, _ = WallpaperMotionSlots(scene.MotionWaves, -10, 1)
	if fx[0] != 110 || fx[1] != 3 {
		t.Errorf("negative time must wrap positively: %v", fx)
	}
}

func TestGradientLayerKnotsAndPremultiply(t *testing.T) {
	cb := GradientLayer([]string{"#000", "#fff"}, nil, [4]float32{0.1, 0.2, 0.3, 1})
	if cb.Mode != 5 || cb.Color != ([4]float32{0, 0, 0, 0}) || cb.Src != ([4]float32{1, 1, 1, 1}) {
		t.Errorf("two-stop gradient = %+v", cb)
	}
	// Middle stop kept at its position.
	cb = GradientLayer([]string{"#f00", "#0f0", "#00f"}, []float32{0, 0.5, 1}, [4]float32{})
	if cb.Color != ([4]float32{1, 0, 0, 0}) || cb.SrcPrev != ([4]float32{0, 1, 0, 0.5}) || cb.Src != ([4]float32{0, 0, 1, 1}) {
		t.Errorf("three-stop gradient = %+v", cb)
	}
	// Without offsets, stops spread evenly; CSS positions never move backwards.
	cb = GradientLayer([]string{"#f00", "#0f0", "#00f"}, nil, [4]float32{})
	if cb.SrcPrev[3] != 0.5 || cb.Src[3] != 1 {
		t.Errorf("even positions = %+v", cb)
	}
	cb = GradientLayer([]string{"#f00", "#0f0", "#00f"}, []float32{0.8, 0.2, 1}, [4]float32{})
	if cb.Color[3] != 0.8 || cb.SrcPrev[3] != 0.8 || cb.Src[3] != 1 {
		t.Errorf("position clamping = %+v", cb)
	}
	// Translucent stop premultiplied; unreadable stop skipped, offsets fall back.
	cb = GradientLayer([]string{"rgba(255,0,0,0.5)", "bogus", "#00f"}, nil, [4]float32{})
	if majority := cb.Color; majority != ([4]float32{0.5, 0, 0, 0}) {
		t.Errorf("premultiplied first knot = %v", majority)
	}
	if cb.SrcPrev[3] != 1 || cb.Src[3] != 1 {
		t.Errorf("skipped stop positions = %+v", cb)
	}
	cb = GradientLayer(nil, nil, [4]float32{0.1, 0.2, 0.3, 1})
	if cb.Color != ([4]float32{0.1, 0.2, 0.3, 0}) || cb.Src != cb.Color {
		t.Errorf("fallback knots = %+v", cb)
	}
	// Five stops: the worst-fitting interior stop (red) is dropped.
	cb = GradientLayer([]string{"#000", "#f00", "#0f0", "#00f", "#fff"},
		[]float32{0, 0.25, 0.5, 0.75, 1}, [4]float32{})
	if cb.Color != ([4]float32{0, 0, 0, 0}) || cb.SrcPrev != ([4]float32{0, 1, 0, 0.5}) ||
		cb.DstPrev != ([4]float32{0, 0, 1, 0.75}) || cb.Src != ([4]float32{1, 1, 1, 1}) {
		t.Errorf("five-stop reduction = %+v", cb)
	}
}

func TestLiveParamsDefaultsAndFromScene(t *testing.T) {
	p := DefaultLiveParams()
	if p.BgColor != ([4]float32{0.10, 0.11, 0.14, 1}) || p.ShadowScale != 1 || p.RadiusScale != 1 ||
		p.WebcamShape != 3 || !p.HasWebcam || p.CursorModel3d || p.CursorAutoHide {
		t.Errorf("default live params = %+v", p)
	}
	s := &scene.Scene{
		Clips:   []scene.SceneClip{{}},
		Effects: scene.SceneEffects{Shadow: 0.6, Padding: 0.2},
		Cursor:  scene.SceneCursor{Size: 1.4, ClickBounce: 0.5, MotionBlur: 0.3, Model3d: true, AutoHide: true},
	}
	s.Layout.WebcamSize = 0.8
	s.Layout.WebcamMirror = true
	s.Layout.WebcamShape = "circle"
	got := LiveParamsFromScene(s)
	if got.ShadowScale != 0.6 || got.Padding != 0.2 || got.WebcamSizeScale != 0.8 || !got.WebcamMirror ||
		got.WebcamShape != 1 || got.CursorSizeScale != 1.4 || got.CursorBounceScale != 0.5 ||
		got.CursorMotionBlur != 0.3 || !got.CursorModel3d || !got.CursorAutoHide {
		t.Errorf("from-scene = %+v", got)
	}
	// Untouched fields stay at defaults.
	if got.BgColor != p.BgColor || got.RadiusScale != 1 || !got.HasWebcam {
		t.Errorf("defaults not preserved: %+v", got)
	}
}

func TestCursorPlanePointInsideOutside(t *testing.T) {
	cut := [4]float32{0.25, 0.25, 0.75, 0.75}
	uv := [2]float32{1, 1}
	if got, ok := CursorPlanePoint(cut, uv, [2]float32{0.5, 0.5}); !ok || got != ([2]float32{0.5, 0.5}) {
		t.Errorf("centre = %v ok=%v", got, ok)
	}
	if _, ok := CursorPlanePoint(cut, uv, [2]float32{0.1, 0.5}); ok {
		t.Error("outside must be rejected")
	}
	if _, ok := CursorPlanePoint([4]float32{0.5, 0, 0.5, 1}, uv, [2]float32{0.5, 0.5}); ok {
		t.Error("zero-width cut must be rejected")
	}
	// uvMax crops the normalized track into texture UV.
	if got, ok := CursorPlanePoint([4]float32{0, 0, 1, 1}, [2]float32{0.8, 1}, [2]float32{0.5, 0.5}); !ok || math.Abs(float64(got[0]-0.4)) > 1e-5 {
		t.Errorf("uvMax crop = %v ok=%v", got, ok)
	}
}

func TestCursorAlphaGates(t *testing.T) {
	track := cursor.New([]cursor.Sample{{T: 0, X: 0.5, Y: 0.5}}, nil, nil)
	cfg := &config.Cfg{Cursor: true}
	live := DefaultLiveParams()
	s := &scene.Scene{Cursor: scene.SceneCursor{Show: false}}
	if a := CursorAlpha(s, cfg, &live, track, 1); a != 0 {
		t.Errorf("hidden cursor alpha = %v", a)
	}
	s.Cursor.Show = true
	if a := CursorAlpha(s, cfg, &live, track, 1); a != 1 {
		t.Errorf("visible cursor alpha = %v", a)
	}
	if a := CursorAlpha(nil, &config.Cfg{Cursor: false}, &live, track, 1); a != 0 {
		t.Errorf("nil scene cfg.Cursor=false alpha = %v", a)
	}
	if a := CursorAlpha(nil, cfg, &live, track, 1); a != 1 {
		t.Errorf("nil scene cfg.Cursor=true alpha = %v", a)
	}
	// A zoom region with hideCursor zeroes the alpha.
	s.ZoomRegions = []scene.SceneZoomRegion{{StartSec: 0, EndSec: 5, Scale: 2, HideCursor: true}}
	if a := CursorAlpha(s, cfg, &live, track, 2); a != 0 {
		t.Errorf("zoom hideCursor alpha = %v", a)
	}
}

func TestClickImpactAtGates(t *testing.T) {
	track := cursor.New(
		[]cursor.Sample{{T: 0, X: 0.3, Y: 0.5}, {T: 1, X: 0.3, Y: 0.5}},
		[]float32{0.5},
		nil,
	)
	cfg := &config.Cfg{Cursor: true}
	live := DefaultLiveParams()
	s := &scene.Scene{
		Clips:   []scene.SceneClip{{SourceStartSec: 0, SourceEndSec: 10}},
		Cursor:  scene.SceneCursor{Show: true},
		Effects: scene.SceneEffects{},
	}
	cut := [4]float32{0, 0, 1, 1}
	uv := [2]float32{1, 1}
	impact, press := ClickImpactAt(s, cfg, &live, track, 0.51, cut, uv)
	if impact == ([3]float32{}) || press == 0 {
		t.Errorf("visible click must yield impact: %v press=%v", impact, press)
	}
	s.Cursor.Show = false
	if i2, p2 := ClickImpactAt(s, cfg, &live, track, 0.51, cut, uv); i2 != ([3]float32{}) || p2 != 0 {
		t.Errorf("hidden cursor must yield no impact: %v %v", i2, p2)
	}
	s.Cursor.Show = true
	s.Annotations = []scene.SceneAnnotation{{Kind: "blur", Blur: &scene.SceneAnnotationBlur{}, StartSec: 0, EndSec: 1}}
	if i3, p3 := ClickImpactAt(s, cfg, &live, track, 0.51, cut, uv); i3 != ([3]float32{}) || p3 != 0 {
		t.Errorf("privacy mask must gate impact: %v %v", i3, p3)
	}
	s.Annotations = nil
	s.SpeedRegions = []scene.SceneSpeedRegion{{StartSec: 0, EndSec: 10, Speed: 5}}
	// speed 5 -> weight clamp(2-5,0,1) = 0.
	if i4, p4 := ClickImpactAt(s, cfg, &live, track, 0.51, cut, uv); i4 != ([3]float32{}) || p4 != 0 {
		t.Errorf("fast speed must gate impact: %v %v", i4, p4)
	}
	// Click outside active clip's source window is ignored.
	s.SpeedRegions = nil
	s.Clips[0].SourceStartSec = 2
	if i5, p5 := ClickImpactAt(s, cfg, &live, track, 0.51, cut, uv); i5 != ([3]float32{}) || p5 != 0 {
		t.Errorf("click outside clip window = %v %v", i5, p5)
	}
}
