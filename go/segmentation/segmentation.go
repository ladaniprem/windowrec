// Package segmentation ports the portable parts of
// crates/compositor/src/segmentation.rs: model constants, runtime availability
// check, 30 Hz rate limiter, RGB→tensor normalization, mask conversion and the
// overwrite-latest inference worker. ONNX Runtime session load/run stays in the
// native layer behind the Segmenter interface.
package segmentation

import (
	"fmt"
	"os"
	"sync"
	"time"
)

const (
	ModelWidth     uint32 = 256
	ModelHeight    uint32 = 144
	IntraOpThreads        = 2
)

// RuntimeAvailable reports whether ORT_DYLIB_PATH points to an existing file.
func RuntimeAvailable() bool {
	p := os.Getenv("ORT_DYLIB_PATH")
	if p == "" {
		return false
	}
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}

// RateLimiter admits one frame per interval (30 Hz default vs render cadence).
type RateLimiter struct {
	interval time.Duration
	last     time.Time
	hasLast  bool
}

// NewRateLimiter creates a limiter at hz (min 1).
func NewRateLimiter(hz uint32) *RateLimiter {
	if hz < 1 {
		hz = 1
	}
	return &RateLimiter{interval: time.Duration(float64(time.Second) / float64(hz))}
}

// ShouldRun reports whether enough time elapsed since the last admitted call.
func (r *RateLimiter) ShouldRun(now time.Time) bool {
	if r.hasLast && now.Sub(r.last) < r.interval {
		return false
	}
	r.last = now
	r.hasLast = true
	return true
}

// NormalizeRGB validates an interleaved RGB8 frame of model size and scales it to
// 0..1 floats in NHWC order.
func NormalizeRGB(rgb []byte) ([]float32, error) {
	expected := int(ModelWidth * ModelHeight * 3)
	if len(rgb) != expected {
		return nil, fmt.Errorf("frame of %d bytes, %d expected", len(rgb), expected)
	}
	out := make([]float32, expected)
	for i, v := range rgb {
		out[i] = float32(v) * (1.0 / 255.0)
	}
	return out, nil
}

// MaskFromFloats validates a model output mask (sigmoïd 0..1) and packs it to u8 0..255.
func MaskFromFloats(mask []float32) ([]byte, error) {
	expected := int(ModelWidth * ModelHeight)
	if len(mask) != expected {
		return nil, fmt.Errorf("mask of %d values, %d expected", len(mask), expected)
	}
	out := make([]byte, expected)
	for i, v := range mask {
		if v < 0 {
			v = 0
		} else if v > 1 {
			v = 1
		}
		out[i] = byte(v * 255)
	}
	return out, nil
}

// Segmenter is the loaded ONNX session (native in production).
type Segmenter interface {
	Run(rgb []byte) ([]byte, error)
}

// SegmentationWorker is a single-slot inference worker that drops stale frames
// instead of queueing them.
type SegmentationWorker struct {
	mu      sync.Mutex
	pending []byte
	has     bool
	ready   chan struct{}
	stop    chan struct{}
	done    chan struct{}
	once    sync.Once
}

// NewSegmentationWorker starts the inference thread calling onMask on success.
func NewSegmentationWorker(segmenter Segmenter, onMask func(mask []byte, w, h uint32)) *SegmentationWorker {
	w := &SegmentationWorker{
		ready: make(chan struct{}, 1),
		stop:  make(chan struct{}),
		done:  make(chan struct{}),
	}
	go func() {
		defer close(w.done)
		for {
			select {
			case <-w.stop:
				return
			case <-w.ready:
			}
			w.mu.Lock()
			if !w.has {
				w.mu.Unlock()
				continue
			}
			frame := w.pending
			w.pending = nil
			w.has = false
			w.mu.Unlock()
			mask, err := segmenter.Run(frame)
			if err != nil {
				continue
			}
			if onMask != nil {
				onMask(mask, ModelWidth, ModelHeight)
			}
		}
	}()
	return w
}

// Submit deposits a frame, overwriting any unconsumed pending frame.
func (w *SegmentationWorker) Submit(rgb []byte) {
	w.mu.Lock()
	w.pending = append([]byte{}, rgb...)
	w.has = true
	w.mu.Unlock()
	select {
	case w.ready <- struct{}{}:
	default:
	}
}

// Close stops the worker and joins its thread; safe to call more than once.
func (w *SegmentationWorker) Close() {
	w.once.Do(func() {
		close(w.stop)
		<-w.done
	})
}
