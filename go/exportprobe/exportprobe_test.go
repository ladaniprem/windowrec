package exportprobe

import (
	"testing"
	"time"
)

func TestDisabledTakesNoClock(t *testing.T) {
	Reset()
	t.Setenv("WINDOWREC_EXPORT_PROFILE", "")
	stop := Start(StageCompose)
	stop()
	if count[StageCompose].Load() != 0 {
		t.Fatal("disabled probe recorded a call")
	}
	if Enabled() {
		t.Fatal("Enabled must be false when env is unset")
	}
}

func TestEnabledRecordsCallsAndNanos(t *testing.T) {
	Reset()
	t.Setenv("WINDOWREC_EXPORT_PROFILE", "1")
	if !Enabled() {
		t.Fatal("Enabled must be true for 1")
	}
	stop := Start(StageCompose)
	time.Sleep(2 * time.Millisecond)
	stop()
	if count[StageCompose].Load() != 1 {
		t.Fatalf("want 1 call, got %d", count[StageCompose].Load())
	}
	if nanos[StageCompose].Load() == 0 {
		t.Fatal("want non-zero nanoseconds")
	}
	Report(0.1, 10)
	Reset()
	if count[StageCompose].Load() != 0 || nanos[StageCompose].Load() != 0 {
		t.Fatal("Reset must zero counters")
	}
}
