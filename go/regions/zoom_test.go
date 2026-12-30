package regions

import (
	"math"
	"testing"

	"windowrec.local/compositor/scene"
)

func TestEasingCurves(t *testing.T) {
	if !near(CubicBezier(0.16, 1.0, 0.3, 1.0, 0), 0, 1e-5) ||
		!near(CubicBezier(0.16, 1.0, 0.3, 1.0, 1), 1, 1e-5) {
		t.Error("easeOutScreenStudio endpoints wrong")
	}
	mid := EaseOutScreenStudio(0.5)
	if !(mid > 0.5 && mid < 1) {
		t.Errorf("easeOutScreenStudio(0.5) = %v", mid)
	}
	if !near(EaseSpring(0), 0, 1e-6) || !near(EaseSpring(1), 1, 1e-6) {
		t.Errorf("EaseSpring endpoints: %v %v", EaseSpring(0), EaseSpring(1))
	}
	if !near(ScaleLerp(1, 4, 0.5), 2, 1e-5) {
		t.Errorf("ScaleLerp(1,4,0.5) = %v, want 2", ScaleLerp(1, 4, 0.5))
	}
	if !near(ZoomTransitionS(1), 0.6, 1e-6) || ZoomTransitionS(5) <= ZoomTransitionS(1.8) {
		t.Error("zoom transition duration must grow with log scale")
	}
}

func TestZoomRegionStrengthEnvelopeAndUnderTrim(t *testing.T) {
	clock := ScreenClock{}
	r := scene.SceneZoomRegion{StartSec: 2, EndSec: 4, Scale: 1.8}
	window := ZoomTransitionS(r.Scale)
	if got := ZoomRegionStrength(r, float32(2-window)-0.01, clock); got != 0 {
		t.Errorf("before window strength = %v", got)
	}
	if got := ZoomRegionStrength(r, 2, clock); !near(got, 1, 1e-5) {
		t.Errorf("at start strength = %v", got)
	}
	if got := ZoomRegionStrength(r, 3, clock); got != 1 {
		t.Errorf("inside strength = %v", got)
	}
	if got := ZoomRegionStrength(r, 4, clock); got != 1 {
		t.Errorf("at end strength = %v", got)
	}
	if got := ZoomRegionStrength(r, float32(4)+window+0.01, clock); got != 0 {
		t.Errorf("after window strength = %v", got)
	}
	rise := ZoomRegionStrength(r, 2-window*0.5, clock)
	if !(rise > 0 && rise < 1) {
		t.Errorf("mid ease-in strength = %v", rise)
	}

	trimmed := r
	trimmed.UnderTrim = true
	if got := ZoomRegionStrength(trimmed, 2-window*0.5, clock); got != 0 {
		t.Errorf("under-trim before start = %v, want 0", got)
	}
	if got := ZoomRegionStrength(trimmed, 3, clock); got != 1 {
		t.Errorf("under-trim inside = %v, want 1", got)
	}
}

func barbOpeningDeg(dir string, barb int) float32 {
	segs := ArrowSegmentsViewbox(dir)
	tipX, tipY := segs[barb][0], segs[barb][1]
	shaft := segs[0]
	var backX, backY float32
	if float32(math.Abs(float64(shaft[0]-tipX)))+float32(math.Abs(float64(shaft[1]-tipY))) < 1e-3 {
		backX, backY = shaft[2]-tipX, shaft[3]-tipY
	} else {
		backX, backY = shaft[0]-tipX, shaft[1]-tipY
	}
	bx, by := segs[barb][2]-tipX, segs[barb][3]-tipY
	dot := backX*bx + backY*by
	mag := float32(math.Hypot(float64(backX), float64(backY))) *
		float32(math.Hypot(float64(bx), float64(by)))
	return float32(math.Acos(math.Min(1, math.Max(-1, float64(dot/mag))))) * 180 / math.Pi
}

func TestEveryArrowheadOpensAtSameAngle(t *testing.T) {
	for _, dir := range []string{"up", "down", "left", "right", "up-right", "up-left", "down-right", "down-left"} {
		for barb := 1; barb <= 2; barb++ {
			deg := barbOpeningDeg(dir, barb)
			if math.Abs(float64(deg)-45) >= 1.0 {
				t.Errorf("%s barb %d opens at %.1f deg, want 45", dir, barb, deg)
			}
		}
	}
}

func TestDiagonalHeadAsLargeAsCardinal(t *testing.T) {
	segLen := func(seg [4]float32) float32 {
		return float32(math.Hypot(float64(seg[2]-seg[0]), float64(seg[3]-seg[1])))
	}
	cardinal := segLen(ArrowSegmentsViewbox("up")[1])
	for _, dir := range []string{"up-right", "up-left", "down-right", "down-left"} {
		for barb := 1; barb <= 2; barb++ {
			l := segLen(ArrowSegmentsViewbox(dir)[barb])
			if math.Abs(float64(l-cardinal)) >= 0.2 {
				t.Errorf("%s barb %d len %v != cardinal %v", dir, barb, l, cardinal)
			}
		}
	}
}

func TestArrowGeometryMatchesSvgAndCentres(t *testing.T) {
	if ArrowSegmentsViewbox("sideways") != ArrowSegmentsViewbox("right") {
		t.Error("unknown direction must fall back to right")
	}
	if ArrowSegmentsViewbox("up")[0] != ([4]float32{50, 20, 50, 80}) {
		t.Error("up shaft mismatch")
	}
	segs, half := ArrowLocalGeometry("right", 10, [2]float32{100, 100})
	if segs[0] != ([4]float32{20, 50, 80, 50}) || !near(half, 5, 1e-6) {
		t.Errorf("square quad: %v half=%v", segs[0], half)
	}
	segs, half = ArrowLocalGeometry("right", 4, [2]float32{400, 200})
	if segs[0] != ([4]float32{140, 100, 260, 100}) || !near(half, 4, 1e-6) {
		t.Errorf("wide quad: %v half=%v", segs[0], half)
	}
	segs, _ = ArrowLocalGeometry("up", 4, [2]float32{100, 300})
	if segs[0] != ([4]float32{50, 120, 50, 180}) {
		t.Errorf("tall quad: %v", segs[0])
	}
	if _, half = ArrowLocalGeometry("right", -5, [2]float32{100, 100}); half != 0 {
		t.Errorf("negative stroke half = %v, want 0", half)
	}
}
