package timelinewalk

import "testing"

func TestFrameStepHoldSemantics(t *testing.T) {
	if got := FrameStepFor(Eof(), 0, 10); got != Hold {
		t.Errorf("EOF = %v, want Hold", got)
	}
	if got := FrameStepFor(Unknown(), 0, 10); got != CommitAndStop {
		t.Errorf("Unknown = %v, want CommitAndStop", got)
	}
	if got := FrameStepFor(At(10), 0, 10); got != Commit {
		t.Errorf("exact target must be due: %v", got)
	}
	if got := FrameStepFor(At(10.001), 0, 10); got != Hold {
		t.Errorf("future frame must hold: %v", got)
	}
	if got := FrameStepFor(At(9.5), 0.5, 10); got != Commit {
		t.Errorf("offset brings frame due: %v", got)
	}
	if got := FrameStepFor(At(9.6), 0.5, 10); got != Hold {
		t.Errorf("offset keeps future frame held: %v", got)
	}
}

func TestCoverContainerDuration(t *testing.T) {
	f := func(v float64) *float64 { return &v }
	if got := CoverContainerDuration(nil, -1); got != nil {
		t.Errorf("both unknown = %v", got)
	}
	if got := CoverContainerDuration(f(0.067), 87_000_000); got == nil || *got != 87 {
		t.Errorf("static screen must adopt container duration, got %v", got)
	}
	if got := CoverContainerDuration(f(10), 5_000_000); got == nil || *got != 10 {
		t.Errorf("stream longer wins, got %v", got)
	}
	if got := CoverContainerDuration(nil, 2_000_000); got == nil || *got != 2 {
		t.Errorf("container only = %v", got)
	}
	if got := CoverContainerDuration(f(3.5), 0); got == nil || *got != 3.5 {
		t.Errorf("stream only = %v", got)
	}
}

func TestAcceptsClipStart(t *testing.T) {
	if ok, known := AcceptsClipStart(9.8, 10, 0.5); !known || !ok {
		t.Errorf("within hold tail = %v known=%v, want accept", ok, known)
	}
	if ok, known := AcceptsClipStart(9.4, 10, 0.5); !known || ok {
		// target-current=0.6 > holdTail 0.5, but abs diff 0.6 > tolerance 0.5,
		// current <= target -> false, known
		t.Errorf("beyond tolerance = %v known=%v, want reject", ok, known)
	}
	if ok, known := AcceptsClipStart(10.3, 10, 0.5); !known || !ok {
		t.Errorf("slightly after target within tolerance = %v known=%v, want accept", ok, known)
	}
	if _, known := AcceptsClipStart(11, 10, 0.5); known {
		t.Error("far future frame must be unknown (need first frame)")
	}
}

func TestNextLookBehindDoublesUntilReach(t *testing.T) {
	back, ok := NextLookBehind(0.5, 8, 10)
	if !ok || back != 1 {
		t.Errorf("first step = %v ok=%v, want 1", back, ok)
	}
	back, ok = NextLookBehind(6, 5, 10)
	if !ok || back != 10 {
		t.Errorf("clamped step = %v ok=%v, want 10", back, ok)
	}
	if _, ok := NextLookBehind(10, 5, 10); ok {
		t.Error("reached hole limit must stop")
	}
	if _, ok := NextLookBehind(0.5, 0, 10); ok {
		t.Error("reached stream start must stop")
	}
}
