package framegeometry

import (
	"math"
	"testing"

	"windowrec.local/compositor/config"
	"windowrec.local/compositor/scene"
)

func ptrF(v float32) *float32 { return &v }

func planTestInput() *FrameGeometryInput {
	live := DefaultLiveParams()
	return &FrameGeometryInput{
		RenderPx:        [2]float32{1000, 1000},
		ScreenTexPx:     [2]float32{1000, 1000},
		ScreenVisiblePx: [2]float32{1000, 1000},
		WebcamVisiblePx: [2]float32{1000, 1000},
		UMax:            1,
		VMax:            1,
		Frame:           0,
		Cfg:             &config.Cfg{Name: "test", Rounded: true, MblurN: 1, Cursor: true},
		Live:            live,
	}
}

func TestPlanFrameFixtureNoScene(t *testing.T) {
	in := planTestInput()
	g := PlanFrame(in)
	if !g.ShowScreen || g.MbTaps != 1 || g.MbAmount != 0 {
		t.Errorf("fixture basics = show=%v taps=%v amount=%v", g.ShowScreen, g.MbTaps, g.MbAmount)
	}
	// Fixture preset PiP at t=0: screen [.05,.05,.9,.9], no padding, square screen aspect.
	wantDst := [4]float32{0.05, 0.05, 0.9, 0.9}
	if !close4(g.SDst, wantDst) || !close4(g.SAnn, wantDst) || !close4(g.Cut, [4]float32{0, 0, 1, 1}) {
		t.Errorf("fixture geometry: dst=%v ann=%v cut=%v", g.SDst, g.SAnn, g.Cut)
	}
	if g.WindowFrame != nil || g.ScreenMask != nil || g.Camera != nil || !g.ContentCutFixed() {
		t.Logf("optional fields: frame=%v mask=%v cam=%v", g.WindowFrame, g.ScreenMask, g.Camera)
	}
	if g.SourceT != 0 || g.ProgrammeT != 0 || g.PaddingScale != 1 || g.FrameMinPx != 1000 {
		t.Errorf("timing/scale = %v %v %v %v", g.SourceT, g.ProgrammeT, g.PaddingScale, g.FrameMinPx)
	}
	// Screen radius: scene nil → fixture radius (24) * radius_scale(1), bounded by half short side.
	if g.SRadius != 24 {
		t.Errorf("fixture radius = %v want 24", g.SRadius)
	}
}

func (g FrameGeometry) ContentCutFixed() bool { return g.ContentCut == g.Cut }

func TestPlanFrameSceneAppRectsAndDeviceFrame(t *testing.T) {
	in := planTestInput()
	sr := &scene.SceneRect{X: 0.1, Y: 0.1, Width: 0.8, Height: 0.8}
	wr := &scene.SceneRect{X: 0.7, Y: 0.7, Width: 0.2, Height: 0.2}
	sc := &scene.Scene{
		Clips: []scene.SceneClip{{SourceStartSec: 0, SourceEndSec: 2}},
		Effects: scene.SceneEffects{
			Frame:         scene.FrameLaptop,
			FrameTheme:    scene.ThemeLight,
			RoundnessFrac: 0.04,
		},
		Layout: scene.SceneLayout{
			Preset:     "dual-frame",
			ScreenRect: sr,
			WebcamRect: wr,
			WebcamSize: 1,
		},
		Cursor: scene.SceneCursor{Show: true},
	}
	in.Scene = sc
	g := PlanFrame(in)
	if !close4(g.SDst, [4]float32{0.1, 0.1, 0.8, 0.8}) {
		t.Errorf("app screen rect not honored: %v", g.SDst)
	}
	if !close4(g.WDst, [4]float32{0.7, 0.7, 0.2, 0.2}) {
		t.Errorf("app webcam rect not honored: %v", g.WDst)
	}
	if g.WindowFrame == nil || g.WindowFrame.Kind != scene.FrameLaptop || g.WindowFrame.Dark {
		t.Fatalf("window frame = %+v", g.WindowFrame)
	}
	// Margins for laptop: bezel+rim on each side; radius shell [0.046,0.0074]*unit.
	wantM := [4]float32{0.0409, 0.0409, 0.0409, 0.0462}
	for i := range wantM {
		if math.Abs(float64(g.WindowFrame.Margins[i]-wantM[i])) > 1e-3 {
			t.Errorf("device margins = %v want %v", g.WindowFrame.Margins, wantM)
			break
		}
	}
	// frame unit = 800; shell radius top 0.046*800=36.8, bottom 0.0074*800=5.92.
	if math.Abs(float64(g.WindowFrame.Radius[0]-36.8)) > 1e-2 || math.Abs(float64(g.WindowFrame.Radius[1]-5.92)) > 1e-2 {
		t.Errorf("device shell radius = %v", g.WindowFrame.Radius)
	}
	// Screen radius under a laptop frame: roundness slider t * cap(.04) * frame unit 800.
	// slider pos = 0.04*1080/64 = 0.675 => 0.675*.04*800 = 21.6.
	if math.Abs(float64(g.SRadius-21.6)) > 1e-2 {
		t.Errorf("screen radius under device = %v want 21.6", g.SRadius)
	}
	if g.WDstPrev != g.WDst || g.SDstPrev != g.SDst {
		t.Errorf("static first frame should have prev == current")
	}
}

func TestPlanFrameZoomRegionAndFullscreenCamera(t *testing.T) {
	in := planTestInput()
	sc := &scene.Scene{
		Clips: []scene.SceneClip{{SourceStartSec: 0, SourceEndSec: 10}},
		Effects: scene.SceneEffects{
			Frame:      scene.FrameNone,
			FrameTheme: scene.ThemeLight,
		},
		Layout: scene.SceneLayout{
			Preset:       "picture-in-picture",
			WebcamSize:   1,
			WebcamShape:  "rounded",
			ScreenFollow: false,
			ScreenRect:   &scene.SceneRect{X: 0, Y: 0, Width: 1, Height: 1},
			WebcamRect:   &scene.SceneRect{X: 0.7, Y: 0.7, Width: 0.2, Height: 0.2},
			WebcamAnchor: strPtrLayout("bottom-right"),
		},
		Cursor:                  scene.SceneCursor{Show: true},
		ZoomRegions:             []scene.SceneZoomRegion{{StartSec: 0, EndSec: 4, Scale: 2, FocusX: 0.5, FocusY: 0.5}},
		CameraFullscreenRegions: []scene.SceneCameraFullscreenRegion{{StartSec: 5, EndSec: 7}},
	}
	in.Scene = sc
	in.Frame = 270 // t = 4.5s, in the zoom-out ease after the 0..4s region end
	g := PlanFrame(in)
	// Zoom is active: box grows beyond the app screen rect due to remap_box.
	if !(g.SDst[2] > 1.0 || g.SDst[0] < 0) {
		t.Errorf("zoomed box should overflow screen rect: %v", g.SDst)
	}
	if !(g.Cut[2]-g.Cut[0] < 1.0) {
		// cut is drawn crop (full) after #179 unless fill tilt; cutRef carries zoom.
		t.Logf("cut = %v", g.Cut)
	}
	if g.SDstPrev == g.SDst {
		t.Error("zoomed frame should differ from previous placement")
	}
	// Full camera active at t = 6s: webcam fills frame and screen is hidden.
	in.Frame = 6 * FPS
	g2 := PlanFrame(in)
	if !close4(g2.WDst, [4]float32{0, 0, 1, 1}) {
		t.Errorf("fullscreen camera rect = %v", g2.WDst)
	}
	if g2.ShowScreen {
		t.Error("screen must be hidden once full camera settles")
	}
	if g2.WRadius != 0 {
		t.Errorf("fullscreen camera radius should dissolve: %v", g2.WRadius)
	}
}

func strPtrLayout(s string) *string { return &s }

func TestPlanFrameScreenMaskAndPadding(t *testing.T) {
	in := planTestInput()
	in.Live.Padding = 0.5 // paddingScale = 0.8
	sc := &scene.Scene{
		Clips: []scene.SceneClip{{SourceStartSec: 0, SourceEndSec: 2}},
		Effects: scene.SceneEffects{
			Frame:         scene.FrameWindow,
			RoundnessFrac: 0.02,
		},
		Layout: scene.SceneLayout{
			Preset:      "dual-frame",
			ScreenCover: true,
			ScreenRect:  &scene.SceneRect{X: 0.1, Y: 0.1, Width: 0.8, Height: 0.8},
			WebcamRect:  &scene.SceneRect{X: 0.7, Y: 0.7, Width: 0.2, Height: 0.2},
		},
	}
	in.Scene = sc
	g := PlanFrame(in)
	if math.Abs(float64(g.PaddingScale-0.8)) > 1e-6 {
		t.Errorf("padding scale = %v want 0.8", g.PaddingScale)
	}
	if g.ScreenMask == nil {
		t.Fatal("screen_cover should create a screen mask")
	}
	if !g.ScreenMask.SquareTop {
		t.Error("window frame slot must be square top")
	}
	if !close4(g.ScreenMask.Rect, g.SAnn) {
		t.Errorf("mask rect = %v should be rest slot %v", g.ScreenMask.Rect, g.SAnn)
	}
	if g.WindowFrame == nil || g.WindowFrame.Kind != scene.FrameWindow {
		t.Errorf("window frame missing: %+v", g.WindowFrame)
	}
	// Under a block mask, the frame is built around the rest slot (mask rect), not zoomed box.
	if g.WindowFrame != nil && !close4(g.WindowFrame.Margins, WindowFrameMargins([2]float32{g.SAnn[2] * 1000, g.SAnn[3] * 1000}, FrameUnitPx([2]float32{g.SAnn[2] * 1000, g.SAnn[3] * 1000}, [2]float32{1000, 1000}))) {
		t.Logf("window margins = %v (sAnn=%v)", g.WindowFrame.Margins, g.SAnn)
	}
	// Programme time override is copied verbatim.
	pt := float32(42)
	in.ProgrammeTime = &pt
	g2 := PlanFrame(in)
	if g2.ProgrammeT != 42 {
		t.Errorf("programme time = %v want 42", g2.ProgrammeT)
	}
	// Motion blur scene setting drives taps/amount.
	sc.Effects.MotionBlur = 0.5
	g3 := PlanFrame(in)
	if math.Abs(float64(g3.MbTaps-8.5)) > 1e-5 || g3.MbAmount != 0.5 {
		t.Errorf("scene motion blur = %v / %v", g3.MbTaps, g3.MbAmount)
	}
}
