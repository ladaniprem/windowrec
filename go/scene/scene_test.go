package scene

import (
	"reflect"
	"testing"
)

func clip(path string, start, end float64) SceneClip {
	return SceneClip{ScreenPath: path, SourceStartSec: start, SourceEndSec: end}
}

func TestPlainSplitIsOneChainAndACutStartsAnother(t *testing.T) {
	s := &Scene{Clips: []SceneClip{
		clip("a.mp4", 0, 10),
		clip("a.mp4", 10, 20), // plain split
		clip("a.mp4", 25, 35), // footage removed: cut
		clip("b.mp4", 35, 45), // another file: cut
	}}
	if start, _ := s.CursorChainStart(1); start != 0 {
		t.Errorf("split clip chain start = %d, want 0", start)
	}
	if start, _ := s.CursorChainStart(2); start != 2 {
		t.Errorf("cut clip chain start = %d, want 2", start)
	}
	if start, _ := s.CursorChainStart(3); start != 3 {
		t.Errorf("other-file clip chain start = %d, want 3", start)
	}
	if _, ok := s.CursorChainStart(9); ok {
		t.Error("out-of-range clip must not resolve")
	}
}

func TestCursorBreakIsChainSourceStart(t *testing.T) {
	s := &Scene{Clips: []SceneClip{
		clip("a.mp4", 0, 10),
		clip("a.mp4", 10, 20),
		clip("a.mp4", 25, 35),
	}}
	b0, _ := s.CursorBreakForClip(1)
	if b0 != 0 {
		t.Errorf("split clip break = %v, want 0", b0)
	}
	b2, _ := s.CursorBreakForClip(2)
	if b2 != 25 {
		t.Errorf("cut clip break = %v, want 25", b2)
	}
}

func TestCursorBreaksSingleTrackForNonOverlappingChains(t *testing.T) {
	s := &Scene{Clips: []SceneClip{
		clip("a.mp4", 0, 10),
		clip("a.mp4", 12, 22),
		clip("a.mp4", 24, 34),
	}}
	br, ok := s.CursorBreaks(1)
	if !ok {
		t.Fatal("cursor breaks missing")
	}
	if len(br.Sets) != 1 {
		t.Fatalf("want 1 set, got %d: %v", len(br.Sets), br.Sets)
	}
	want := []float32{0, 12, 24}
	if !reflect.DeepEqual(br.ActiveSet(), want) {
		t.Errorf("breaks = %v, want %v", br.ActiveSet(), want)
	}
	if br.Window != ([2]float32{12, 22}) {
		t.Errorf("window = %v", br.Window)
	}
}

func TestOverlappingFootagePlayedTwiceNeedsOwnTrack(t *testing.T) {
	s := &Scene{Clips: []SceneClip{
		clip("a.mp4", 0, 20),
		clip("a.mp4", 5, 15), // overlaps the first chain's window
	}}
	br, ok := s.CursorBreaks(1)
	if !ok {
		t.Fatal("cursor breaks missing")
	}
	if len(br.Sets) != 2 {
		t.Fatalf("want 2 sets for overlapping chains, got %d: %v", len(br.Sets), br.Sets)
	}
	if br.Active != 1 {
		t.Errorf("active = %d, want 1", br.Active)
	}
	if !reflect.DeepEqual(br.ActiveSet(), []float32{5}) {
		t.Errorf("active set = %v, want [5]", br.ActiveSet())
	}
	if br.Window != ([2]float32{5, 15}) {
		t.Errorf("window = %v", br.Window)
	}
}

func TestTurnedClipReadsItsOwnTrack(t *testing.T) {
	s := &Scene{
		Clips:          []SceneClip{clip("a.mp4", 0, 10), clip("a.mp4", 12, 22)},
		RotationByClip: []uint16{180, 0},
	}
	br, _ := s.CursorBreaks(1)
	if len(br.Sets) != 1 {
		t.Fatalf("turned and upright clips must not share a track, got %d sets", len(br.Sets))
	}
	br0, _ := s.CursorBreaks(0)
	if len(br0.Sets) != 1 || br0.Window != ([2]float32{0, 10}) {
		t.Errorf("clip 0 breaks = %+v", br0)
	}
}

func TestFromJSONReadsClipAndRegionFields(t *testing.T) {
	raw := []byte(`{
		"clips":[{"screenPath":"a.mp4","webcamPath":"","sourceStartSec":0,"sourceEndSec":10,"webcamOffsetSec":0.1}],
		"zoomRegions":[{"id":"z1","startSec":1,"endSec":3,"scale":2,"focusX":0.5,"focusY":0.5,"rotation":"orbit","underTrim":true,"hideCursor":true}],
		"speedRegions":[{"startSec":0,"endSec":5,"speed":2}],
		"cameraFullscreenRegions":[{"startSec":2,"endSec":4,"continuesBefore":true,"continuesAfter":false}],
		"rotationByClip":[180]
	}`)
	s, err := FromJSON(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Clips) != 1 || s.Clips[0].WebcamOffsetSec != 0.1 {
		t.Errorf("clips = %+v", s.Clips)
	}
	z := s.ZoomRegions[0]
	if z.ID != "z1" || z.Rotation == nil || *z.Rotation != "orbit" || !z.UnderTrim || !z.HideCursor {
		t.Errorf("zoom region = %+v", z)
	}
	if s.SpeedRegions[0].Speed != 2 || !s.CameraFullscreenRegions[0].ContinuesBefore {
		t.Errorf("regions = %+v %+v", s.SpeedRegions, s.CameraFullscreenRegions)
	}
	if len(s.RotationByClip) != 1 || s.RotationByClip[0] != 180 {
		t.Errorf("rotationByClip = %v", s.RotationByClip)
	}
}
