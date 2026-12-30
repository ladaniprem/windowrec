package zoom

import (
	"math"
	"testing"

	"windowrec.local/compositor/cursor"
	"windowrec.local/compositor/regions"
)

func trackSamples(samples []cursor.Sample) *cursor.CursorTrack {
	return cursor.New(samples, nil, nil)
}

func TestDynamicTiltNeedsGateAndTrack(t *testing.T) {
	if got := DynamicTilt(1, nil, cursor.WholeFrame, 1, [3]float32{}); got != ([3]float32{}) {
		t.Errorf("nil track tilt = %v", got)
	}
	tr := trackSamples([]cursor.Sample{{T: 0, X: 0, Y: 0.5}, {T: 1, X: 1, Y: 0.5}})
	if got := DynamicTilt(0.5, tr, cursor.WholeFrame, 0.5, [3]float32{}); got != ([3]float32{}) {
		t.Errorf("gate below threshold must be zero, got %v", got)
	}
}

func TestDynamicTiltLeansIntoTheGesture(t *testing.T) {
	// Pointer swipes right: Y grows (+), bounded by the budget.
	tr := trackSamples([]cursor.Sample{{T: 0, X: 0, Y: 0.5}, {T: 1, X: 1, Y: 0.5}})
	impact := [3]float32{}
	right := DynamicTilt(0.5, tr, cursor.WholeFrame, 1, impact)
	if !(right[1] > 0 && right[1] <= regions.DynamicTiltBudget[1]) {
		t.Errorf("right swipe tilt = %v, want (0, +Y] bounded", right)
	}
	// Pointer swipes down: X goes negative.
	down := trackSamples([]cursor.Sample{{T: 0, X: 0.5, Y: 0}, {T: 1, X: 0.5, Y: 1}})
	got := DynamicTilt(0.5, down, cursor.WholeFrame, 1, impact)
	if !(got[0] < 0 && got[0] >= -regions.DynamicTiltBudget[0]) {
		t.Errorf("down swipe tilt = %v, want [-X, 0)", got)
	}
}

func TestDynamicTiltAddsImpactAndAppliesGate(t *testing.T) {
	impact := [3]float32{1.0, 2.0, 0}
	withTrack := trackSamples([]cursor.Sample{{T: 0, X: 0.5, Y: 0.5}, {T: 1, X: 0.5, Y: 0.5}})
	full := DynamicTilt(0.5, withTrack, cursor.WholeFrame, 1, impact)
	if full != ([3]float32{1.0, 2.0, 0}) {
		t.Errorf("impact only = %v, want [1 2 0]", full)
	}
	half := DynamicTilt(0.5, withTrack, cursor.WholeFrame, 0.925, impact)
	if !(half[0] < full[0] && half[0] > 0) {
		t.Errorf("gate must scale the sum: full=%v half=%v", full, half)
	}
	if full[2] != 0 || half[2] != 0 {
		t.Error("roll (Z) must stay 0")
	}
}

func rightAimFloat() func(float32, float32) ([2]float32, bool) {
	return func(x, y float32) ([2]float32, bool) { return [2]float32{x, y}, true }
}

func TestClickImpactPivotsClickedSide(t *testing.T) {
	clickTime := float32(1.0)
	tr := cursor.New([]cursor.Sample{{T: 0, X: 0.6, Y: 0.5}, {T: clickTime, X: 0.9, Y: 0.5}}, []float32{clickTime}, nil)
	// The tap trough sits at e ~0.1904 of the 0.26 s window.
	tAt := clickTime + 0.26*0.19
	got := ClickImpact(tAt, tr, [2]float32{0, 10}, rightAimFloat())
	if !(got[1] > 1.5 && got[1] <= clickImpactDeg) {
		t.Errorf("right-edge click Y = %v, want near +%v", got[1], clickImpactDeg)
	}
	if got[0] != 0 || got[2] != 0 {
		t.Errorf("right-edge click other axes = %v", got)
	}
	// Outside the source window nothing happens.
	if no := ClickImpact(tAt, tr, [2]float32{1.5, 10}, rightAimFloat()); no != ([3]float32{}) {
		t.Errorf("outside window click = %v, want zero", no)
	}
	// Outside the visible cut (aim false) nothing happens.
	noAim := func(float32, float32) ([2]float32, bool) { return [2]float32{}, false }
	if no := ClickImpact(tAt, tr, [2]float32{0, 10}, noAim); no != ([3]float32{}) {
		t.Errorf("invisible click = %v, want zero", no)
	}
}

func TestClickPressRecoilsAtContact(t *testing.T) {
	clickTime := float32(1.0)
	tr := cursor.New([]cursor.Sample{{T: 0, X: 0.5, Y: 0.5}, {T: clickTime, X: 0.5, Y: 0.5}}, []float32{clickTime}, nil)
	atTrough := ClickPress(clickTime+0.26*0.19, tr, [2]float32{0, 10}, rightAimFloat())
	if !(atTrough < -0.9 && atTrough >= -1) {
		t.Errorf("click press at trough = %v, want near -1", atTrough)
	}
	if got := ClickPress(clickTime+5, tr, [2]float32{0, 10}, rightAimFloat()); got != 0 {
		t.Errorf("click press long after = %v, want 0", got)
	}
}

func TestClickImpactDoubleClickStaysBounded(t *testing.T) {
	tr := cursor.New([]cursor.Sample{{T: 0, X: 0.9, Y: 0.9}, {T: 1, X: 0.9, Y: 0.9}, {T: 1.03, X: 0.9, Y: 0.9}}, []float32{1.0, 1.03}, nil)
	got := ClickImpact(1.03+0.26*0.19, tr, [2]float32{0, 10}, rightAimFloat())
	for i, v := range got {
		if math.Abs(float64(v)) > float64(clickImpactDeg)+1e-4 {
			t.Errorf("component %d = %v exceeds A=%v", i, v, clickImpactDeg)
		}
	}
}
