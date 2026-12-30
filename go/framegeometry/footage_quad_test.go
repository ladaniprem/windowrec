package framegeometry

import (
	"math"
	"testing"
)

func TestFootageQuadFlatAndTilted(t *testing.T) {
	flat := &FrameGeometry{SDst: [4]float32{0.1, 0.2, 0.5, 0.4}, ContentCut: [4]float32{0, 0, 1, 1}, Cut: [4]float32{0, 0, 1, 1}}
	fq := flat.FootageQuadAt([2]float32{1000, 1000})
	if fq.Projective || fq.Corners != ([4][2]float32{{0.1, 0.2}, {0.6, 0.2}, {0.6, 0.6}, {0.1, 0.6}}) {
		t.Errorf("flat footage quad = %+v", fq)
	}
	if a := flat.FootageAspect([2]float32{1000, 1000}); math.Abs(float64(a-1.25)) > 1e-5 {
		t.Errorf("flat footage aspect = %v want 1.25", a)
	}

	// Fill tilt: cut is a sub-window of content; content maps over the whole plane and content scale > 1.
	g := &FrameGeometry{
		SDst:            [4]float32{0.1, 0.1, 0.8, 0.8},
		ContentCut:      [4]float32{0, 0, 1, 1},
		Cut:             [4]float32{0.25, 0.25, 0.75, 0.75},
		FillTilt:        true,
		ZoomRotation:    [3]float32{0, 15, 0},
		ZoomRotationDyn: [3]float32{},
	}
	scale := g.ContentScale()
	if math.Abs(float64(scale[0]-2)) > 1e-5 || math.Abs(float64(scale[1]-2)) > 1e-5 {
		t.Errorf("content scale = %v want [2 2]", scale)
	}
	ep := g.ContentToPlane([2]float32{0, 0})
	ep2 := g.ContentToPlane([2]float32{1, 1})
	if math.Abs(float64(ep[0]+0.5)) > 1e-5 || math.Abs(float64(ep2[0]-1.5)) > 1e-5 {
		t.Errorf("content to plane = %v..%v", ep, ep2)
	}
	if a := g.FootageAspect([2]float32{1000, 1000}); math.Abs(float64(a-1)) > 1e-5 {
		t.Errorf("tilted square footage aspect = %v want 1", a)
	}
	g.SDst[3] = 0.4
	if a := g.FootageAspect([2]float32{1000, 1000}); math.Abs(float64(a-2)) > 1e-5 {
		t.Errorf("tilted footage aspect = %v want 2", a)
	}
	g.SDst[3] = 0.8
	tilted := g.FootageQuadAt([2]float32{1000, 1000})
	if tilted.Projective {
		t.Error("rotation-only tilt is bilinear")
	}
	// Corners are finite and around the tilted screen, not the raw box.
	for _, c := range tilted.Corners {
		if math.IsNaN(float64(c[0])) || math.IsNaN(float64(c[1])) {
			t.Fatalf("non-finite corner %v", c)
		}
	}
}

func TestGrowQuadExpandsByD(t *testing.T) {
	pts := [4][2]float32{{0, 0}, {100, 0}, {100, 100}, {0, 100}}
	grown := GrowQuad(pts, 10)
	// Each corner moves out to (-10,-10), (110,-10), (110,110), (-10,110).
	want := [4][2]float32{{-10, -10}, {110, -10}, {110, 110}, {-10, 110}}
	for i := range want {
		if math.Abs(float64(grown[i][0]-want[i][0])) > 1e-4 || math.Abs(float64(grown[i][1]-want[i][1])) > 1e-4 {
			t.Errorf("grown[%d] = %v want %v", i, grown[i], want[i])
		}
	}
	// Degenerate edge still computes (length clamped).
	deg := GrowQuad([4][2]float32{{0, 0}, {0, 0}, {0, 0}, {0, 0}}, 5)
	for _, c := range deg {
		if math.IsInf(float64(c[0]), 0) || math.IsNaN(float64(c[0])) {
			t.Errorf("degenerate grow = %v", deg)
		}
	}
}
