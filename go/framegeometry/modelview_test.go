package framegeometry

import (
	"math"
	"testing"

	"windowrec.local/compositor/regions"
)

func flatTiltedPlacement() CursorPlacement {
	return CursorPlacement{
		Tilted:  true,
		PlanePt: [2]float32{0.5, 0.5},
		Quad: regions.TiltedQuad{
			Scale:       1,
			Perspective: 1000,
			Offset:      [2]float32{0, 0},
		},
		CenterPx: [2]float32{500, 300},
		ScreenPx: [2]float32{400, 300},
		RenderPx: [2]float32{1000, 1000},
	}
}

func testShape() SpriteShape {
	return SpriteShape{Size: [2]float32{0.6, 1}, Hotspot: [2]float32{0.2, 0.9}, Top: 0.1, Thick: 0.19, MaxHeight: 0, Sculpt: 3}
}

func TestModelViewFlatProjectionAndPose(t *testing.T) {
	pl := flatTiltedPlacement()
	shape := testShape()
	pose := CursorPose{}
	view, ok := NewModelView(pl, 50, pose, shape)
	if !ok {
		t.Fatal("flat tilted view must build")
	}
	if view.Unit != 50 || view.Perspective != 1000 {
		t.Errorf("unit/perspective = %v %v", view.Unit, view.Perspective)
	}
	// At rest with contact lift, the ground point projects to the quad point and anchor cancels error.
	got, ok := view.Project([3]float32{0, 0, 0})
	if !ok || math.Abs(float64(got[0]-500)) > 1e-4 || math.Abs(float64(got[1]-300)) > 1e-4 {
		t.Errorf("ground projection = %v ok=%v, want centre", got, ok)
	}
	// Model point at origin maps to tip + rotated offset.
	p := view.ModelToPlane([3]float32{1, 0, 0})
	if math.Abs(float64(p[0]-view.Tip[0]-50)) > 1e-4 || math.Abs(float64(p[1]-view.Tip[1])) > 1e-4 {
		t.Errorf("model_to_plane = %v tip=%v", p, view.Tip)
	}
	// Pitch rotates y/z around x: y=-1, z=0 -> y=-cos, z=-sin.
	view.Pose.Pitch = float32(math.Pi / 2)
	q := view.ModelToPlane([3]float32{0, -1, 0})
	if math.Abs(float64(q[1]-(view.Tip[1]))) > 1e-3 || math.Abs(float64(q[2]-(view.Tip[2]-50))) > 1e-3 {
		t.Errorf("pitched point = %v tip=%v", q, view.Tip)
	}
	// Yaw rotates x/y.
	view.Pose.Pitch = 0
	view.Pose.Yaw = float32(math.Pi / 2)
	r := view.ModelToPlane([3]float32{1, 0, 0})
	if math.Abs(float64(r[0]-view.Tip[0])) > 1e-3 || math.Abs(float64(r[1]-(view.Tip[1]+50))) > 1e-3 {
		t.Errorf("yawed point = %v tip=%v", r, view.Tip)
	}
	// Identity rotation light is the model light.
	light := view.Light()
	if light != ModelLight {
		t.Errorf("flat light = %v want %v", light, ModelLight)
	}
}

func TestModelViewDegenerateAndUpright(t *testing.T) {
	if _, ok := NewModelView(UprightPlacement([2]float32{0.5, 0.5}), 50, CursorPose{}, testShape()); ok {
		t.Error("upright placement must not build a model view")
	}
	pl := flatTiltedPlacement()
	pl.Quad.Perspective = 0
	if _, ok := NewModelView(pl, 50, CursorPose{}, testShape()); ok {
		t.Error("degenerate camera must fail")
	}
	if _, ok := NewModelView(flatTiltedPlacement(), 0, CursorPose{}, testShape()); ok {
		t.Error("zero size must fail")
	}
	// Point behind the camera fails projection.
	pl = flatTiltedPlacement()
	v, _ := NewModelView(pl, 50, CursorPose{}, testShape())
	if _, ok := v.Project([3]float32{0, 0, 1000}); ok {
		t.Error("point at the camera plane must fail")
	}
}

func TestModelViewFootprintContainsProjectedBoxAndShadow(t *testing.T) {
	pl := flatTiltedPlacement()
	shape := testShape()
	view, ok := NewModelView(pl, 50, CursorPose{Clearance: 0.35}, shape)
	if !ok {
		t.Fatal("view")
	}
	fp, ok := view.Footprint()
	if !ok {
		t.Fatal("footprint")
	}
	if !(fp[0] < fp[2] && fp[1] < fp[3]) {
		t.Errorf("footprint invalid: %v", fp)
	}
	// Every projected model corner lies inside the footprint.
	lo, hi := shape.ModelBox()
	for i := 0; i < 8; i++ {
		x := lo[0]
		if i&1 != 0 {
			x = hi[0]
		}
		y := lo[1]
		if i&2 != 0 {
			y = hi[1]
		}
		z := lo[2]
		if i&4 != 0 {
			z = hi[2]
		}
		p, ok := view.Project(view.ModelToPlane([3]float32{x, y, z}))
		if !ok {
			t.Fatalf("corner %d failed projection", i)
		}
		if p[0] < fp[0] || p[0] > fp[2] || p[1] < fp[1] || p[1] > fp[3] {
			t.Errorf("corner %d %v outside footprint %v", i, p, fp)
		}
	}
	// Raised cursor casts a shadow: footprint extends below the unraised model's.
	view0, _ := NewModelView(pl, 50, CursorPose{}, shape)
	fp0, _ := view0.Footprint()
	if !(fp[3] > fp0[3] || fp[1] < fp0[1] || fp[2] > fp0[2] || fp[0] < fp0[0]) {
		t.Errorf("raised cursor footprint should cover shadow: raised=%v rest=%v", fp, fp0)
	}
	// Light direction changes with plane rotation.
	rotPl := pl
	rotPl.Quad.Rot = [3]float32{20, 0, 0}
	rv, _ := NewModelView(rotPl, 50, CursorPose{}, shape)
	if rv.Light() == ModelLight {
		t.Error("rotated plane must rotate the light")
	}
}

func TestCursorModelCBFields(t *testing.T) {
	pl := flatTiltedPlacement()
	shape := testShape()
	pose := CursorPose{Pitch: 0.2, Yaw: -0.1, Clearance: 0.35}
	clip := [4]float32{0, 0, 1, 1}
	if _, ok := CursorModelCB(UprightPlacement([2]float32{0.5, 0.5}), 50, pose, shape, 1, clip); ok {
		t.Error("upright placement cannot produce mode 15")
	}
	cb, ok := CursorModelCB(pl, 50, pose, shape, 0.8, clip)
	if !ok {
		t.Fatal("tilted model cb failed")
	}
	if cb.Mode != 15 || !cb.NeedsModels() || cb.DstPrev != clip || cb.Color[3] != 0.8 {
		t.Errorf("model cb header = %+v", cb)
	}
	if cb.Color[0] != shape.Origin()[0] || cb.Color[1] != shape.Origin()[1] || cb.Color[2] != 1 {
		t.Errorf("color origin = %v want %v", cb.Color, shape.Origin())
	}
	if cb.Fx[0] != 0 || cb.Fx[1] != 0 || cb.Fx[2] != 0 || cb.Fx[3] != pose.Pitch {
		t.Errorf("fx rotation/pitch = %v", cb.Fx)
	}
	if cb.SrcPrev[3] != pose.Yaw || cb.SrcPrev[0] != 0 || cb.SrcPrev[1] != 0 {
		t.Errorf("src_prev tip/yaw = %v", cb.SrcPrev)
	}
	if cb.RadiusPx != shape.Size[0]/shape.Size[1] || cb.TrailA != ([4]float32{3, 0.19, 0, 0}) {
		t.Errorf("radius/trail = %v / %v", cb.RadiusPx, cb.TrailA)
	}
	// dst is whole pixels normalized; quad_px matches the dst size in pixels.
	if math.Abs(float64(cb.Dst[2]*pl.RenderPx[0]-cb.QuadPx[0])) > 1e-3 || math.Abs(float64(cb.Dst[3]*pl.RenderPx[1]-cb.QuadPx[1])) > 1e-3 {
		t.Errorf("dst/quad mismatch: %v %v", cb.Dst, cb.QuadPx)
	}
	px := cb.Dst[0] * pl.RenderPx[0]
	if float64(px) != math.Floor(float64(px)) {
		t.Errorf("dst x not whole px: %v", px)
	}
}
