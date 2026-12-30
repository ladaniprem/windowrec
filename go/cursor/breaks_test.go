package cursor

import (
	"math"
	"testing"
)

func lureSamples(n int, fn func(t float32) float32) []Sample {
	out := make([]Sample, n+1)
	for i := 0; i <= n; i++ {
		t := float32(i) / 30
		out[i] = Sample{T: t, X: fn(t), Y: 0.5}
	}
	return out
}

func TestSmoothedWithBreaksWithoutBreaksUnchanged(t *testing.T) {
	raw := New(lureSamples(60, func(t float32) float32 { return 0.1 + 0.6*t }), nil, nil)
	for _, tm := range []float32{0, 0.7, 1.3, 2.0} {
		ax, ay, okA := raw.SmoothedWithBreaks(0.4, nil).At(tm)
		bx, by, okB := raw.Smoothed(0.4).At(tm)
		if ax != bx || ay != by || okA != okB {
			t.Errorf("t=%v breaks none: got %v,%v want %v,%v", tm, ax, ay, bx, by)
		}
	}
}

func TestBreakRestartsSpringAndExactBetweenGrid(t *testing.T) {
	raw := New(lureSamples(120, func(t float32) float32 {
		if t < 2 {
			return 0.1
		}
		return 0.9
	}), nil, nil)
	lagX, _, _ := raw.Smoothed(0.5).At(2.05)
	restX, _, _ := raw.SmoothedWithBreaks(0.5, []float32{2.0}).At(2.05)
	if !(lagX < 0.8) {
		t.Errorf("without break spring should lag: %v", lagX)
	}
	if math.Abs(float64(restX-0.9)) >= 1e-3 {
		t.Errorf("after break should start on pointer: %v", restX)
	}
	atBreak := float32(2.001)
	targetX, _, _ := raw.At(atBreak)
	gotX, _, _ := raw.SmoothedWithBreaks(0.5, []float32{atBreak}).At(atBreak)
	if math.Abs(float64(gotX-targetX)) >= 1e-4 {
		t.Errorf("off-grid break: got %v want pointer %v", gotX, targetX)
	}
}

func TestBreakAfterLastSampleAndSorting(t *testing.T) {
	raw := New([]Sample{{0, 0.1, 0.5}, {1, 0.9, 0.5}}, nil, nil)
	cut := math.Float32frombits(math.Float32bits(0.5) + 17)
	track := raw.SmoothedWithBreaks(0.5, []float32{cut})
	for i := 1; i < len(track.samples); i++ {
		if track.samples[i-1].T > track.samples[i].T {
			t.Fatalf("samples not sorted at %d: %v > %v", i, track.samples[i-1].T, track.samples[i].T)
		}
	}
	gx, gy, _ := track.At(cut)
	rx, ry, _ := raw.At(cut)
	if gx != rx || gy != ry {
		t.Errorf("at cut = %v,%v want raw %v,%v", gx, gy, rx, ry)
	}

	rawLate := New(lureSamples(60, func(t float32) float32 {
		if t < 1.9 {
			return 0.1
		}
		return 0.9
	}), nil, nil)
	smX, _, _ := rawLate.Smoothed(0.5).At(2.5)
	if !(smX < 0.85) {
		t.Errorf("unbroken spring should not have arrived: %v", smX)
	}
	for _, at := range []float32{2.0, 2.5} {
		x, _, _ := rawLate.SmoothedWithBreaks(0.5, []float32{at}).At(at)
		if math.Abs(float64(x-0.9)) >= 1e-6 {
			t.Errorf("at %v x=%v want pointer 0.9", at, x)
		}
	}
	// A cut after the telemetry end keeps the smoothed endpoint before it.
	unbroken := rawLate.Smoothed(0.5)
	lateTrack := rawLate.SmoothedWithBreaks(0.5, []float32{2.5})
	for _, tm := range []float32{1.0, 2.0, 2.25, 2.49} {
		ax, ay, okA := lateTrack.At(tm)
		bx, by, okB := unbroken.At(tm)
		if ax != bx || ay != by || okA != okB {
			t.Errorf("before late cut t=%v: %v,%v vs %v,%v", tm, ax, ay, bx, by)
		}
	}
	for _, tm := range []float32{2.5, 3.0} {
		x, _, _ := lateTrack.At(tm)
		if math.Abs(float64(x-0.9)) >= 1e-6 {
			t.Errorf("after late cut t=%v x=%v want 0.9", tm, x)
		}
	}
}

func TestBreakPreservesOutgoingSpringAndCamera(t *testing.T) {
	raw := New([]Sample{{0, 0.1, 0.5}, {1, 0.9, 0.5}}, nil, nil)
	before := raw.SmoothedWithBreaks(0.5, []float32{0.6})
	for _, cut := range []float32{0.601, 0.617, 1.0} {
		track := raw.SmoothedWithBreaks(0.5, []float32{0.6, cut})
		x, _, _ := track.At(cut - 0.0001)
		expected, _, _ := before.At(cut - 0.0001)
		if math.Abs(float64(x-expected)) >= 1e-6 {
			t.Errorf("outgoing spring before %v: %v vs %v", cut, x, expected)
		}
		gx, gy, _ := track.At(cut)
		rx, ry, _ := raw.At(cut)
		if gx != rx || gy != ry {
			t.Errorf("at cut %v: %v,%v want raw %v,%v", cut, gx, gy, rx, ry)
		}
	}

	// Auto-focus camera framing is unchanged by the break.
	sweep := func(t float32) float32 {
		if t < 2 {
			return 0.2 + 0.3*t
		}
		d := t - 2
		if d > 1 {
			d = 1
		}
		return 0.9 - 0.6*d
	}
	rawCam := New(lureSamples(150, sweep), nil, nil)
	unbroken := rawCam.Smoothed(0.5)
	track := rawCam.SmoothedWithBreaks(0.5, []float32{2.0})
	x1, _, _ := track.At(2.1)
	x2, _, _ := unbroken.At(2.1)
	if x1 == x2 {
		t.Error("drawn cursor should restart at the break")
	}
	for i := 0; i <= 60; i++ {
		tm := 2.0 + float32(i)/30
		ax, ay, okA := track.FollowAt(tm)
		bx, by, okB := unbroken.FollowAt(tm)
		if ax != bx || ay != by || okA != okB {
			t.Errorf("camera target at %v differs: %v,%v vs %v,%v", tm, ax, ay, bx, by)
		}
		for _, t0 := range []float32{2.14, 1.5} {
			fx, fy, fok := track.FollowInView(t0, tm, 4.5, 1.6, WholeFrame)
			gx, gy, gok := unbroken.FollowInView(t0, tm, 4.5, 1.6, WholeFrame)
			if fx != gx || fy != gy || fok != gok {
				t.Errorf("auto-focus view at %v from %v differs", tm, t0)
			}
		}
	}
}

func TestSmoothingGridBytes(t *testing.T) {
	raw := New([]Sample{{T: 0, X: 0.1, Y: 0.5}, {T: 2, X: 0.5, Y: 0.5}}, nil, nil)
	// duration 2s => ceil(480)+2 = 482 points; (3*482 + 2*breaks)*12.
	if got := raw.SmoothingGridBytes(0.5, 2); got != (3*482+4)*12 {
		t.Errorf("grid bytes = %d want %d", got, (3*482+4)*12)
	}
	if got := raw.SmoothingGridBytes(0, 2); got != 0 {
		t.Errorf("zero factor grid bytes = %d want 0", got)
	}
	if got := New(nil, nil, nil).SmoothingGridBytes(0.5, 0); got != 0 {
		t.Errorf("single sample grid bytes = %d want 0", got)
	}
}
