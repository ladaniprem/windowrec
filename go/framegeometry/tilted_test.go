package framegeometry

import (
	"math"
	"testing"

	"windowrec.local/compositor/regions"
	"windowrec.local/compositor/scene"
)

func TestTiltedScreenCBDepthLocalCornersAndTrail(t *testing.T) {
	quad := regions.TiltedQuad{
		Corners:     [4][2]float32{{-40, -20}, {40, -20}, {40, 20}, {-40, 20}},
		Scale:       0.8,
		Rot:         [3]float32{0, 10, 0},
		Perspective: 1000,
		DepthK:      [2]float32{0.01, 0.02},
	}
	renderPx := [2]float32{1000, 1000}
	cb := TiltedScreenCB(
		quad,
		[2]float32{500, 500},
		[2]float32{500, 500},
		[4]float32{0.1, 0.2, 0.9, 0.8},
		[2]float32{0.5, 0.5},
		20,
		10,
		true,
		renderPx,
		nil,
		&TiltTrail{
			Corners: [4][2]float32{{-50, -25}, {50, -25}, {50, 25}, {-50, 25}},
			Mb:      [2]float32{4, 0.5},
		},
	)
	if cb.Mode != 8 || !cb.NeedsModels() == false {
		// mode 8 does not need models shader
	}
	if cb.RadiusPx != 16 {
		t.Errorf("radius scaled = %v want 16", cb.RadiusPx)
	}
	if !close4(cb.Dst, [4]float32{0.46, 0.48, 0.08, 0.04}) {
		t.Errorf("dst = %v", cb.Dst)
	}
	if cb.QuadPx != ([2]float32{80, 40}) {
		t.Errorf("quad px = %v", cb.QuadPx)
	}
	if cb.Fx != ([4]float32{0, 0, 80, 0}) || cb.SrcPrev != ([4]float32{80, 40, 0, 40}) {
		t.Errorf("local corners = %v / %v", cb.Fx, cb.SrcPrev)
	}
	if cb.DstPrev != ([4]float32{400, 400, 1, 0}) {
		t.Errorf("dst_prev = %v want plane px, top lift flag, warp flag", cb.DstPrev)
	}
	if cb.Src != ([4]float32{0.1, 0.2, 0.9, 0.8}) {
		t.Errorf("src = %v", cb.Src)
	}
	// top lift scaled into the plane; color 3 is light (0 here).
	if math.Abs(float64(cb.Color[2]-8)) > 1e-5 || cb.Color[3] != 0 || cb.Color[0] != 0 || cb.Color[1] != 0 {
		t.Errorf("color = %v", cb.Color)
	}
	// Depth mb uses the quad: gx=500*0.8*0.01=4, gy=8, zFocus=0, k=dof?24/1000=0.024.
	if math.Abs(float64(cb.Mb[0]-4)) > 1e-5 || math.Abs(float64(cb.Mb[1]-8)) > 1e-5 ||
		math.Abs(float64(cb.Mb[2])) > 1e-5 || math.Abs(float64(cb.Mb[3]-0.024)) > 1e-5 {
		t.Errorf("depth mb = %v", cb.Mb)
	}
	// Trail local corners shifted by bbox origin (-40,-20), plus spread.
	if cb.TrailA != ([4]float32{-10, -5, 90, -5}) || cb.TrailB != ([4]float32{90, 45, -10, 45}) ||
		cb.TrailMb != ([4]float32{4, 0.5, 0, 0}) {
		t.Errorf("trail = %v / %v / %v", cb.TrailA, cb.TrailB, cb.TrailMb)
	}
}

func TestTiltedScreenCBLampMaskAndSquareTop(t *testing.T) {
	quad := regions.TiltedQuad{
		Corners:     [4][2]float32{{-100, -50}, {100, -50}, {100, 50}, {-100, 50}},
		Scale:       1,
		Rot:         [3]float32{0, 15, 0},
		Perspective: 800,
		Offset:      [2]float32{10, -5},
		Lamp:        true,
	}
	mask := &ScreenMask{Rect: [4]float32{0.2, 0.2, 0.6, 0.6}, RadiusPx: 12, SquareTop: true}
	cb := TiltedScreenCB(quad, [2]float32{800, 400}, [2]float32{500, 500}, [4]float32{0, 0, 1, 1},
		[2]float32{0.5, 0.5}, 20, 0, false, [2]float32{1000, 1000}, mask, nil)
	// Light: derivatives around the plane centre are non-zero when the camera is tilted.
	if cb.Color[0] == 0 && cb.Color[1] == 0 {
		t.Errorf("lamp light should be non-zero under tilted camera: %v", cb.Color)
	}
	// Mask reframes dst to slot, local coords subtract shift, color3 = -radius when square top.
	if !close4(cb.Dst, [4]float32{0.2, 0.2, 0.6, 0.6}) {
		t.Errorf("masked dst = %v", cb.Dst)
	}
	if cb.Color[3] != -12 {
		t.Errorf("square-top color3 = %v want -12", cb.Color[3])
	}
	// Local corners shifted by new dst origin: old dst origin was (400,450)/1000=(.4,.45); new .2 shifts by (200,250) px.
	wantFx := [4]float32{200, 250, 400, 250}
	for i := range wantFx {
		if math.Abs(float64(cb.Fx[i]-wantFx[i])) > 1e-3 {
			t.Errorf("reframed fx = %v want %v", cb.Fx, wantFx)
			break
		}
	}
	if cb.QuadPx[0] != 600 || cb.QuadPx[1] != 600 {
		t.Errorf("reframed quad = %v", cb.QuadPx)
	}
	// Non-square-top mask writes positive radius.
	mask.SquareTop = false
	cb2 := TiltedScreenCB(quad, [2]float32{800, 400}, [2]float32{500, 500}, [4]float32{0, 0, 1, 1},
		[2]float32{0.5, 0.5}, 20, 0, false, [2]float32{1000, 1000}, mask, nil)
	if cb2.Color[3] != 12 {
		t.Errorf("non-square-top color3 = %v want 12", cb2.Color[3])
	}
	// Projective warp flag copied into dst_prev.w.
	quad.Projective = true
	cb3 := TiltedScreenCB(quad, [2]float32{800, 400}, [2]float32{500, 500}, [4]float32{0, 0, 1, 1},
		[2]float32{0.5, 0.5}, 20, 0, false, [2]float32{1000, 1000}, nil, nil)
	if cb3.DstPrev[3] != 1 {
		t.Errorf("projective flag = %v", cb3.DstPrev[3])
	}
}

func TestScreenTopLiftAndShadowHelpers(t *testing.T) {
	g := &FrameGeometry{
		SDst:        [4]float32{0.1, 0.1, 0.8, 0.8},
		WindowFrame: &WindowFrame{Kind: scene.FrameWindow, Margins: [4]float32{0.01, 0.04, 0.01, 0.01}},
	}
	// sW=800, sH=800: 0.04*800 - 0.01*800 = 24.
	if got := g.ScreenTopLiftPx([2]float32{1000, 1000}); math.Abs(float64(got-24)) > 1e-4 {
		t.Errorf("top lift = %v want 24", got)
	}
	// Phone frame has no top lift.
	g.WindowFrame.Kind = scene.FramePhone
	if got := g.ScreenTopLiftPx([2]float32{1000, 1000}); got != 0 {
		t.Errorf("phone top lift = %v", got)
	}
	// Masked + tilted window frame: lift 0 (screen pitches inside window).
	g.WindowFrame.Kind = scene.FrameWindow
	g.ZoomRotation = [3]float32{0, 10, 0}
	g.ScreenMask = &ScreenMask{Rect: [4]float32{0, 0, 1, 1}}
	if got := g.ScreenTopLiftPx([2]float32{1000, 1000}); got != 0 {
		t.Errorf("masked tilted top lift = %v", got)
	}
	// Masked + flat: frame box is the mask slot.
	g.ZoomRotation = [3]float32{}
	g.ScreenMask.Rect = [4]float32{0.2, 0.2, 0.4, 0.4}
	want := float32(0.04*400 - 0.01*400)
	if got := g.ScreenTopLiftPx([2]float32{1000, 1000}); math.Abs(float64(got-want)) > 1e-4 {
		t.Errorf("masked flat top lift = %v want %v", got, want)
	}

	corners := [4][2]float32{{100, 100}, {300, 100}, {300, 300}, {100, 300}}
	shadow := QuadShadowCB(corners, 20, 10, 0.4, [2]float32{1000, 1000})
	if shadow.Mode != 12 || shadow.Color[3] != 0.4 || shadow.RadiusPx != 20 {
		t.Errorf("shadow header = %+v", shadow)
	}
	// bbox 200x200 + 2*spread = 220x220, dst from (90,90) => (.09,.09,.22,.22).
	if !close4(shadow.Dst, [4]float32{0.09, 0.09, 0.22, 0.22}) || shadow.QuadPx != ([2]float32{220, 220}) {
		t.Errorf("shadow box = %v / %v", shadow.Dst, shadow.QuadPx)
	}
	if shadow.Fx != ([4]float32{10, 10, 210, 10}) || shadow.SrcPrev != ([4]float32{210, 210, 10, 210}) {
		t.Errorf("shadow corners = %v / %v", shadow.Fx, shadow.SrcPrev)
	}
	if shadow.Mb != ([4]float32{0, 10, 1, 0}) {
		t.Errorf("shadow mb = %v", shadow.Mb)
	}
	if r := QuadShadowMaxRadius(corners); math.Abs(float64(r-80)) > 1e-4 {
		t.Errorf("max radius square = %v want 80", r)
	}
	// Ease and lerp helpers.
	if EaseInOutCubic(0) != 0 || EaseInOutCubic(1) != 1 || math.Abs(float64(EaseInOutCubic(0.5)-0.5)) > 1e-5 {
		t.Error("ease endpoints/mid wrong")
	}
	if EaseInOutCubic(-1) != 0 || EaseInOutCubic(2) != 1 {
		t.Error("ease must clamp")
	}
	if Lerp(2, 4, 0.25) != 2.5 || Lerp4([4]float32{0, 0, 0, 0}, [4]float32{4, 8, 12, 16}, 0.5) != ([4]float32{2, 4, 6, 8}) {
		t.Error("lerp helpers wrong")
	}
}
