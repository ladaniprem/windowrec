package framegeometry

import (
	"math"
	"testing"

	"windowrec.local/compositor/camera"
	"windowrec.local/compositor/config"
	"windowrec.local/compositor/cursor"
	"windowrec.local/compositor/regions"
	"windowrec.local/compositor/scene"
)

func TestScreenMaskClipAndMaskFlatScreen(t *testing.T) {
	mask := ScreenMask{Rect: [4]float32{0.2, 0.2, 0.4, 0.4}, RadiusPx: 12}
	// Fully inside: returned unchanged bit-for-bit.
	inside := [4]float32{0.25, 0.25, 0.1, 0.1}
	if got, ok := mask.Clip(inside); !ok || got != inside {
		t.Errorf("inside clip = %v ok=%v", got, ok)
	}
	// Partial overlap clips to slot.
	part := [4]float32{0.1, 0.1, 0.3, 0.5}
	got, ok := mask.Clip(part)
	if !ok || !close4(got, [4]float32{0.2, 0.2, 0.2, 0.4}) {
		t.Errorf("partial clip = %v ok=%v", got, ok)
	}
	if _, ok := mask.Clip([4]float32{0.8, 0.8, 0.1, 0.1}); ok {
		t.Error("disjoint must be empty")
	}
	g := &FrameGeometry{
		ScreenMask: &mask,
		SDst:       [4]float32{0.1, 0.1, 0.8, 0.8},
	}
	dst, src, quad, radius := g.MaskFlatScreen(
		[4]float32{0.1, 0.1, 0.8, 0.8},
		[4]float32{0, 0, 1, 1},
		[2]float32{800, 800},
		20,
		[2]float32{1000, 1000},
	)
	if !close4(dst, [4]float32{0.2, 0.2, 0.4, 0.4}) {
		t.Errorf("masked dst = %v", dst)
	}
	// src maps the dst sub-rect linearly: dst x 0.1..0.9 is src 0..1, clip at .2..0.6 => .125..0.625.
	wantSrc := [4]float32{0.125, 0.125, 0.625, 0.625}
	if !close4(src, wantSrc) {
		t.Errorf("masked src = %v want %v", src, wantSrc)
	}
	if math.Abs(float64(quad[0]-400)) > 1e-3 || math.Abs(float64(quad[1]-400)) > 1e-3 || radius != 12 {
		t.Errorf("masked quad/radius = %v / %v", quad, radius)
	}
	// No mask: values pass through unchanged.
	plain := &FrameGeometry{}
	dst2, src2, quad2, rad2 := plain.MaskFlatScreen(inside, wantSrc, [2]float32{1, 2}, 3, [2]float32{100, 100})
	if dst2 != inside || src2 != wantSrc || quad2 != ([2]float32{1, 2}) || rad2 != 3 {
		t.Error("no mask must pass through")
	}
}

func TestReframeWarpedShiftsCornersAndTrail(t *testing.T) {
	cb := LayerCB{
		Dst:     [4]float32{0.1, 0.2, 0.3, 0.4},
		Fx:      [4]float32{0, 0, 10, 0},
		SrcPrev: [4]float32{10, 10, 0, 10},
		TrailA:  [4]float32{1, 2, 3, 4},
		TrailB:  [4]float32{5, 6, 7, 8},
		TrailMb: [4]float32{2, 0.5, 0, 0},
	}
	ReframeWarped(&cb, [4]float32{0.2, 0.1, 0.25, 0.5}, [2]float32{1000, 2000})
	// shift = [(0.2-0.1)*1000, (0.1-0.2)*2000] = [100, -200].
	if !close4(cb.Fx, [4]float32{-100, 200, -90, 200}) {
		t.Errorf("fx = %v", cb.Fx)
	}
	if !close4(cb.SrcPrev, [4]float32{-90, 210, -100, 210}) {
		t.Errorf("srcPrev = %v", cb.SrcPrev)
	}
	if !close4(cb.TrailA, [4]float32{-99, 202, -97, 204}) || !close4(cb.TrailB, [4]float32{-95, 206, -93, 208}) {
		t.Errorf("trail = %v / %v", cb.TrailA, cb.TrailB)
	}
	if cb.Dst != ([4]float32{0.2, 0.1, 0.25, 0.5}) || cb.QuadPx != ([2]float32{250, 1000}) {
		t.Errorf("dst/quad = %v %v", cb.Dst, cb.QuadPx)
	}
	// No trail taps: trail fields stay untouched.
	cb2 := LayerCB{Dst: [4]float32{0.1, 0, 0.2, 0.2}, Fx: [4]float32{1, 2, 3, 4}, TrailA: [4]float32{9, 9, 9, 9}}
	ReframeWarped(&cb2, [4]float32{0.2, 0, 0.2, 0.2}, [2]float32{100, 100})
	if cb2.TrailA != ([4]float32{9, 9, 9, 9}) {
		t.Error("no-tap trail must not move")
	}
}

func TestScreenTiltSrcAndAnnotationHelpers(t *testing.T) {
	flat := &FrameGeometry{SDst: [4]float32{0.1, 0.2, 0.5, 0.4}, SAnn: [4]float32{0.1, 0.2, 0.5, 0.4}, ScreenUVMax: [2]float32{0.9, 0.8}}
	if flat.Tilted() || flat.ScreenTilt([2]float32{500, 400}) != nil {
		t.Error("identity rotation must not be tilted")
	}
	uv := [4]float32{0.1, 0.2, 0.5, 0.6}
	if flat.ScreenSrc(uv) != uv {
		t.Error("unturned clip must not mirror")
	}
	turned := &FrameGeometry{ScreenTurn: true, ScreenUVMax: [2]float32{0.9, 0.8}}
	got := turned.ScreenSrc(uv)
	if !close4(got, [4]float32{0.8, 0.6, 0.4, 0.2}) {
		t.Errorf("turned src = %v", got)
	}
	// Rotated flat clip uses the bilinear quad; a device frame upgrades it to projective.
	rot := &FrameGeometry{ZoomRotation: [3]float32{0, 12, 0}, ZoomRotationDyn: [3]float32{}}
	q := rot.ScreenTilt([2]float32{500, 400})
	if q == nil || q.Projective {
		t.Errorf("rotated quad = %+v (expected bilinear)", q)
	}
	rot.WindowFrame = &WindowFrame{Kind: scene.FrameLaptop}
	if qDev := rot.ScreenTilt([2]float32{500, 400}); qDev == nil || !qDev.Projective {
		t.Error("unmasked device must use projective warp")
	}
	rot.WindowFrame = &WindowFrame{Kind: scene.FrameWindow}
	if q2 := rot.ScreenTilt([2]float32{500, 400}); q2 == nil || q2.Projective {
		t.Error("window frame stays bilinear")
	}
	rot.WindowFrame = &WindowFrame{Kind: scene.FrameLaptop}
	rot.ScreenMask = &ScreenMask{Rect: [4]float32{0, 0, 1, 1}}
	if q3 := rot.ScreenTilt([2]float32{500, 400}); q3.Projective {
		t.Error("masked device must stay bilinear")
	}
	rot.ScreenMask = nil
	rot.WindowFrame = nil
	if q4 := rot.ScreenTilt([2]float32{500, 400}); q4 == nil || q4.Projective {
		t.Error("unframed rotated screen stays bilinear")
	}
	// Real camera wins over rotation and yields a quad.
	camPose := camera.Rest
	cam := &FrameGeometry{Camera: &camPose}
	if !cam.Tilted() || cam.ScreenTilt([2]float32{500, 400}) == nil {
		t.Error("camera must produce a tilted quad")
	}
	if cam.DepthOfFieldOn(true) || cam.DepthOfFieldOn(false) {
		t.Error("dof requires depth_of_field setting")
	}
	cam.DepthOfField = true
	if !cam.DepthOfFieldOn(true) || !cam.DepthOfFieldOn(false) {
		t.Error("dof on for a tilted screen")
	}

	// Annotations use sAnn, never the zoomed sDst.
	if d := flat.AnnotationDst(0.5, 0.5, 0.2, 0.1); !close4(d, [4]float32{0.35, 0.4, 0.1, 0.04}) {
		t.Errorf("annotation dst = %v", d)
	}
	if h := flat.AnnotationAnchorHPx(1000); h != 400 {
		t.Errorf("anchor height = %v", h)
	}
	if flat.ScreenSquareTop() != 0 {
		t.Error("no frame sno square top")
	}
	win := &FrameGeometry{WindowFrame: &WindowFrame{Kind: scene.FrameWindow}}
	if win.ScreenSquareTop() != 1 {
		t.Error("window field must be square top")
	}
	phone := &FrameGeometry{WindowFrame: &WindowFrame{Kind: scene.FramePhone}}
	if phone.ScreenSquareTop() != 0 {
		t.Error("phone is not square top")
	}
}

func TestTiltTrailAndScreenTrail(t *testing.T) {
	g := &FrameGeometry{
		ZoomRotation:     [3]float32{0, 10, 0},
		ZoomRotationPrev: [3]float32{0, 8, 0},
		MbTaps:           4,
		MbAmount:         0.5,
		SDst:             [4]float32{0.1, 0.1, 0.8, 0.8},
		SDstPrev:         [4]float32{0.15, 0.1, 0.8, 0.8},
		ScreenUVMax:      [2]float32{1, 1},
	}
	trail := g.TiltTrail([2]float32{1000, 1000})
	if trail == nil || trail.Mb != ([2]float32{4, 0.5}) {
		t.Fatalf("trail = %+v", trail)
	}
	if !g.ScreenTrail([2]float32{1000, 1000}) {
		t.Error("moved tilted box must blur as a whole")
	}
	if g.ScreenPixelTaps([2]float32{1000, 1000}) != 1 {
		t.Error("whole-object blur uses 1 pixel tap")
	}
	if g.TiltPixelTrail([2]float32{1000, 1000}) != nil {
		t.Error("tilt pixel trail suppressed under whole-object screen trail")
	}
	// Same box and same rotation: nothing moved in the plane.
	g.SDstPrev = g.SDst
	g.ZoomRotationPrev = g.ZoomRotation
	if g.ScreenTrail([2]float32{1000, 1000}) {
		t.Error("identical current/previous plane must not trail")
	}
	if g.TiltPixelTrail([2]float32{1000, 1000}) == nil {
		t.Error("pixel trail expected when no screen trail")
	}
	// No motion blur / masked / fill tilt disable trail.
	g.MbAmount = 0
	if g.TiltTrail([2]float32{1000, 1000}) != nil {
		t.Error("no mb must disable tilt trail")
	}
	g.MbAmount = 0.5
	g.ScreenMask = &ScreenMask{Rect: [4]float32{0, 0, 1, 1}}
	if g.ScreenTrail([2]float32{1000, 1000}) {
		t.Error("masked layout must not trail the whole screen")
	}
	g.ScreenMask = nil
	g.FillTilt = true
	if g.ScreenTrail([2]float32{1000, 1000}) {
		t.Error("tilted fill must not trail whole screen")
	}
	// Flat screen: trail is the box difference.
	flat := &FrameGeometry{MbTaps: 2, MbAmount: 0.2, SDst: [4]float32{0, 0, 1, 1}, SDstPrev: [4]float32{0, 0, 0.9, 1}}
	if !flat.ScreenTrail([2]float32{100, 100}) {
		t.Error("flat moving box must trail")
	}
	flat.SDstPrev = flat.SDst
	if flat.ScreenTrail([2]float32{100, 100}) {
		t.Error("flat unmoved box must not trail")
	}
}

func TestScreenShadowOffsetAndMasks(t *testing.T) {
	g := &FrameGeometry{ScreenUnitPx: 100, SDst: [4]float32{0.1, 0.1, 0.8, 0.8}, SRadius: 20}
	off := g.ScreenShadowOffset()
	if off[0] != 0 || math.Abs(float64(off[1]-ScreenShadowOffsetFrac*100)) > 1e-5 {
		t.Errorf("flat shadow offset = %v", off)
	}
	pose := camera.CameraPose{Weight: 0.5}
	g.Camera = &pose
	off = g.ScreenShadowOffset()
	if math.Hypot(float64(off[0]), float64(off[1])) < 1.0 || off[0] <= 0 || off[1] <= 0 {
		t.Errorf("camera shadow offset = %v", off)
	}
	mag := math.Hypot(float64(off[0]), float64(off[1]))
	if math.Abs(mag-float64(ScreenShadowOffsetFrac*100)) > 1e-4 {
		t.Errorf("shadow offset magnitude = %v", mag)
	}
	g.ScreenMask = &ScreenMask{Rect: [4]float32{0, 0, 1, 1}, RadiusPx: 9}
	if off := g.ScreenShadowOffset(); off[0] != 0 || math.Abs(float64(off[1]-ScreenShadowOffsetFrac*100)) > 1e-5 {
		t.Errorf("masked shadow offset = %v", off)
	}
	if g.FrameBox() != g.ScreenMask.Rect || g.FrameScreenRadius() != 9 {
		t.Error("masked frame box/radius should come from mask")
	}
	g.ScreenMask = nil
	if g.FrameBox() != g.SDst || g.FrameScreenRadius() != g.SRadius {
		t.Error("unmasked frame box/radius should come from screen")
	}
}

func TestEffectPointerUprightAndModel3D(t *testing.T) {
	track := cursor.New(
		[]cursor.Sample{{T: 0, X: 0.5, Y: 0.5}, {T: 3, X: 0.5, Y: 0.5}},
		[]float32{2.0},
		[]cursor.TypeChange{{T: 0, Type: "arrow"}},
	)
	spr := map[string]scene.SceneCursorSprite{"arrow": {HotspotX: 0.1, HotspotY: 0.1}}
	sc := &scene.Scene{Cursor: scene.SceneCursor{CursorSprites: spr}}
	g := &FrameGeometry{
		SDst:        [4]float32{0.1, 0.1, 0.8, 0.8},
		Cut:         [4]float32{0, 0, 1, 1},
		ScreenUVMax: [2]float32{1, 1},
	}
	live := DefaultLiveParams()
	in := CursorPlanInput{RenderPx: [2]float32{1000, 1000}, UMax: 1, VMax: 1, Cfg: &config.Cfg{Cursor: true}, Live: live, Scene: sc, Track: track, T: 2.0}
	ptr := EffectPointerFor(g, &in)
	if ptr.Cursor == nil || !close2(*ptr.Cursor, [2]float32{0.5, 0.5}) {
		t.Errorf("upright effect cursor = %v", ptr.Cursor)
	}
	if len(ptr.Clicks) != 1 || !close2(ptr.Clicks[0].Point, [2]float32{0.5, 0.5}) || ptr.Clicks[0].Age != 0 {
		t.Errorf("clicks = %+v", ptr.Clicks)
	}
	// Point outside the cut hides the cursor and filters clicks.
	outCut := &FrameGeometry{SDst: g.SDst, Cut: [4]float32{0.6, 0.6, 0.9, 0.9}, ScreenUVMax: [2]float32{1, 1}}
	ptr2 := EffectPointerFor(outCut, &in)
	if ptr2.Cursor != nil || len(ptr2.Clicks) != 0 {
		t.Errorf("outside cut pointer = %+v", ptr2)
	}
	// Model3d with a mapped sprite & tilted camera: identity plane yields same output centre.
	live.CursorModel3d = true
	gTyped := &FrameGeometry{SDst: g.SDst, Cut: g.Cut, ScreenUVMax: g.ScreenUVMax, ZoomRotation: [3]float32{0, 10, 0}}
	in.Live = live
	ptr3 := EffectPointerFor(gTyped, &in)
	if ptr3.Cursor == nil || math.Abs(float64(ptr3.Cursor[0]-0.5)) > 0.05 || math.Abs(float64(ptr3.Cursor[1]-0.5)) > 0.05 {
		t.Errorf("model3d tilted pointer = %v", ptr3.Cursor)
	}
	// VisibleAt false hides it.
	hidden := cursor.NewWithVisibility(
		[]cursor.Sample{{T: 0, X: 0.5, Y: 0.5}, {T: 3, X: 0.5, Y: 0.5}},
		[]float32{2.0},
		[]cursor.TypeChange{{T: 0, Type: "arrow"}},
		[]cursor.Visibility{{T: 0, Visible: false}},
	)
	in.Track = hidden
	ptr4 := EffectPointerFor(g, &in)
	if ptr4.Cursor != nil && len(ptr4.Clicks) == 0 {
		t.Errorf("hidden cursor pointer = %+v", ptr4)
	}
	_ = regions.IsIdentityRotation([3]float32{})
}

func close2(a, b [2]float32) bool {
	return math.Abs(float64(a[0]-b[0])) <= 1e-5 && math.Abs(float64(a[1]-b[1])) <= 1e-5
}
