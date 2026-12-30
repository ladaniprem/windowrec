package framegeometry

import (
	"math"
	"testing"

	"windowrec.local/compositor/scene"
)

func TestWindowFrameCBFlatChromeAndDevice(t *testing.T) {
	g := &FrameGeometry{
		SDst: [4]float32{0.1, 0.1, 0.8, 0.8},
		WindowFrame: &WindowFrame{
			Kind:    scene.FrameWindow,
			Margins: [4]float32{0.02, 0.04, 0.02, 0.02},
			Radius:  [2]float32{12, 12},
		},
	}
	render := [2]float32{1000, 1000}
	cb, ok := g.WindowFrameCB(render)
	if !ok {
		t.Fatal("flat window frame cb missing")
	}
	if cb.Mode != 14 || cb.Color != ([4]float32{0.925, 0.925, 0.935, 1}) || cb.Mb != ([4]float32{0, 0, 0, 0.16}) {
		t.Errorf("window cb header = %+v", cb)
	}
	// Screen 800px; margins: left/right 16px, top 32px, bottom 16px -> frame 832x848.
	wantDst := [4]float32{0.084, 0.068, 0.832, 0.848}
	if !close4(cb.Dst, wantDst) {
		t.Errorf("window frame dst = %v want %v", cb.Dst, wantDst)
	}
	if cb.QuadPx != ([2]float32{832, 848}) || cb.RadiusPx != 12 {
		t.Errorf("window frame quad/radius = %v / %v", cb.QuadPx, cb.RadiusPx)
	}
	if cb.Fx != ([4]float32{0, 0, 832, 0}) || cb.SrcPrev != ([4]float32{832, 848, 0, 848}) {
		t.Errorf("window local corners = %v / %v", cb.Fx, cb.SrcPrev)
	}
	wantPlane := [4]float32{832, 848, 32, 16}
	for i := range wantPlane {
		if math.Abs(float64(cb.DstPrev[i]-wantPlane[i])) > 1e-3 {
			t.Errorf("window plane/bar/line = %v want %v", cb.DstPrev, wantPlane)
			break
		}
	}
	if cb.Src != ([4]float32{0, 0, 0, 0}) {
		t.Errorf("flat window src = %v", cb.Src)
	}

	// Dark frame uses graphite fill and white line.
	g.WindowFrame = &WindowFrame{Kind: scene.FrameWindow, Dark: true, Margins: [4]float32{0.02, 0.04, 0.02, 0.02}, Radius: [2]float32{12, 12}}
	cbDark, _ := g.WindowFrameCB(render)
	if cbDark.Color != ([4]float32{0.165, 0.165, 0.180, 1}) || cbDark.Mb != ([4]float32{1, 1, 1, 0.14}) {
		t.Errorf("dark window colors = %+v", cbDark)
	}

	// Device without a block mask has no under-screen layer.
	g.WindowFrame = &WindowFrame{Kind: scene.FrameLaptop}
	if _, ok := g.WindowFrameCB(render); ok {
		t.Error("unmasked device should not emit a window frame cb")
	}
	// Device under a block mask draws the glass slot (mode 1).
	g.ScreenMask = &ScreenMask{Rect: [4]float32{0.2, 0.3, 0.4, 0.5}, RadiusPx: 19}
	glass, ok := g.WindowFrameCB(render)
	if !ok {
		t.Fatal("device glass layer missing")
	}
	if glass.Mode != 1 || glass.Dst != g.ScreenMask.Rect || glass.RadiusPx != 19 ||
		glass.QuadPx != ([2]float32{400, 500}) || glass.Color[3] != 1 {
		t.Errorf("device glass cb = %+v", glass)
	}
	// deviceGlassRGBA mirrors the shader albedo x light.
	lit := 0.36 + 0.75*ModelLight[2]
	wantGlass := [4]float32{0.031 * lit, 0.034 * lit, 0.040 * lit, 1}
	if !close4(glass.Color, wantGlass) {
		t.Errorf("device glass color = %v want %v", glass.Color, wantGlass)
	}
}

func TestFrameTiltUnderScreenMask(t *testing.T) {
	g := &FrameGeometry{
		SDst:         [4]float32{0.1, 0.1, 0.8, 0.8},
		ZoomRotation: [3]float32{0, 10, 0},
		ScreenMask:   &ScreenMask{Rect: [4]float32{0.2, 0.2, 0.6, 0.6}},
	}
	if g.FrameTilt([2]float32{1000, 1000}) != nil {
		t.Error("masked layout keeps its frame flat")
	}
	if got := g.FrameCenterPx([2]float32{1000, 1000}); got != ([2]float32{500, 500}) {
		t.Errorf("masked frame center = %v want mask slot centre", got)
	}
	g.ScreenMask = nil
	if g.FrameTilt([2]float32{1000, 1000}) == nil {
		t.Error("unmasked tilted screen provides a frame plane")
	}
}

func TestScreenTrailCBFlatAndTilted(t *testing.T) {
	flat := &FrameGeometry{
		SDst:        [4]float32{0.1, 0.1, 0.8, 0.8},
		SDstPrev:    [4]float32{0.1, 0.1, 0.8, 0.8},
		Cut:         [4]float32{0.1, 0.2, 0.8, 0.7},
		SRadius:     20,
		MbTaps:      4,
		MbAmount:    0.5,
		ScreenUVMax: [2]float32{1, 1},
	}
	cb := flat.ScreenTrailCB([2]float32{1000, 1000}, false)
	if cb.Mode != 18 || cb.Dst != ([4]float32{0, 0, 1, 1}) || cb.QuadPx != ([2]float32{800, 800}) {
		t.Errorf("flat trail = %+v", cb)
	}
	if cb.Src != ([4]float32{0.1, 0.2, 0.8, 0.7}) || cb.Fx != flat.SDst || cb.DstPrev != flat.SDstPrev ||
		cb.RadiusPx != 20 || cb.Mb != ([4]float32{4, 0.5, 0, 0}) {
		t.Errorf("flat trail fields = %+v", cb)
	}
	if cb.TrailA != ([4]float32{}) || cb.TrailB != ([4]float32{}) || cb.TrailMb != ([4]float32{}) {
		t.Errorf("flat trail should have no trail copies: %v %v %v", cb.TrailA, cb.TrailB, cb.TrailMb)
	}

	// Tilted screen with a moved previous frame: mode 18 uses plane corners + trail copies.
	g := &FrameGeometry{
		SDst:             [4]float32{0.1, 0.1, 0.8, 0.8},
		SDstPrev:         [4]float32{0.14, 0.1, 0.8, 0.8},
		Cut:              [4]float32{0, 0, 1, 1},
		SRadius:          20,
		MbTaps:           4,
		MbAmount:         0.5,
		ZoomRotation:     [3]float32{0, 10, 0},
		ZoomRotationPrev: [3]float32{0, 10, 0},
		FocusPlane:       [2]float32{0.7, 0.3},
		ScreenUVMax:      [2]float32{1, 1},
	}
	render := [2]float32{1000, 1000}
	tilted := g.ScreenTrailCB(render, true)
	quad := g.ScreenTiltIn(render)
	trail := g.TiltTrail(render)
	if quad == nil || trail == nil {
		t.Fatal("test setup: tilted screen and trail expected")
	}
	if tilted.Mb[0] != 4 || tilted.Mb[1] != 0.5 || tilted.Mb[2] != 1 || tilted.Mb[3] != quad.WarpFlag() {
		t.Errorf("tilted trail mb = %v", tilted.Mb)
	}
	if math.Abs(float64(tilted.QuadPx[0]-800*quad.Scale)) > 1e-3 || math.Abs(float64(tilted.RadiusPx-20*quad.Scale)) > 1e-3 {
		t.Errorf("plane-sized quad/radius = %v / %v", tilted.QuadPx, tilted.RadiusPx)
	}
	// Trail corners mapped into 0..1 output around the current screen centre.
	c := g.ScreenCenterPx(render)
	out := func(p [2]float32) [2]float32 { return [2]float32{(c[0] + p[0]) / 1000, (c[1] + p[1]) / 1000} }
	wantTL, wantTR := out(quad.Corners[0]), out(quad.Corners[1])
	wantBR, wantBL := out(quad.Corners[2]), out(quad.Corners[3])
	if math.Abs(float64(tilted.Fx[0]-wantTL[0])) > 1e-4 || math.Abs(float64(tilted.Fx[2]-wantTR[0])) > 1e-4 ||
		math.Abs(float64(tilted.SrcPrev[1]-wantBR[1])) > 1e-4 || math.Abs(float64(tilted.SrcPrev[2]-wantBL[0])) > 1e-4 {
		t.Errorf("trail plane corners = %v / %v", tilted.Fx, tilted.SrcPrev)
	}
	wantPTL, wantPTR := out(trail.Corners[0]), out(trail.Corners[1])
	if math.Abs(float64(tilted.TrailA[0]-wantPTL[0])) > 1e-4 || math.Abs(float64(tilted.TrailA[2]-wantPTR[0])) > 1e-4 {
		t.Errorf("previous trail corners = %v want ptl %v ptr %v", tilted.TrailA, wantPTL, wantPTR)
	}
	plane := TiltedScreenCB(*quad, [2]float32{800, 800}, c, g.Cut, g.FocusPlane, 0, 0, true, render, nil, nil)
	if tilted.TrailMb != plane.Mb {
		t.Errorf("trail_mb should carry plane depth mb: %v vs %v", tilted.TrailMb, plane.Mb)
	}
	if tilted.Color[0] != plane.Color[0] || tilted.Color[1] != plane.Color[1] || tilted.Color[2] != 0 || tilted.Color[3] != 0 {
		t.Errorf("trail color = %v want plane light xy only %v", tilted.Color, plane.Color)
	}
}
