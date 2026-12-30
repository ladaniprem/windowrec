package framegeometry

import (
	"math"
	"testing"

	"windowrec.local/compositor/scene"
)

func frameSpacePtr() *string {
	s := "frame"
	return &s
}

func TestPrivacyMaskFrameSpaceInvalidAndFlat(t *testing.T) {
	g := &FrameGeometry{
		SDst:     [4]float32{0.1, 0.1, 0.8, 0.8},
		SAnn:     [4]float32{0.1, 0.1, 0.8, 0.8},
		SDstPrev: [4]float32{0.1, 0.1, 0.8, 0.8},
	}
	render := [2]float32{1000, 1000}
	if _, ok := g.PrivacyMaskFor(scene.SceneAnnotation{Space: frameSpacePtr(), X: 0, Y: 0, W: 0, H: 0.1}, render); ok {
		t.Error("zero width must fail")
	}
	if _, ok := g.PrivacyMaskFor(scene.SceneAnnotation{Space: frameSpacePtr(), X: 0, Y: 0, W: 1, H: 1}, [2]float32{0, 1000}); ok {
		t.Error("zero render width must fail")
	}
	frameMask, ok := g.PrivacyMaskFor(scene.SceneAnnotation{Space: frameSpacePtr(), X: 0.1, Y: 0.2, W: 0.3, H: 0.4}, render)
	if !ok {
		t.Fatal("frame-space mask failed")
	}
	want := [4]float32{0.099, 0.199, 0.302, 0.402}
	if !close4(frameMask.Dst, want) || frameMask.Strength != 1 || frameMask.Warp != nil || !frameMask.OvalOk {
		t.Errorf("frame-space mask = %+v want dst %v", frameMask, want)
	}

	// Flat zoomed screen: mask is annotation in sDst, padded, oval allowed.
	g.ZoomRotation = [3]float32{0, 10, 0} // tilted now: reset below
	g.ZoomRotation = [3]float32{}
	g.SDst = [4]float32{0.1, 0.1, 0.8, 0.8}
	g.SAnn = [4]float32{0.1, 0.1, 0.4, 0.4} // zoom scale 2 in y
	ann := scene.SceneAnnotation{X: 0.25, Y: 0.25, W: 0.25, H: 0.25}
	m, ok := g.PrivacyMaskFor(ann, render)
	if !ok {
		t.Fatal("flat mask failed")
	}
	// upright [.3,.3,.2,.2]; zoomK = .8/.4 = 2; pad 2px = .002 each side.
	if !close4(m.Dst, [4]float32{0.298, 0.298, 0.204, 0.204}) {
		t.Errorf("flat zoom mask dst = %v", m.Dst)
	}
	if m.Strength != 2 || !m.OvalOk || m.Warp != nil || m.Projective {
		t.Errorf("flat zoom mask params = %+v", m)
	}
	if m.QuadPx != ([2]float32{204, 204}) {
		t.Errorf("flat zoom quadPx = %v", m.QuadPx)
	}
}

func TestPrivacyMaskFlatTrailAndSlotClip(t *testing.T) {
	g := &FrameGeometry{
		SDst:     [4]float32{0.1, 0.1, 0.8, 0.8},
		SDstPrev: [4]float32{0.05, 0.1, 0.8, 0.8},
		SAnn:     [4]float32{0.1, 0.1, 0.8, 0.8},
		MbTaps:   4,
		MbAmount: 0.5,
	}
	render := [2]float32{1000, 1000}
	ann := scene.SceneAnnotation{X: 0.25, Y: 0.25, W: 0.25, H: 0.25}
	m, ok := g.PrivacyMaskFor(ann, render)
	if !ok {
		t.Fatal("trail mask failed")
	}
	// union of [.3,.3,.2,.2] and [.25,.3,.2,.2] => [.25,.3,.25,.2], padded 1px.
	if !close4(m.Dst, [4]float32{0.249, 0.299, 0.252, 0.202}) {
		t.Errorf("trail mask dst = %v", m.Dst)
	}
	if m.OvalOk {
		t.Error("trail mask must disable oval")
	}
	// Motion blur off: no trail, oval ok.
	g.MbAmount = 0
	m2, _ := g.PrivacyMaskFor(ann, render)
	if !m2.OvalOk || !close4(m2.Dst, [4]float32{0.299, 0.299, 0.202, 0.202}) {
		t.Errorf("no-trail mask = %+v", m2)
	}

	// Slot mask clips the padded rect; clipped disables oval and dst becomes intersection.
	g.ScreenMask = &ScreenMask{Rect: [4]float32{0.4, 0.4, 0.1, 0.1}}
	m3, ok := g.PrivacyMaskFor(ann, render)
	if !ok {
		t.Fatal("clipped mask should still exist")
	}
	if !close4(m3.Dst, [4]float32{0.4, 0.4, 0.1, 0.1}) {
		t.Errorf("clipped mask dst = %v", m3.Dst)
	}
	if m3.OvalOk {
		t.Error("clipped mask must disable oval")
	}
	// Disjoint slot: no mask at all.
	g.ScreenMask = &ScreenMask{Rect: [4]float32{0.9, 0.9, 0.1, 0.1}}
	if _, ok := g.PrivacyMaskFor(ann, render); ok {
		t.Error("disjoint slot must hide nothing (no mask)")
	}
}

func TestPrivacyMaskTiltedTrailAndWarpFields(t *testing.T) {
	g := &FrameGeometry{
		SDst:             [4]float32{0.1, 0.1, 0.8, 0.8},
		SAnn:             [4]float32{0.1, 0.1, 0.8, 0.8},
		SDstPrev:         [4]float32{0.1, 0.1, 0.8, 0.8},
		ZoomRotation:     [3]float32{0, 10, 0},
		ZoomRotationPrev: [3]float32{0, 10, 0},
	}
	render := [2]float32{1000, 1000}
	ann := scene.SceneAnnotation{X: 0.4, Y: 0.4, W: 0.2, H: 0.2}
	m, ok := g.PrivacyMaskFor(ann, render)
	if !ok {
		t.Fatal("tilted mask failed")
	}
	if m.Warp == nil || m.Projective || !m.OvalOk || m.Strength < 1 {
		t.Errorf("tilted mask params = %+v", m)
	}
	dstPrev, srcPrev, mb := m.WarpFields()
	if mb != ([4]float32{0, 0, 1, 0}) {
		t.Errorf("tilted warp mb = %v", mb)
	}
	tl, tr, br, bl := m.Warp[0], m.Warp[1], m.Warp[2], m.Warp[3]
	if dstPrev != ([4]float32{tl[0], tl[1], tr[0], tr[1]}) || srcPrev != ([4]float32{br[0], br[1], bl[0], bl[1]}) {
		t.Errorf("warp fields = %v / %v", dstPrev, srcPrev)
	}
	if m.Dst[2] <= 0 || m.Dst[3] <= 0 || m.QuadPx[0] <= 0 || m.QuadPx[1] <= 0 {
		t.Errorf("mask box invalid: %+v", m)
	}

	// Device frame upgrades the plane to projective warp.
	g.WindowFrame = &WindowFrame{Kind: scene.FrameLaptop}
	mProj, _ := g.PrivacyMaskFor(ann, render)
	if !mProj.Projective {
		t.Error("device frame mask must be projective")
	}
	if _, _, mb2 := mProj.WarpFields(); mb2[3] != 1 {
		t.Errorf("projective mb.w = %v want 1", mb2[3])
	}
	g.WindowFrame = nil

	// Trail: prior plane moved; mask grows, oval disabled.
	withoutTrail := m
	g.MbTaps = 4
	g.MbAmount = 0.5
	g.SDstPrev = [4]float32{0.15, 0.1, 0.8, 0.8}
	g.ZoomRotationPrev = [3]float32{0, 8, 0}
	mTrail, ok := g.PrivacyMaskFor(ann, render)
	if !ok {
		t.Fatal("trail tilted mask failed")
	}
	if mTrail.OvalOk {
		t.Error("tilted trail must disable oval")
	}
	if !(mTrail.QuadPx[0] >= withoutTrail.QuadPx[0]-1e-3 && mTrail.QuadPx[1] >= withoutTrail.QuadPx[1]-1e-3) {
		t.Errorf("trail mask should cover the current box: %v vs %v", mTrail.QuadPx, withoutTrail.QuadPx)
	}

	// Under a block-layout slot mask: dst clipped to slot, quad_px from slot, warp preserved.
	g.MbAmount = 0
	g.ScreenMask = &ScreenMask{Rect: [4]float32{0.4, 0.4, 0.1, 0.1}}
	mClipped, ok := g.PrivacyMaskFor(ann, render)
	if !ok {
		t.Fatal("clipped tilted mask failed")
	}
	if !(mClipped.Dst[0] >= 0.4 && mClipped.Dst[1] >= 0.4 && mClipped.Dst[2] <= 0.1+1e-6 && mClipped.Dst[3] <= 0.1+1e-6) {
		t.Errorf("clipped tilted dst = %v", mClipped.Dst)
	}
	// Upright mask warp fields are all zero.
	if a, b, c := (PrivacyMask{}).WarpFields(); a != ([4]float32{}) || b != ([4]float32{}) || c != ([4]float32{}) {
		t.Errorf("upright warp fields = %v %v %v", a, b, c)
	}
	_ = math.Abs(0)
}
