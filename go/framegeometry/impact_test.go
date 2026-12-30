package framegeometry

import (
	"math"
	"testing"

	"windowrec.local/compositor/regions"
)

func TestCursorImpactCBUprightTiltedAndFields(t *testing.T) {
	if _, ok := CursorImpactCB(UprightPlacement([2]float32{0.5, 0.5}), 5, Impact{}, 1); ok {
		t.Error("upright placement must not produce a mode-16 impact")
	}
	pl := CursorPlacement{
		Tilted:   true,
		PlanePt:  [2]float32{0.5, 0.5},
		Quad:     regions.TiltedQuad{Corners: [4][2]float32{{-50, -50}, {50, -50}, {50, 50}, {-50, 50}}, Scale: 1, Projective: true},
		CenterPx: [2]float32{500, 500},
		ScreenPx: [2]float32{100, 100},
		RenderPx: [2]float32{1000, 1000},
	}
	impact := Impact{RingR: 0.5, RingW: 0.03, RingA: 0.7, HaloA: 0.2, SpotR: 0.3, SpotA: 0.4}
	cb, ok := CursorImpactCB(pl, 5, impact, 0.9)
	if !ok {
		t.Fatal("tilted impact cb failed")
	}
	if cb.Mode != 16 || !cb.NeedsModels() || cb.Color != ([4]float32{1, 1, 1, 0.9}) {
		t.Errorf("impact cb header = %+v", cb)
	}
	if cb.Src != ([4]float32{0.5, 0.03, 0.7, 0.2}) {
		t.Errorf("ring params = %v", cb.Src)
	}
	if cb.Fx != ([4]float32{0, 0, 10, 0}) || cb.SrcPrev != ([4]float32{10, 10, 0, 10}) {
		t.Errorf("corners = %v / %v", cb.Fx, cb.SrcPrev)
	}
	if cb.DstPrev != ([4]float32{0.45, 0.45, 0.1, 0.1}) {
		t.Errorf("plane square = %v", cb.DstPrev)
	}
	if cb.Mb != ([4]float32{1, 0.3, 0.4, 0}) {
		t.Errorf("mb = %v, want [warp, spot_r, spot_a, 0]", cb.Mb)
	}
	if math.Abs(float64(cb.Dst[0]-0.495)) > 1e-5 || math.Abs(float64(cb.Dst[1]-0.495)) > 1e-5 ||
		math.Abs(float64(cb.Dst[2]-0.01)) > 1e-5 || math.Abs(float64(cb.Dst[3]-0.01)) > 1e-5 {
		t.Errorf("dst = %v", cb.Dst)
	}
	if cb.QuadPx != ([2]float32{10, 10}) || math.Abs(float64(cb.RadiusPx-0.2)) > 1e-5 {
		t.Errorf("quad/radius = %v / %v", cb.QuadPx, cb.RadiusPx)
	}
	// Very flat projected square clamps bbox to at least 1 px on both axes.
	flat := pl
	flat.Quad.Corners = [4][2]float32{{-50, 0}, {50, 0}, {50, 0.2}, {-50, 0.2}}
	cb2, ok := CursorImpactCB(flat, 5, impact, 1)
	if !ok || cb2.QuadPx[1] < 1 {
		t.Errorf("flat impact bbox must floor at 1px: %v ok=%v", cb2.QuadPx, ok)
	}
}
