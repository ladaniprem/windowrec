package regions

import (
	"math"
	"testing"
)

func strPtr(s string) *string { return &s }

func presetLeft() [3]float32  { return Rotation3DFor(strPtr("left")) }
func presetRight() [3]float32 { return Rotation3DFor(strPtr("right")) }

func near(a, b, tol float32) bool { return float32(math.Abs(float64(a-b))) < tol }
func hypot(a, b float32) float32  { return float32(math.Hypot(float64(a), float64(b))) }

func TestPlaneCornersMapToProjectedCorners(t *testing.T) {
	q := RotatedQuadCornersPx(1920, 1080, presetLeft(), [3]float32{})
	pts := [4][2]float32{{0, 0}, {1, 0}, {1, 1}, {0, 1}}
	for i, p := range pts {
		x, y := q.PointPx(p[0], p[1])
		if !near(x, q.Corners[i][0], 1e-3) || !near(y, q.Corners[i][1], 1e-3) {
			t.Errorf("corner %d: (%v,%v) != %v", i, x, y, q.Corners[i])
		}
	}
}

func TestPlaneCentreMapsToCentroid(t *testing.T) {
	q := RotatedQuadCornersPx(1920, 1080, presetLeft(), [3]float32{})
	x, y := q.PointPx(0.5, 0.5)
	var cx, cy float32
	for _, c := range q.Corners {
		cx += c[0] / 4
		cy += c[1] / 4
	}
	if !near(x, cx, 1e-3) || !near(y, cy, 1e-3) {
		t.Errorf("centre (%v,%v) != centroid (%v,%v)", x, y, cx, cy)
	}
}

func TestTiltedPlaneMovesCursorOffUprightRect(t *testing.T) {
	const w, h float32 = 1920, 1080
	q := RotatedQuadCornersPx(w, h, Rotation3DFor(strPtr("left")), [3]float32{})
	var worst float32
	for _, p := range [][2]float32{{0, 0}, {1, 0}, {0, 1}, {1, 1}, {0.5, 0}} {
		x, y := q.PointPx(p[0], p[1])
		ux, uy := (p[0]-0.5)*w, (p[1]-0.5)*h
		worst = max32(worst, hypot(x-ux, y-uy))
	}
	if worst <= 20 {
		t.Errorf("max deviation from upright rect too small: %v px", worst)
	}
}

func TestEveryPresetStaysInsideOriginalRect(t *testing.T) {
	for name, rot := range map[string][3]float32{"left": presetLeft(), "right": presetRight()} {
		for _, wh := range [][2]float32{{1920, 1080}, {1080, 1920}, {800, 800}} {
			w, h := wh[0], wh[1]
			corners := RotatedQuadCornersPx(w, h, rot, [3]float32{}).Corners
			maxX, maxY := projectedExtents(corners)
			if !(maxX <= w*0.5+0.5 && maxY <= h*0.5+0.5) {
				t.Errorf("%s %vx%v: extents (%v,%v) exceed box", name, w, h, maxX, maxY)
			}
		}
	}
}

func TestIsoReadsAsLeftAndRightMirrorsIt(t *testing.T) {
	left := presetLeft()
	if left != ([3]float32{-12, -18, -2}) {
		t.Errorf("left = %v", left)
	}
	if Rotation3DFor(strPtr("iso")) != left {
		t.Error("iso must read as left")
	}
	if presetRight() != ([3]float32{-12, 18, 2}) {
		t.Errorf("right = %v", presetRight())
	}
}

func TestNoPresetHasAxisAlignedEdge(t *testing.T) {
	angleH := func(p, q [2]float32) float32 {
		return deg32(atan2(q[1]-p[1], q[0]-p[0]))
	}
	angleV := func(p, q [2]float32) float32 {
		return deg32(atan2(q[0]-p[0], q[1]-p[1]))
	}
	for name, rot := range map[string][3]float32{"left": presetLeft(), "right": presetRight()} {
		c := RotatedQuadCornersPx(1920, 1080, rot, [3]float32{}).Corners
		angles := map[string]float32{
			"top":    angleH(c[0], c[1]),
			"bottom": angleH(c[3], c[2]),
			"left":   angleV(c[0], c[3]),
			"right":  angleV(c[1], c[2]),
		}
		for edge, angle := range angles {
			if abs32(angle) < 2 {
				t.Errorf("%s edge %s at %.2f deg from its axis", name, edge, angle)
			}
		}
	}
}

func depthAt(mb [4]float32, s, tt float32) float32 {
	return (s-0.5)*mb[0] + (tt-0.5)*mb[1]
}

func TestClosedFormDepthMatchesRotation(t *testing.T) {
	for _, rot := range [][3]float32{presetLeft(), presetRight()} {
		for _, wh := range [][2]float32{{1920, 1080}, {1080, 1920}, {800, 800}} {
			w, h := wh[0], wh[1]
			q := RotatedQuadCornersPx(w, h, rot, [3]float32{})
			mb := q.DepthMb([2]float32{w, h}, [2]float32{0.5, 0.5}, false)
			perspective := min32(w, h) * PerspectiveFactor
			pts := [4][2]float32{{0, 0}, {1, 0}, {1, 1}, {0, 1}}
			for i, p := range pts {
				x0 := (p[0] - 0.5) * w * q.Scale
				y0 := (p[1] - 0.5) * h * q.Scale
				px, py, ok := projectCorner(x0, y0, rot, perspective)
				if !ok {
					t.Fatalf("projectCorner failed")
				}
				if !near(px, q.Corners[i][0], 1e-2) || !near(py, q.Corners[i][1], 1e-2) {
					t.Errorf("corner %d mismatch", i)
				}
			}
			for i := 0; i <= 8; i++ {
				for j := 0; j <= 8; j++ {
					s, tt := float32(i)/8, float32(j)/8
					x0 := (s - 0.5) * w * q.Scale
					y0 := (tt - 0.5) * h * q.Scale
					pz := rotateCorner(x0, y0, rot)[2]
					z := depthAt(mb, s, tt)
					if float32(math.Abs(float64(z-pz))) > 1e-3*max32(w, h) {
						t.Errorf("%vx%v (%v,%v): closed form %v != pz %v", w, h, s, tt, z, pz)
					}
				}
			}
		}
	}
}

func TestIsoDepthRisesTowardsCornerDrawnLarger(t *testing.T) {
	const w, h float32 = 1920, 1080
	rot := presetLeft()
	q := RotatedQuadCornersPx(w, h, rot, [3]float32{})
	mb := q.DepthMb([2]float32{w, h}, [2]float32{0.5, 0.5}, false)
	zTR, zBL := depthAt(mb, 1, 0), depthAt(mb, 0, 1)
	if !(zBL < zTR) {
		t.Errorf("z(BL)=%v must be < z(TR)=%v", zBL, zTR)
	}
	mag := func(i int, s, tt float32) float32 {
		x0 := (s - 0.5) * w * q.Scale
		y0 := (tt - 0.5) * h * q.Scale
		r := rotateCorner(x0, y0, rot)
		return hypot(q.Corners[i][0], q.Corners[i][1]) / hypot(r[0], r[1])
	}
	if !(mag(1, 1, 0) > mag(3, 0, 1)*1.2) {
		t.Errorf("TR magnification not clearly larger than BL")
	}
}

func TestDepthSlotIsInertWhenOffAndCentred(t *testing.T) {
	for _, rot := range [][3]float32{presetLeft(), presetRight()} {
		q := RotatedQuadCornersPx(1920, 1080, rot, [3]float32{})
		mb := q.DepthMb([2]float32{1920, 1080}, [2]float32{0.5, 0.5}, false)
		if mb[2] != 0 || mb[3] != 0 {
			t.Errorf("centre depth/k not zero: %v", mb)
		}
		off := q.DepthMb([2]float32{1920, 1080}, [2]float32{0.9, 0.2}, false)
		if !near(off[2], depthAt(off, 0.9, 0.2), 1e-4) {
			t.Errorf("off-focus depth mismatch")
		}
	}
	flat := RotatedQuadCornersPx(1920, 1080, [3]float32{}, [3]float32{})
	if flat.DepthMb([2]float32{1920, 1080}, [2]float32{0.1, 0.9}, false) != ([4]float32{}) {
		t.Error("flat depth_mb must be all zeros")
	}
	lit := flat.DepthMb([2]float32{1920, 1080}, [2]float32{0.1, 0.9}, true)
	if lit[0] != 0 || lit[1] != 0 || lit[2] != 0 {
		t.Error("flat lit depth must keep gx, gy, z_focus zero")
	}
}

func TestCircleOfConfusionGrowsAwayFromFocusAndIgnoresResolution(t *testing.T) {
	rot := presetLeft()
	coc := func(w, h float32, focus [2]float32, s, tt float32) float32 {
		q := RotatedQuadCornersPx(w, h, rot, [3]float32{})
		mb := q.DepthMb([2]float32{w, h}, focus, true)
		return mb[3] * abs32(depthAt(mb, s, tt)-mb[2])
	}
	centre := [2]float32{0.5, 0.5}
	if coc(1920, 1080, centre, 0.5, 0.5) >= 1e-4 {
		t.Error("CoC at focus must be zero")
	}
	far := coc(1920, 1080, centre, 0, 1)
	if !(far >= 3.5 && far <= 6.0) {
		t.Errorf("far corner CoC = %v, want 3.5..6.0", far)
	}
	if !(coc(1920, 1080, [2]float32{1, 0}, 0, 1) > far*1.8) {
		t.Error("near-corner focus must increase far CoC by >1.8x")
	}
	far4k := coc(3840, 2160, centre, 0, 1)
	if float32(math.Abs(float64(far4k-far))) >= 1e-3*far {
		t.Errorf("4K CoC %v != 1080p %v", far4k, far)
	}
}

func TestFlatQuadIsLeftAlone(t *testing.T) {
	corners := RotatedQuadCornersPx(1000, 600, [3]float32{}, [3]float32{}).Corners
	maxX, maxY := projectedExtents(corners)
	if !near(maxX, 500, 0.5) || !near(maxY, 300, 0.5) {
		t.Errorf("flat extents = (%v,%v), want (500,300)", maxX, maxY)
	}
}

func TestInverseRotationRoundTrips(t *testing.T) {
	rot := presetLeft()
	p := [3]float32{0.3, -0.7, 0.11}
	back := RotatePointInv(RotatePoint(p, rot), rot)
	for i := 0; i < 3; i++ {
		if !near(back[i], p[i], 1e-5) {
			t.Errorf("axis %d roundtrip %v != %v", i, back[i], p[i])
		}
	}
}

func TestTapEnvelopeAndTiltHelpers(t *testing.T) {
	if Tap(-0.1) != 0 || Tap(1) != 0 || Tap(2) != 0 {
		t.Error("Tap must be zero outside [0,1)")
	}
	if !near(Tap(0.1904), -1, 0.02) {
		t.Errorf("Tap trough = %v, want about -1", Tap(0.1904))
	}
	got := ClampDynamicTilt([3]float32{10, -10, 10})
	if got != ([3]float32{1.9, -3.0, 0.0}) {
		t.Errorf("ClampDynamicTilt = %v", got)
	}
	if TiltGate(0.5) != 0 || !near(TiltGate(1), 1, 1e-6) {
		t.Error("TiltGate wrong at edges")
	}
	if !IsIdentityRotation([3]float32{0.005, -0.005, 0}) || IsIdentityRotation([3]float32{0.02, 0, 0}) {
		t.Error("IsIdentityRotation thresholds wrong")
	}
}

func atan2(y, x float32) float32 { return float32(math.Atan2(float64(y), float64(x))) }
