package regions

import (
	"math"
	"testing"

	"windowrec.local/compositor/scene"
)

func intPtr(v int) *int { return &v }

func nearf(a, b, tol float64) bool { return math.Abs(a-b) < tol }

func TestSpeedSegmentsSplitWindowWith1xGaps(t *testing.T) {
	regions := []scene.SceneSpeedRegion{{StartSec: 2, EndSec: 6, Speed: 2}}
	segs := SpeedSegmentsForWindow(regions, 0, 10, 0, 30)
	if len(segs) != 3 {
		t.Fatalf("want 3 spans, got %d: %+v", len(segs), segs)
	}
	if segs[0].StartSec != 0 || segs[0].EndSec != 2 || segs[0].Speed != 1 || segs[0].FrameCount != 60 {
		t.Errorf("span0 = %+v", segs[0])
	}
	if segs[1].StartSec != 2 || segs[1].EndSec != 6 || segs[1].Speed != 2 || segs[1].OutputStartSec != 2 || segs[1].FrameCount != 60 {
		t.Errorf("span1 = %+v", segs[1])
	}
	if segs[2].StartSec != 6 || segs[2].EndSec != 10 || segs[2].Speed != 1 || segs[2].FrameCount != 120 {
		t.Errorf("span2 = %+v", segs[2])
	}
	if !nearf(segs[1].OutputEndSec(), 4, 1e-9) || !nearf(segs[2].OutputEndSec(), 8, 1e-9) {
		t.Errorf("output ends wrong")
	}
	// The grid source time of frame i lands back on grid frame first+i via the clock.
	clock, ok := ProgrammeClockForClip(&scene.Scene{
		Clips:        []scene.SceneClip{{ScreenPath: "a.mp4", SourceStartSec: 0, SourceEndSec: 10}},
		SpeedRegions: regions,
	}, 0, 30)
	if !ok {
		t.Fatal("clock missing")
	}
	for _, seg := range segs {
		for i := uint64(0); i < seg.FrameCount; i += 17 {
			src := seg.SourceTime(i, 30)
			got := clock.At(src)
			want := float64(seg.FirstFrame+i) / 30
			if !nearf(got, want, 1e-6) {
				t.Errorf("span %v frame %d: clock.At(%v)=%v, want %v", seg.StartSec, i, src, got, want)
			}
		}
	}
}

func TestSpeedAtHonoursClipIndex(t *testing.T) {
	regions := []scene.SceneSpeedRegion{{ClipIndex: intPtr(1), StartSec: 0, EndSec: 5, Speed: 3}}
	if got := SpeedAt(regions, 0, 2); got != 1 {
		t.Errorf("other clip's region matched: %v", got)
	}
	if got := SpeedAt(regions, 1, 2); got != 3 {
		t.Errorf("clip 1 speed = %v, want 3", got)
	}
	legacy := []scene.SceneSpeedRegion{{StartSec: 0, EndSec: 5, Speed: 2}}
	if got := SpeedAt(legacy, 7, 2); got != 2 {
		t.Errorf("legacy region (no clipIndex) must apply, got %v", got)
	}
	if got := SpeedAt(regions, 1, 5); got != 1 {
		t.Errorf("end is exclusive, got %v", got)
	}
}

func TestScreenClockIsContinuousAndInvertible(t *testing.T) {
	regions := []scene.SceneSpeedRegion{{StartSec: 2, EndSec: 6, Speed: 2}}
	clock := NewScreenClock(regions, 0)
	if got := clock.At(1); got != 1 {
		t.Errorf("At(1) = %v", got)
	}
	if got := clock.At(2); got != 2 {
		t.Errorf("At(2) = %v", got)
	}
	if got := clock.At(6); !nearf(float64(got), 4, 1e-6) {
		t.Errorf("At(6) = %v, want 4", got)
	}
	if got := clock.At(10); !nearf(float64(got), 8, 1e-6) {
		t.Errorf("At(10) = %v, want 8", got)
	}
	for _, s := range []float32{0.5, 1.5, 2.5, 3.9, 5, 7.2, 9.5} {
		back := clock.SourceAt(clock.At(s))
		if !nearf(float64(back), float64(s), 1e-4) {
			t.Errorf("source round trip %v -> %v", s, back)
		}
	}
}

func TestOverlappingSpeedRegionsFirstWins(t *testing.T) {
	regions := []scene.SceneSpeedRegion{
		{StartSec: 0, EndSec: 5, Speed: 2},
		{StartSec: 3, EndSec: 8, Speed: 4},
	}
	segs := SpeedSegmentsForWindow(regions, 0, 10, 0, 30)
	if len(segs) != 3 || segs[0].EndSec != 5 || segs[0].Speed != 2 ||
		segs[1].StartSec != 5 || segs[1].EndSec != 8 || segs[1].Speed != 4 ||
		segs[2].StartSec != 8 || segs[2].EndSec != 10 || segs[2].Speed != 1 {
		t.Fatalf("overlap resolution wrong: %+v", segs)
	}
	clock := NewScreenClock(regions, 0)
	if got := clock.At(4); !nearf(float64(got), 2, 1e-6) {
		t.Errorf("overlapping clock At(4)=%v, want 2", got)
	}
}

func TestProgrammeClockStartsAfterPreviousClips(t *testing.T) {
	s := &scene.Scene{
		Clips: []scene.SceneClip{
			{ScreenPath: "a.mp4", SourceStartSec: 0, SourceEndSec: 10},
			{ScreenPath: "b.mp4", SourceStartSec: 0, SourceEndSec: 5},
		},
	}
	clock, ok := ProgrammeClockForClip(s, 1, 30)
	if !ok {
		t.Fatal("clock missing")
	}
	if got := clock.At(0); !nearf(got, 10, 1e-6) {
		t.Errorf("clip 1 at(0) = %v, want 10", got)
	}
	if got := clock.At(5); !nearf(got, 15, 1e-6) {
		t.Errorf("clip 1 at(5) = %v, want 15", got)
	}
	if _, ok := ProgrammeClockForClip(s, 2, 30); ok {
		t.Error("out-of-range clip must not produce a clock")
	}
	if _, ok := ProgrammeClockForClip(s, 0, 0); ok {
		t.Error("bad fps must not produce a clock")
	}
}
