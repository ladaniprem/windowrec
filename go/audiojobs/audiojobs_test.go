package audiojobs

import (
	"sync/atomic"
	"testing"
	"time"

	"windowrec.local/compositor/exportcontrol"
)

func TestResultsIndexedByClipNotCompletionOrder(t *testing.T) {
	j := New[string](3)
	j.Spawn(0, func() string {
		time.Sleep(60 * time.Millisecond)
		return "zero"
	})
	j.Spawn(1, func() string { return "one" })
	j.Spawn(2, func() string { return "two" })
	got := j.IntoResults()
	want := []string{"zero", "one", "two"}
	for i, w := range want {
		if got[i] == nil || *got[i] != w {
			t.Fatalf("slot %d = %v, want %q", i, got[i], w)
		}
	}
}

func TestClipWithoutJobKeepsEmptySlot(t *testing.T) {
	j := New[uint32](3)
	j.Spawn(1, func() uint32 { return 7 })
	got := j.IntoResults()
	if got[0] != nil || got[1] == nil || *got[1] != 7 || got[2] != nil {
		t.Fatalf("unexpected slots: %v", got)
	}
}

func TestNeverMoreThanCapRunAtOnce(t *testing.T) {
	var live, peak atomic.Int32
	j := New[int](32)
	for index := 0; index < 32; index++ {
		idx := index
		j.Spawn(idx, func() int {
			now := live.Add(1)
			for {
				p := peak.Load()
				if now <= p || peak.CompareAndSwap(p, now) {
					break
				}
			}
			time.Sleep(5 * time.Millisecond)
			live.Add(-1)
			return idx
		})
	}
	results := j.IntoResults()
	if len(results) != 32 {
		t.Fatalf("results = %d, want 32", len(results))
	}
	for i, r := range results {
		if r == nil || *r != i {
			t.Fatalf("slot %d = %v, want %d", i, r, i)
		}
	}
	if p := peak.Load(); p > MaxInflightAudioJobs {
		t.Fatalf("peak %d exceeds cap %d", p, MaxInflightAudioJobs)
	}
}

func TestPanickingJobLeavesClipSilent(t *testing.T) {
	j := New[uint32](2)
	j.Spawn(0, func() uint32 { panic("decode impossible") })
	j.Spawn(1, func() uint32 { return 42 })
	got := j.IntoResults()
	if got[0] != nil || got[1] == nil || *got[1] != 42 {
		t.Fatalf("unexpected slots: %v", got)
	}
}

func TestCloseJoinsJobsAndCancelsControl(t *testing.T) {
	var finished atomic.Int32
	j := New[int](4)
	for i := 0; i < 4; i++ {
		j.Spawn(i, func() int {
			time.Sleep(20 * time.Millisecond)
			finished.Add(1)
			return 1
		})
	}
	j.Close()
	if finished.Load() != 4 {
		t.Fatalf("jobs still running after Close: %d/4 finished", finished.Load())
	}

	control := exportcontrol.New()
	j2 := WithControl[int](1, control)
	j2.Spawn(0, func() int {
		for control.Check() == nil {
			time.Sleep(5 * time.Millisecond)
		}
		return 1
	})
	j2.Close()
	if control.Check() == nil {
		t.Fatal("Close must cancel the shared ExportControl for in-flight jobs")
	}
}

func TestCancelledControlSkipsImmediately(t *testing.T) {
	control := exportcontrol.New()
	control.Cancel()
	if control.Check() == nil {
		t.Fatal("cancelled control must report ErrCancelled")
	}
}
