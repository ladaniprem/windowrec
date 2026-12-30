package segmentation

import (
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

func TestRateLimiterCadence(t *testing.T) {
	rl := NewRateLimiter(30)
	t0 := time.Now()
	if !rl.ShouldRun(t0) {
		t.Fatal("first frame must pass")
	}
	if rl.ShouldRun(t0.Add(10 * time.Millisecond)) {
		t.Error("10ms < 33ms")
	}
	if rl.ShouldRun(t0.Add(33 * time.Millisecond)) {
		t.Error("exactly under interval must not pass")
	}
	if !rl.ShouldRun(t0.Add(34 * time.Millisecond)) {
		t.Error("past interval must pass")
	}
	if rl.ShouldRun(t0.Add(40 * time.Millisecond)) {
		t.Error("step must restart from last accepted")
	}
	if !rl.ShouldRun(t0.Add(68 * time.Millisecond)) {
		t.Error("34+34ms should be admitted")
	}
	// 60 Hz render loop admits about 30 inferences per second.
	rl2 := NewRateLimiter(30)
	admitted := 0
	for i := 0; i < 60; i++ {
		if rl2.ShouldRun(t0.Add(time.Duration(float64(16_667*time.Microsecond) * float64(i)))) {
			admitted++
		}
	}
	if admitted != 30 {
		t.Errorf("60 Hz loop admitted = %d want 30", admitted)
	}
	if NewRateLimiter(1).interval != time.Second {
		t.Error("min hz 1 interval wrong")
	}
}

func TestRuntimeAvailable(t *testing.T) {
	t.Setenv("ORT_DYLIB_PATH", "")
	if RuntimeAvailable() {
		t.Error("empty env must be unavailable")
	}
	dir := t.TempDir()
	p := filepath.Join(dir, "onnxruntime.dll")
	_ = os.WriteFile(p, []byte("x"), 0o644)
	t.Setenv("ORT_DYLIB_PATH", p)
	if !RuntimeAvailable() {
		t.Error("existing file should be available")
	}
	t.Setenv("ORT_DYLIB_PATH", filepath.Join(dir, "missing.dll"))
	if RuntimeAvailable() {
		t.Error("missing file must be unavailable")
	}
	t.Setenv("ORT_DYLIB_PATH", dir)
	if RuntimeAvailable() {
		t.Error("directory is not a library")
	}
}

func TestNormalizeRGBAndMaskFromFloats(t *testing.T) {
	frame := make([]byte, int(ModelWidth*ModelHeight*3))
	frame[0] = 255
	frame[1] = 0
	frame[2] = 128
	norm, err := NormalizeRGB(frame)
	if err != nil {
		t.Fatal(err)
	}
	if len(norm) != len(frame) || norm[0] != 1 || norm[1] != 0 || norm[2] != float32(128.0/255.0) {
		t.Errorf("normalized = %v,%v,%v", norm[0], norm[1], norm[2])
	}
	if _, err := NormalizeRGB(make([]byte, 12)); err == nil {
		t.Error("wrong frame size must error")
	}
	maskIn := make([]float32, int(ModelWidth*ModelHeight))
	maskIn[0] = -1
	maskIn[1] = 2
	maskIn[2] = 0.5
	mask, err := MaskFromFloats(maskIn)
	if err != nil {
		t.Fatal(err)
	}
	if len(mask) != int(ModelWidth*ModelHeight) {
		t.Errorf("mask len = %d", len(mask))
	}
	if mask[0] != 0 || mask[1] != 255 || mask[2] != 127 {
		t.Errorf("mask values = %v,%v,%v", mask[0], mask[1], mask[2])
	}
	if _, err := MaskFromFloats(make([]float32, 3)); err == nil {
		t.Error("wrong mask size must error")
	}
}

type fakeSegmenter struct {
	runCount atomic.Int32
	delay    time.Duration
	fail     bool
}

func (f *fakeSegmenter) Run(rgb []byte) ([]byte, error) {
	f.runCount.Add(1)
	if f.delay > 0 {
		time.Sleep(f.delay)
	}
	if f.fail {
		return nil, os.ErrInvalid
	}
	return make([]byte, int(ModelWidth*ModelHeight)), nil
}

func TestWorkerDropsStaleFramesAndCloses(t *testing.T) {
	seg := &fakeSegmenter{delay: 5 * time.Millisecond}
	var masks atomic.Int32
	var lastW, lastH uint32
	w := NewSegmentationWorker(seg, func(mask []byte, ww, hh uint32) {
		if len(mask) != int(ModelWidth*ModelHeight) {
			t.Errorf("mask len = %d", len(mask))
		}
		lastW, lastH = ww, hh
		masks.Add(1)
	})
	frame := make([]byte, int(ModelWidth*ModelHeight*3))
	for i := 0; i < 100; i++ {
		w.Submit(frame)
	}
	deadline := time.Now().Add(2 * time.Second)
	for masks.Load() == 0 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	// Let a few inferences drain; the overwrite-latest slot means far fewer than 100 ran.
	time.Sleep(150 * time.Millisecond)
	done := seg.runCount.Load()
	w.Close()
	w.Close() // idempotent
	if done == 0 {
		t.Fatal("worker processed nothing")
	}
	if done >= 100 {
		t.Errorf("%d inferences for 100 submits: queue accumulated instead of dropping", done)
	}
	if lastW != ModelWidth || lastH != ModelHeight {
		t.Errorf("callback dims = %dx%d", lastW, lastH)
	}

	// Failed inference frames are skipped, worker survives and still closes cleanly.
	failing := &fakeSegmenter{fail: true}
	calls := 0
	w2 := NewSegmentationWorker(failing, func([]byte, uint32, uint32) { calls++ })
	for i := 0; i < 5; i++ {
		w2.Submit(frame)
	}
	time.Sleep(30 * time.Millisecond)
	w2.Close()
	if calls != 0 || failing.runCount.Load() == 0 {
		t.Errorf("failing worker calls=%d runs=%d", calls, failing.runCount.Load())
	}
}
