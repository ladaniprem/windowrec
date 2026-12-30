package live

import (
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"windowrec.local/compositor/cursor"
)

func movingCursor() *cursor.CursorTrack {
	samples := make([]cursor.Sample, 121)
	for i := 0; i <= 120; i++ {
		t := float32(i) / 30
		samples[i] = cursor.Sample{T: t, X: float32(i) / 120, Y: 0.5}
	}
	return cursor.New(samples, nil, nil)
}

func smoothedKey(breaks []float32) SmoothedCursorKey {
	return SmoothedCursorKey{Track: "a", Smoothing: 0.5, Breaks: breaks}
}

func waitBuilt(t *testing.T, cache *SmoothedCursors, breaks []float32) *cursor.CursorTrack {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		cache.Drain()
		if tr := cache.find(smoothedKey(breaks)); tr != nil {
			return tr
		}
		if time.Now().After(deadline) {
			t.Fatalf("worker never built %v", breaks)
		}
		time.Sleep(time.Millisecond)
	}
}

func TestOnlyTopTwoBuiltAheadAndShared(t *testing.T) {
	raw := movingCursor()
	cache := NewSmoothedCursors()
	sets := make([][]float32, 6)
	for i := range sets {
		sets[i] = []float32{float32(i) * 0.5}
	}
	cache.Prebuild(raw, "a", 0.5, sets)
	built := make([]*cursor.CursorTrack, 2)
	for i := 0; i < 2; i++ {
		built[i] = waitBuilt(t, cache, sets[i])
	}
	if len(cache.entries) != 2 {
		t.Errorf("entries = %d want 2", len(cache.entries))
	}
	for rep := 0; rep < 3; rep++ {
		for i, b := range sets[:2] {
			got := cache.Smoothed(raw, "a", 0.5, b, [2]float32{b[0], b[0] + 0.5}, true)
			if !got.SharesSamplesWith(built[i]) {
				t.Errorf("%v rebuilt or copied", b)
			}
		}
	}
	expected := raw.SmoothedWithBreaks(0.5, []float32{0.5})
	for _, tm := range []float32{0.5, 1.0, 1.1, 3.5} {
		gx, gy, _ := built[1].At(tm)
		ex, ey, _ := expected.At(tm)
		if gx != ex || gy != ey {
			t.Errorf("worker track at %v = %v,%v want %v,%v", tm, gx, gy, ex, ey)
		}
	}
}

func TestEditKeepsServingTrackUntilReplacementReady(t *testing.T) {
	raw := movingCursor()
	cache := NewSmoothedCursors()
	cache.Prebuild(raw, "a", 0.5, [][]float32{{0.0, 2.0}})
	before := waitBuilt(t, cache, []float32{0, 2})
	if got := cache.Smoothed(raw, "a", 0.5, []float32{0, 2}, [2]float32{0, 1.5}, true); !got.SharesSamplesWith(before) {
		t.Error("serving cache hit should share samples")
	}
	cache.Prebuild(raw, "a", 0.5, [][]float32{{0, 3}})
	shown := cache.Smoothed(raw, "a", 0.5, []float32{0, 3}, [2]float32{0, 1.5}, true)
	after := waitBuilt(t, cache, []float32{0, 3})
	if !shown.SharesSamplesWith(after) {
		if !shown.SharesSamplesWith(before) {
			t.Error("stand-in should share the old serving samples")
		}
		up := cache.Upgrade()
		if up == nil || !up.SharesSamplesWith(after) {
			t.Error("upgrade should deliver the worker-built replacement")
		}
	}
	for _, tm := range []float32{0, 0.5, 1.0, 1.4} {
		ax, ay, _ := shown.At(tm)
		bx, by, _ := after.At(tm)
		if ax != bx || ay != by {
			t.Errorf("stand-in at %v = %v,%v want %v,%v", tm, ax, ay, bx, by)
		}
	}
	if len(cache.entries) != 1 {
		t.Errorf("old track not released: entries=%d", len(cache.entries))
	}
}

func TestEditDiscardsOldWhenReplacementReady(t *testing.T) {
	raw := movingCursor()
	cache := NewSmoothedCursors()
	before := []float32{0, 2}
	after := []float32{0, 3}
	window := [2]float32{0, 1.5}
	cache.Smoothed(raw, "a", 0.5, before, window, true)
	cache.Prebuild(raw, "a", 0.5, [][]float32{after})
	built := waitBuilt(t, cache, after)
	if cache.find(smoothedKey(before)) == nil {
		t.Fatal("old track should still exist before replacement used")
	}
	shown := cache.Smoothed(raw, "a", 0.5, after, window, true)
	if !shown.SharesSamplesWith(built) {
		t.Error("replacement should be used directly")
	}
	if cache.Upgrade() != nil {
		t.Error("no upgrade needed on hit")
	}
	if len(cache.entries) != 1 {
		t.Errorf("entries = %d want 1 (old discarded)", len(cache.entries))
	}
}

func TestEditMovingChainStartStandsIn(t *testing.T) {
	raw := movingCursor()
	cache := NewSmoothedCursors()
	cache.Prebuild(raw, "a", 0.5, [][]float32{{1}})
	before := waitBuilt(t, cache, []float32{1})
	if !cache.Smoothed(raw, "a", 0.5, []float32{1}, [2]float32{1, 3}, true).SharesSamplesWith(before) {
		t.Error("initial build should be shared")
	}
	cache.Prebuild(raw, "a", 0.5, [][]float32{{1.5}})
	shown := cache.Smoothed(raw, "a", 0.5, []float32{1.5}, [2]float32{1.5, 3}, true)
	after := waitBuilt(t, cache, []float32{1.5})
	if !shown.SharesSamplesWith(before) && !shown.SharesSamplesWith(after) {
		t.Error("stand-in built on render thread")
	}
	if shown.SharesSamplesWith(before) {
		up := cache.Upgrade()
		if up == nil || !up.SharesSamplesWith(after) {
			t.Error("upgrade missing after stand-in")
		}
	}
	if cache.Upgrade() != nil {
		t.Error("second upgrade should be nil")
	}
	if len(cache.entries) != 1 {
		t.Errorf("entries = %d want 1", len(cache.entries))
	}
}

func TestFailedDispatchLeavesNoStandIn(t *testing.T) {
	raw := movingCursor()
	cache := NewSmoothedCursors()
	cache.Smoothed(raw, "a", 0.5, []float32{1}, [2]float32{1, 3}, true)
	alive := make(chan struct{})
	close(alive)
	cache.worker = &SmoothingWorker{
		requests:   make(chan smoothingJob, 2),
		built:      make(chan smoothingBuilt),
		generation: &atomic.Uint64{},
		alive:      alive,
	}
	cache.Prebuild(raw, "a", 0.5, [][]float32{{1.5}})
	shown := cache.Smoothed(raw, "a", 0.5, []float32{1.5}, [2]float32{1.5, 3}, true)
	gx, _, _ := shown.At(1.5)
	rx, _, _ := raw.At(1.5)
	if gx != rx {
		t.Errorf("shown at 1.5 = %v want raw %v", gx, rx)
	}
	if cache.awaited != nil {
		t.Error("failed dispatch must not leave a stand-in")
	}
}

func TestFullQueueDefersEdit(t *testing.T) {
	raw := movingCursor()
	cache := NewSmoothedCursors()
	before := cache.Smoothed(raw, "a", 0.5, []float32{0}, [2]float32{0, 1}, false)
	worker := &SmoothingWorker{
		requests:   make(chan smoothingJob, 2),
		built:      make(chan smoothingBuilt, 1),
		generation: &atomic.Uint64{},
		alive:      make(chan struct{}),
	}
	cache.worker = worker
	cache.Prebuild(raw, "a", 0.5, [][]float32{{1.0}, {2.0}})
	cuts := [][]float32{{3.0}}
	cache.Prebuild(raw, "a", 0.5, cuts)
	shown := cache.Smoothed(raw, "a", 0.5, cuts[0], [2]float32{3, 4}, true)
	if !shown.SharesSamplesWith(before) {
		t.Error("deferred edit should stand in with installed track")
	}
	job := <-worker.requests
	if job.free {
		t.Fatal("expected obsolete smoothing build job")
	}
	worker.built <- smoothingBuilt{gen: job.gen, key: job.key, track: nil}
	cache.Prebuild(raw, "a", 0.5, cuts)
	if !cache.isPending(smoothedKey(cuts[0])) {
		t.Error("cuts should now be pending")
	}
	shown = cache.Smoothed(raw, "a", 0.5, cuts[0], [2]float32{3, 4}, false)
	gx, _, _ := shown.At(3.0)
	rx, _, _ := raw.At(3.0)
	if gx != rx {
		t.Errorf("shown at 3 = %v want raw %v", gx, rx)
	}
	if cache.awaited != nil {
		t.Error("no stand-in allowed for clip advance when nothing serves")
	}
}

func TestLateTelemetryResultDiscarded(t *testing.T) {
	raw := movingCursor()
	cache := NewSmoothedCursors()
	worker := &SmoothingWorker{
		requests:   make(chan smoothingJob, 2),
		built:      make(chan smoothingBuilt, 2),
		generation: &atomic.Uint64{},
		alive:      make(chan struct{}),
	}
	cache.worker = worker
	cuts := [][]float32{{1.0}}
	cache.Prebuild(raw, "a", 0.5, cuts)
	job := <-worker.requests
	cache.Invalidate()
	reread := raw.Turned()
	if raw.SameTelemetry(reread) {
		t.Fatal("turned telemetry must differ")
	}
	cache.Prebuild(reread, "a", 0.5, cuts)
	worker.built <- smoothingBuilt{gen: job.gen, key: job.key, track: raw.SmoothedWithBreaks(0.5, cuts[0])}
	cache.Drain()
	if cache.find(smoothedKey(cuts[0])) != nil {
		t.Error("late result from replaced telemetry must be discarded")
	}
	shown := cache.Smoothed(reread, "a", 0.5, cuts[0], [2]float32{1, 3}, true)
	gx, _, _ := shown.At(1.0)
	rx, _, _ := reread.At(1.0)
	if gx != rx {
		t.Errorf("shown at 1 = %v want reread %v", gx, rx)
	}
}

func TestTrackNothingCanStandInForBuiltOnSpot(t *testing.T) {
	raw := movingCursor()
	cache := NewSmoothedCursors()
	got := cache.Smoothed(raw, "a", 0.8, []float32{2}, [2]float32{2, 4}, true)
	expected := raw.SmoothedWithBreaks(0.8, []float32{2})
	gx, gy, _ := got.At(2.5)
	ex, ey, _ := expected.At(2.5)
	if gx != ex || gy != ey {
		t.Errorf("on-spot build = %v,%v want %v,%v", gx, gy, ex, ey)
	}
	if cache.Upgrade() != nil {
		t.Error("no upgrade expected")
	}
}

func TestPrefetchedCursorAdvance(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cursor.json")
	write := func(s string) {
		if err := os.WriteFile(path, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(`{"samples":[{"timeMs":0,"cx":0.1,"cy":0.2}]}`)
	prefetched, ok := LoadPrefetchedCursor(path)
	if !ok {
		t.Fatal("prefetch load failed")
	}
	unchanged := PrefetchedCursorForAdvance(prefetched, path, false, nil)
	if unchanged == nil {
		t.Fatal("unchanged advance nil")
	}
	if x, y, _ := unchanged.At(0); x != 0.1 || y != 0.2 {
		t.Errorf("unchanged at 0 = %v,%v", x, y)
	}
	write("{")
	fallback := PrefetchedCursorForAdvance(prefetched, path, false, nil)
	if fallback == nil || func() bool { x, y, _ := fallback.At(0); return x != 0.1 || y != 0.2 }() {
		t.Error("invalid rewrite should fall back to prefetched track")
	}
	fallback = PrefetchedCursorForAdvance(nil, path, false, unchanged)
	if fallback == nil || func() bool { x, y, _ := fallback.At(0); return x != 0.1 || y != 0.2 }() {
		t.Error("invalid rewrite should fall back to previous track")
	}
	write(`{"samples":[{"timeMs":0,"cx":0.875,"cy":0.2}]}`)
	advanced := PrefetchedCursorForAdvance(prefetched, path, false, nil)
	if advanced == nil || func() bool { x, y, _ := advanced.At(0); return x != 0.875 || y != 0.2 }() {
		t.Error("rewritten sidecar should reload")
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if got := PrefetchedCursorForAdvance(nil, path, false, advanced); got != nil {
		t.Error("missing sidecar with no prefetch must return nil")
	}
}
