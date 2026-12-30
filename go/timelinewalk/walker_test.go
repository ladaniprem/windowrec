package timelinewalk

import (
	"fmt"
	"testing"

	"windowrec.local/compositor/regions"
)

func TestWalkClipSegmentsHookOrderAndCounts(t *testing.T) {
	var events []string
	var frames uint64
	segs0 := regions.SpeedSegmentsForWindow(nil, 0, 0.1, 0, 30)
	segs1 := regions.SpeedSegmentsForWindow(nil, 0, 0.1, 0.1, 30)
	total := uint64(0)
	for _, s := range segs0 {
		total += s.FrameCount
	}
	if total != 3 {
		t.Fatalf("segs0 frames = %d want 3", total)
	}
	start := func(clipIdx int, sourceEnd float64, segs []regions.SpeedSegment) error {
		events = append(events, fmt.Sprintf("start:%d:%.1f:%d", clipIdx, sourceEnd, len(segs)))
		return nil
	}
	end := func(clipIdx int, _ float64, count uint64, _ []regions.SpeedSegment) error {
		events = append(events, fmt.Sprintf("end:%d:%d", clipIdx, count))
		return nil
	}
	ok, err := WalkClipSegments(0, 0.1, segs0, &frames, start,
		func(f *uint64, _ *regions.SpeedSegment, _ uint64) (FrameWalk, error) {
			events = append(events, fmt.Sprintf("frame:%d", *f))
			return FrameContinue, nil
		}, end)
	if !ok || err != nil {
		t.Fatalf("walk clip 0: ok=%v err=%v", ok, err)
	}
	ok, err = WalkClipSegments(1, 0.1, segs1, &frames, start,
		func(f *uint64, _ *regions.SpeedSegment, segmentFrame uint64) (FrameWalk, error) {
			if segmentFrame == 1 {
				return FrameEndClip, nil
			}
			events = append(events, fmt.Sprintf("frame:%d", *f))
			return FrameContinue, nil
		}, end)
	if !ok || err != nil {
		t.Fatalf("walk clip 1: ok=%v err=%v", ok, err)
	}
	want := []string{
		"start:0:0.1:1", "frame:0", "frame:1", "frame:2", "end:0:3",
		"start:1:0.1:1", "frame:3", "end:1:1",
	}
	if len(events) != len(want) {
		t.Fatalf("events = %v want %v", events, want)
	}
	for i := range want {
		if events[i] != want[i] {
			t.Errorf("event %d = %q want %q", i, events[i], want[i])
		}
	}
	if frames != 4 {
		t.Errorf("frames = %d want 4", frames)
	}
}

func TestWalkClipSegmentsStopTimelineSkipsClipEnd(t *testing.T) {
	var frames uint64
	stops := 0
	ends := 0
	segs := regions.SpeedSegmentsForWindow(nil, 0, 2, 0, 30)
	ok, err := WalkClipSegments(0, 2, segs, &frames,
		func(int, float64, []regions.SpeedSegment) error { return nil },
		func(f *uint64, _ *regions.SpeedSegment, segmentFrame uint64) (FrameWalk, error) {
			if *f == 1 {
				stops++
				return FrameStopTimeline, nil
			}
			return FrameContinue, nil
		},
		func(int, float64, uint64, []regions.SpeedSegment) error { ends++; return nil })
	if err != nil || ok {
		t.Errorf("stop timeline: ok=%v err=%v want ok=false", ok, err)
	}
	if frames != 1 || stops != 1 || ends != 0 {
		t.Errorf("frames=%d stops=%d ends=%d", frames, stops, ends)
	}
	// Errors propagate from each callback and stop the walk.
	boom := fmt.Errorf("boom")
	if _, err := WalkClipSegments(0, 2, regions.SpeedSegmentsForWindow(nil, 0, 2, 0, 30), &frames,
		func(int, float64, []regions.SpeedSegment) error { return boom },
		func(*uint64, *regions.SpeedSegment, uint64) (FrameWalk, error) { return FrameContinue, nil },
		func(int, float64, uint64, []regions.SpeedSegment) error { return nil }); err != boom {
		t.Errorf("onClipStart error = %v", err)
	}
	if _, err := WalkClipSegments(0, 2, regions.SpeedSegmentsForWindow(nil, 0, 2, 0, 30), &frames,
		func(int, float64, []regions.SpeedSegment) error { return nil },
		func(*uint64, *regions.SpeedSegment, uint64) (FrameWalk, error) { return FrameContinue, boom },
		func(int, float64, uint64, []regions.SpeedSegment) error { return nil }); err != boom {
		t.Errorf("emitFrame error = %v", err)
	}
	if _, err := WalkClipSegments(0, 2, nil, &frames,
		func(int, float64, []regions.SpeedSegment) error { return nil },
		func(*uint64, *regions.SpeedSegment, uint64) (FrameWalk, error) { return FrameContinue, nil },
		func(int, float64, uint64, []regions.SpeedSegment) error { return boom }); err != boom {
		t.Errorf("onClipEnd error = %v", err)
	}
}
