package framegeometry

import (
	"math"
	"testing"

	"windowrec.local/compositor/scene"
)

func TestDeviceViewFlatBodyAndProjection(t *testing.T) {
	g := &FrameGeometry{
		SDst:        [4]float32{0.1, 0.1, 0.8, 0.8},
		WindowFrame: &WindowFrame{Kind: scene.FrameLaptop, Margins: DeviceBodyMargins(scene.FrameLaptop)},
	}
	render := [2]float32{1000, 1000}
	v, ok := g.DeviceViewFor(render)
	if !ok {
		t.Fatal("flat device view should build")
	}
	// Screen 800px; frame unit 800px (frame box 0.8*1000). Perspective = min(800,800)*1.6 = 1280.
	if math.Abs(float64(v.Unit-800)) > 1e-3 || math.Abs(float64(v.Perspective-1280)) > 1e-3 {
		t.Errorf("unit/persp = %v / %v", v.Unit, v.Perspective)
	}
	if v.Half != ([2]float32{0.5, 0.5}) || v.Center != ([2]float32{500, 500}) {
		t.Errorf("half/center = %v / %v", v.Half, v.Center)
	}
	m := DeviceBodyMargins(scene.FrameLaptop)
	bm := v.BodyMargins(m)
	wantW := m[0] * 1.0 // 2*half.y=1
	wantH := m[3] * 1.0
	if math.Abs(float64(bm[0]-wantW)) > 1e-4 || math.Abs(float64(bm[3]-wantH)) > 1e-4 {
		t.Errorf("body margins = %v want l %v b %v", bm, wantW, wantH)
	}
	bc, bh := v.BodyRect(m)
	if math.Abs(float64(bc[0])) > 1e-4 || math.Abs(float64(bc[1]-(bm[3]-bm[1])*0.5)) > 1e-4 {
		t.Errorf("body centre = %v", bc)
	}
	if math.Abs(float64(bh[0]-(0.5+(bm[0]+bm[2])*0.5))) > 1e-4 {
		t.Errorf("body half = %v", bh)
	}
	// Plane point at the centre (z=0) projects exactly to the screen centre.
	if p, ok := v.Project([3]float32{0, 0, 0}); !ok || math.Abs(float64(p[0]-500)) > 1e-3 || math.Abs(float64(p[1]-500)) > 1e-3 {
		t.Errorf("centre projection = %v ok=%v", p, ok)
	}
	// Model eye is pushed to DEV_EYE_MIN along +z (flat plane eye = [0,0,1.6]).
	eye := v.ModelEye()
	if math.Abs(float64(eye[2]-DevEyeMin)) > 1e-3 || eye[1] > 0 {
		t.Errorf("model eye = %v", eye)
	}
	// Near plane: camera dist = plane eye z/axis = 1.6; rest = 1.6*2*0.5 = 1.6 => 0.16*9.6 = 1.536.
	if np := v.NearPlane(); math.Abs(float64(np-0.16*9.6)) > 1e-3 {
		t.Errorf("near plane = %v want %v", np, 0.16*9.6)
	}
	// Model points: laptop has body+deck (16), monitor body+neck+foot (24), phone body only (8).
	if n := len(v.ModelPoints(scene.FrameLaptop, bc, bh, 0.0284, 1.0)); n != 16 {
		t.Errorf("laptop points = %d want 16", n)
	}
	if n := len(v.ModelPoints(scene.FrameMonitor, bc, bh, 0.0284, 1.0)); n != 24 {
		t.Errorf("monitor points = %d want 24", n)
	}
	if n := len(v.ModelPoints(scene.FramePhone, bc, bh, 0.05, 1.0)); n != 8 {
		t.Errorf("phone points = %d want 8", n)
	}
	fp, ok := v.Footprint(scene.FrameLaptop, bc, bh, 0.0284, 1.0)
	if !ok || !(fp[0] < fp[2] && fp[1] < fp[3]) {
		t.Errorf("footprint = %v ok=%v", fp, ok)
	}
	// Every projected model point lies inside the padded footprint.
	for _, p := range v.ModelPoints(scene.FrameLaptop, bc, bh, 0.0284, 1.0) {
		q, ok := v.Project(p)
		if !ok {
			t.Fatal("project failed")
		}
		if q[0] < fp[0]-2.001 || q[0] > fp[2]+2.001 || q[1] < fp[1]-2.001 || q[1] > fp[3]+2.001 {
			t.Errorf("point %v outside footprint %v", q, fp)
		}
	}
}

func TestDeviceDeckAngleAndDegenerateView(t *testing.T) {
	// Flat screen deck angle: opening in [60°,135°], result in [π-2.356, π-1.047].
	a := DeviceDeckAngle([2]float32{0.5, 0.5}, 0.0462, 0.0284)
	if a < math.Pi-DevHingeMaxRad-1e-5 || a > math.Pi-DevHingeMinRad+1e-5 {
		t.Errorf("deck angle = %v out of hinge range", a)
	}
	// Zero-size screen cannot build a view.
	g := &FrameGeometry{SDst: [4]float32{0, 0, 0, 0}}
	if _, ok := g.DeviceViewFor([2]float32{1000, 1000}); ok {
		t.Error("zero screen must not build a device view")
	}
	// Phone thickness thicker than laptop/monitor.
	if DeviceThickness(scene.FramePhone) <= DeviceThickness(scene.FrameLaptop) {
		t.Error("phone should be thickest")
	}
	if DeviceKindID(scene.FrameLaptop) != 1 || DeviceKindID(scene.FramePhone) != 2 || DeviceKindID(scene.FrameMonitor) != 3 || DeviceKindID(scene.FrameNone) != 0 {
		t.Error("device kind ids wrong")
	}
}

func TestDeviceFrameCBAndShadow(t *testing.T) {
	frame := &WindowFrame{
		Kind:    scene.FrameLaptop,
		Dark:    true,
		Margins: DeviceBodyMargins(scene.FrameLaptop),
	}
	g := &FrameGeometry{
		SDst:        [4]float32{0.1, 0.1, 0.8, 0.8},
		SRadius:     20,
		WindowFrame: frame,
	}
	render := [2]float32{1000, 1000}
	cb, ok := g.DeviceFrameCB(render)
	if !ok {
		t.Fatal("device frame cb missing")
	}
	if cb.Mode != 17 || !cb.NeedsModels() || !cb.HasModelsMode() {
		t.Errorf("mode = %v needs=%v", cb.Mode, cb.NeedsModels())
	}
	if cb.Color[0] != 1 || cb.Color[1] != 1 || cb.Color[3] != 1 {
		t.Errorf("device color = %v (kind 1, dark 1, opacity 1)", cb.Color)
	}
	// Shell radii: laptop top 0.046, bottom 0.0074 units.
	if cb.RadiusPx != 0.046 || cb.Color[2] != 0.0074 {
		t.Errorf("shell radii = %v / %v", cb.RadiusPx, cb.Color[2])
	}
	if cb.Fx[3] != 0.0284 {
		t.Errorf("thickness = %v want 0.0284", cb.Fx[3])
	}
	if cb.Src[3] != 800 || cb.Src[2] != 1280 {
		t.Errorf("src perspective/unit = %v / %v", cb.Src[2], cb.Src[3])
	}
	if cb.Mb[0] != 0.5 || cb.Mb[1] != 0.5 {
		t.Errorf("model half = %v", cb.Mb[:2])
	}
	// dst_prev: deck angle, aperture radius (s_radius/u = 20/800=.025), overlap px/unit=1.25/800.
	if math.Abs(float64(cb.DstPrev[0]-DeviceDeckAngle([2]float32{0.5, 0.5}, cb.SrcPrev[3], 0.0284))) > 1e-4 {
		t.Errorf("deck angle slot = %v", cb.DstPrev[0])
	}
	if math.Abs(float64(cb.DstPrev[1]-20.0/800)) > 1e-5 || math.Abs(float64(cb.DstPrev[2]-1.25/800)) > 1e-5 {
		t.Errorf("aperture/overlap = %v / %v", cb.DstPrev[1], cb.DstPrev[2])
	}
	// Whole-pixel draw box in dst; quad_px matches.
	px0 := float64(cb.Dst[0] * 1000)
	if math.Abs(px0-math.Floor(px0)) > 1e-3 {
		t.Errorf("dst not whole px: %v", px0)
	}
	if math.Abs(float64(cb.Dst[2]*1000-cb.QuadPx[0])) > 1e-3 {
		t.Errorf("dst/quad mismatch: %v %v", cb.Dst, cb.QuadPx)
	}

	// Shadow expands the box by spread, applies offset, sets opacity and dst_prev.w=spread.
	shadow, ok := g.DeviceShadowCB(render, 4, [2]float32{2, 3}, 0.35)
	if !ok {
		t.Fatal("device shadow missing")
	}
	if shadow.Color[3] != 0.35 || shadow.DstPrev[3] != 4 {
		t.Errorf("shadow opacity/spread = %v / %v", shadow.Color[3], shadow.DstPrev[3])
	}
	if shadow.Mode != 17 || shadow.Dst[2] <= cb.Dst[2] || shadow.Dst[3] <= cb.Dst[3] {
		t.Errorf("shadow must grow: shadow dst %v vs %v", shadow.Dst, cb.Dst)
	}
	wantX0 := math.Floor(float64(cb.Dst[0]*1000 - 4 + 2))
	if math.Abs(float64(shadow.Dst[0]*1000)-wantX0) > 1e-3 {
		t.Errorf("shadow x0 = %v want %v", shadow.Dst[0]*1000, wantX0)
	}
	// Spread clamped to at least 0.5.
	shadow2, _ := g.DeviceShadowCB(render, 0, [2]float32{}, 1)
	if shadow2.DstPrev[3] != 0.5 {
		t.Errorf("clamped spread = %v want 0.5", shadow2.DstPrev[3])
	}
	// Non-device frame has no device layer.
	g.WindowFrame.Kind = scene.FrameWindow
	if _, ok := g.DeviceFrameCB(render); ok {
		t.Error("window frame must not build device cb")
	}
}

func (cb LayerCB) HasModelsMode() bool { return cb.Mode >= 16.5 && cb.Mode <= 17.5 }

func TestShadowCasterChoices(t *testing.T) {
	// Window frame flat: frame box expanded by margins.
	g := &FrameGeometry{
		SDst:        [4]float32{0.1, 0.1, 0.8, 0.8},
		WindowFrame: &WindowFrame{Kind: scene.FrameWindow, Margins: [4]float32{0.02, 0.04, 0.02, 0.02}, Radius: [2]float32{12, 12}},
	}
	c := g.ShadowCasterFor([2]float32{1000, 1000})
	if c.IsTilted {
		t.Error("flat window shadow should be upright")
	}
	wantDst := [4]float32{0.1 - 0.02*0.8, 0.1 - 0.04*0.8, 0.8 * 1.04, 0.8 * 1.06}
	if !close4(c.Dst, wantDst) || c.Radius != 12 {
		t.Errorf("window shadow caster = %+v want dst %v", c, wantDst)
	}
	// Tilted window frame uses corners + center + scaled radius.
	g.ZoomRotation = [3]float32{0, 10, 0}
	c2 := g.ShadowCasterFor([2]float32{1000, 1000})
	if !c2.IsTilted || c2.CenterPx != ([2]float32{500, 500}) || c2.Mask != nil {
		t.Errorf("tilted window shadow caster = %+v", c2)
	}
	// No frame, no mask, tilted -> tilted screen shadow with screen radius*scale.
	g2 := &FrameGeometry{SDst: [4]float32{0.1, 0.1, 0.8, 0.8}, SRadius: 20, ZoomRotation: [3]float32{0, 10, 0}}
	c3 := g2.ShadowCasterFor([2]float32{1000, 1000})
	quad := g2.ScreenTiltIn([2]float32{1000, 1000})
	if !c3.IsTilted || quad == nil || c3.Radius != 20*quad.Scale || c3.Mask != nil {
		t.Errorf("tilted screen shadow caster = %+v", c3)
	}
	// Masked flat layout: slot carries the shadow.
	g3 := &FrameGeometry{SDst: [4]float32{0.1, 0.1, 0.8, 0.8}, ScreenMask: &ScreenMask{Rect: [4]float32{0.2, 0.3, 0.4, 0.5}, RadiusPx: 9}}
	c4 := g3.ShadowCasterFor([2]float32{1000, 1000})
	if c4.IsTilted || c4.Dst != g3.ScreenMask.Rect || c4.SizePx != ([2]float32{400, 500}) || c4.Radius != 9 {
		t.Errorf("masked shadow caster = %+v", c4)
	}
	// Unmasked flat: SDst carries the shadow.
	g4 := &FrameGeometry{SDst: [4]float32{0.1, 0.1, 0.8, 0.8}, SRadius: 15}
	c5 := g4.ShadowCasterFor([2]float32{1000, 1000})
	if c5.IsTilted || c5.Dst != g4.SDst || c5.SizePx != ([2]float32{800, 800}) || c5.Radius != 15 {
		t.Errorf("flat shadow caster = %+v", c5)
	}
}
