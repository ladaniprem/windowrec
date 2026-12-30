package scene

import (
	"math"
	"testing"
)

func near32(a, b float32) bool { return math.Abs(float64(a-b)) < 1e-5 }

func strPtr(v string) *string { return &v }

func TestWebcamAnchorFractions(t *testing.T) {
	none := SceneLayout{}
	if none.WebcamAnchorFractions() != ([2]float32{0.5, 0.5}) {
		t.Error("no anchor must be centre")
	}
	cases := []struct {
		anchor string
		want   [2]float32
	}{
		{"top-left", [2]float32{0, 0}},
		{"top", [2]float32{0.5, 0}},
		{"top-right", [2]float32{1, 0}},
		{"left", [2]float32{0, 0.5}},
		{"right", [2]float32{1, 0.5}},
		{"bottom-left", [2]float32{0, 1}},
		{"bottom", [2]float32{0.5, 1}},
		{"bottom-right", [2]float32{1, 1}},
	}
	for _, c := range cases {
		l := SceneLayout{WebcamAnchor: strPtr(c.anchor)}
		if got := l.WebcamAnchorFractions(); got != c.want {
			t.Errorf("%s = %v, want %v", c.anchor, got, c.want)
		}
	}
}

func TestLayoutRegionSampleHardCut(t *testing.T) {
	reg := SceneLayoutRegion{
		Preset:             "picture-in-picture",
		Layout:             ResolvedClipLayout{ScreenRect: SceneRect{Width: 1, Height: 1}, ScreenCover: true},
		WebcamReactiveZoom: true,
	}
	s := reg.Sample(2)
	if !s.HardCut || s.Progress != 1 {
		t.Errorf("hard cut = %v progress=%v", s.HardCut, s.Progress)
	}
	if s.WebcamShadow != 1 || s.WebcamReactiveZoom != 1 || s.ScreenCoverMix != 1 {
		t.Errorf("hard-cut mixes = shadow %v reactive %v cover %v", s.WebcamShadow, s.WebcamReactiveZoom, s.ScreenCoverMix)
	}
	block := reg
	block.Preset = "dual-frame"
	if s := block.Sample(2); s.WebcamShadow != 0 {
		t.Errorf("non-PiP shadow = %v, want 0", s.WebcamShadow)
	}
}

func TestLayoutRegionSampleMorph(t *testing.T) {
	fromWR := SceneRect{X: 0.8, Y: 0.8, Width: 0.2, Height: 0.2}
	toWR := SceneRect{X: 0.1, Y: 0.1, Width: 0.3, Height: 0.3}
	fromPreset := "picture-in-picture"
	reg := SceneLayoutRegion{
		Preset:             "dual-frame",
		Layout:             ResolvedClipLayout{ScreenRect: SceneRect{X: 1, Y: 1, Width: 2, Height: 1}, WebcamRect: &toWR},
		FromLayout:         &ResolvedClipLayout{ScreenRect: SceneRect{X: 0, Y: 0, Width: 1, Height: 1}, WebcamRect: &fromWR, ScreenCover: true},
		FromPreset:         &fromPreset,
		TransitionStartSec: 1,
		TransitionSec:      1,
	}
	mid := reg.Sample(1.5)
	if mid.HardCut {
		t.Error("morph must not be a hard cut")
	}
	if !near32(mid.Progress, 0.5) {
		t.Errorf("progress = %v, want 0.5", mid.Progress)
	}
	if !near32(mid.Layout.ScreenRect.X, 0.5) || !near32(mid.Layout.ScreenRect.Width, 1.5) {
		t.Errorf("screen rect mid = %+v", mid.Layout.ScreenRect)
	}
	if !near32(mid.Layout.WebcamRect.X, 0.45) || !near32(mid.Layout.WebcamRect.Width, 0.25) {
		t.Errorf("webcam rect mid = %+v", mid.Layout.WebcamRect)
	}
	if !mid.Layout.ScreenCover {
		t.Error("screen cover must stay on through the morph")
	}
	if mid.Layout.WebcamShape == nil || *mid.Layout.WebcamShape != "rectangle" {
		t.Error("morph must force a rectangle webcam shape")
	}
	if !near32(mid.WebcamShadow, 0.5) {
		t.Errorf("webcam shadow mix = %v, want 0.5", mid.WebcamShadow)
	}
}

func TestLayoutAtAndScreenTurned(t *testing.T) {
	s := &Scene{
		ActiveClipIndex: 1,
		RotationByClip:  []uint16{0, 180},
		LayoutRegions: []SceneLayoutRegion{
			{ClipIndex: 0, StartSec: 0, EndSec: 10, Preset: "no-webcam"},
			{ClipIndex: 1, StartSec: 2, EndSec: 4, Preset: "dual-frame", Layout: ResolvedClipLayout{ScreenRect: SceneRect{Width: 1, Height: 1}}},
		},
	}
	if got, ok := s.LayoutAt(3); !ok || got.Preset != "dual-frame" {
		t.Errorf("layout at 3 = %+v ok=%v", got, ok)
	}
	if _, ok := s.LayoutAt(1); ok {
		t.Error("clip 0's region must not match active clip 1")
	}
	if _, ok := s.LayoutAt(4); ok {
		t.Error("end is exclusive")
	}
	if !s.ScreenTurned() {
		t.Error("clip 1 rotated 180 must be turned")
	}
	s.ActiveClipIndex = 0
	if s.ScreenTurned() {
		t.Error("clip 0 is upright")
	}
}

func TestSceneJSONReadsLayoutAndRegions(t *testing.T) {
	raw := []byte(`{
		"clips":[{"screenPath":"a.mp4","webcamPath":"","sourceStartSec":0,"sourceEndSec":10,"webcamOffsetSec":0}],
		"layout":{"preset":"picture-in-picture","webcamAnchor":"top-right","screenCover":true},
		"layoutRegions":[{"clipIndex":0,"startSec":0,"endSec":5,"preset":"dual-frame","layout":{"screenRect":{"x":0,"y":0,"width":1,"height":1}},"webcamReactiveZoom":true,"transitionStartSec":0,"transitionSec":1}]
	}`)
	s, err := FromJSON(raw)
	if err != nil {
		t.Fatal(err)
	}
	if s.Layout.Preset != "picture-in-picture" || s.Layout.WebcamAnchor == nil || *s.Layout.WebcamAnchor != "top-right" || !s.Layout.ScreenCover {
		t.Errorf("layout = %+v", s.Layout)
	}
	if len(s.LayoutRegions) != 1 || s.LayoutRegions[0].Layout.ScreenRect.Width != 1 || !s.LayoutRegions[0].WebcamReactiveZoom {
		t.Errorf("layout regions = %+v", s.LayoutRegions)
	}
}
