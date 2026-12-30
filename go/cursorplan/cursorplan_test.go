package cursorplan

import (
	"math"
	"testing"

	"windowrec.local/compositor/config"
	"windowrec.local/compositor/cursor"
	"windowrec.local/compositor/framegeometry"
	"windowrec.local/compositor/scene"
)

func baseInput() *framegeometry.CursorPlanInput {
	live := framegeometry.DefaultLiveParams()
	return &framegeometry.CursorPlanInput{
		RenderPx: [2]float32{1000, 1000},
		UMax:     1,
		VMax:     1,
		Cfg:      &config.Cfg{Cursor: true},
		Live:     live,
		T:        1,
	}
}

func baseGeometry() *framegeometry.FrameGeometry {
	return &framegeometry.FrameGeometry{
		ShowScreen:   true,
		SDst:         [4]float32{0.1, 0.1, 0.8, 0.8},
		SDstPrev:     [4]float32{0.1, 0.1, 0.8, 0.8},
		Cut:          [4]float32{0, 0, 1, 1},
		ScreenUnitPx: 100,
		PaddingScale: 1,
		ScreenUVMax:  [2]float32{1, 1},
	}
}

func TestPlanCursorHiddenCases(t *testing.T) {
	g := baseGeometry()
	in := baseInput()
	track := cursor.New([]cursor.Sample{{T: 0, X: 0.5, Y: 0.5}, {T: 2, X: 0.5, Y: 0.5}}, nil, nil)
	in.Track = track
	sc := &scene.Scene{Cursor: scene.SceneCursor{Show: true}}
	in.Scene = sc
	if PlanCursor(g, in) == nil {
		t.Fatal("visible cursor should plan")
	}
	g.ShowScreen = false
	if PlanCursor(g, in) != nil {
		t.Error("hidden screen must yield no cursor plan")
	}
	g.ShowScreen = true
	hidden := cursor.NewWithVisibility(
		[]cursor.Sample{{T: 0, X: 0.5, Y: 0.5}, {T: 2, X: 0.5, Y: 0.5}}, nil, nil,
		[]cursor.Visibility{{T: 0, Visible: false}},
	)
	in.Track = hidden
	if PlanCursor(g, in) != nil {
		t.Error("invisible track must yield no plan")
	}
	in.Track = track
	sc.Cursor.Show = false
	if PlanCursor(g, in) != nil {
		t.Error("cursor.show false must yield no plan")
	}
}

func TestPlanCursorUprightSizeClipAndMask(t *testing.T) {
	g := baseGeometry()
	in := baseInput()
	track := cursor.New(
		[]cursor.Sample{{T: 0, X: 0.5, Y: 0.5}, {T: 2, X: 0.5, Y: 0.5}}, nil,
		[]cursor.TypeChange{{T: 0, Type: "arrow"}},
	)
	in.Track = track
	sc := &scene.Scene{Cursor: scene.SceneCursor{Show: true, Size: 1, ClickBounce: 1, ClipToBounds: false}}
	in.Scene = sc
	plan := PlanCursor(g, in)
	if plan == nil {
		t.Fatal("plan failed")
	}
	if plan.Placement.Tilted || plan.Placement.Center != ([2]float32{0.5, 0.5}) {
		t.Errorf("placement = %+v", plan.Placement)
	}
	wantSize := float32(framegeometry.CursorBaseSizeFrac * 100)
	if math.Abs(float64(plan.SizePx-wantSize)) > 1e-4 {
		t.Errorf("size = %v want %v", plan.SizePx, wantSize)
	}
	if plan.Taps != 1 || plan.PrevPlacement.UprightCenter() != plan.Placement.UprightCenter() {
		t.Errorf("taps/prev = %v %v", plan.Taps, plan.PrevPlacement.UprightCenter())
	}
	if plan.Clip != ([4]float32{-1, -1, 3, 3}) {
		t.Errorf("default clip = %v", plan.Clip)
	}
	if plan.Alpha != 1 || plan.Model != nil || plan.Glass || len(plan.Impacts) != 0 {
		t.Errorf("plan flags = %+v", plan)
	}
	if plan.CursorType == nil || *plan.CursorType != "arrow" {
		t.Errorf("cursor type = %v", plan.CursorType)
	}
	// Clip-to-canvas uses sDst, then intersects the block-layout slot mask.
	sc.Cursor.ClipToBounds = true
	plan = PlanCursor(g, in)
	if plan.Clip != g.SDst {
		t.Errorf("clip to bounds = %v want %v", plan.Clip, g.SDst)
	}
	g.ScreenMask = &framegeometry.ScreenMask{Rect: [4]float32{0.3, 0.3, 0.4, 0.4}}
	plan = PlanCursor(g, in)
	wantClip := [4]float32{0.3, 0.3, 0.4, 0.4}
	for i := range wantClip {
		if math.Abs(float64(plan.Clip[i]-wantClip[i])) > 1e-4 {
			t.Errorf("masked clip = %v want %v", plan.Clip, wantClip)
			break
		}
	}
}

func TestPlanCursorMotionBlurTaps(t *testing.T) {
	g := baseGeometry()
	in := baseInput()
	track := cursor.New(
		[]cursor.Sample{{T: 0, X: 0.4, Y: 0.5}, {T: 1, X: 0.6, Y: 0.5}}, nil, nil,
	)
	in.Track = track
	in.Scene = &scene.Scene{Cursor: scene.SceneCursor{Show: true, Size: 1, ClickBounce: 1, MotionBlur: 0.5}}
	in.Live.CursorMotionBlur = 0.5
	plan := PlanCursor(g, in)
	if plan == nil {
		t.Fatal("motion-blur plan failed")
	}
	// Moving 0.2 normalized x over 1s: in blur01/FPS = 0.5/60 s it moves ~1.67 px > 1 px,
	// so the plan uses 2 taps and a different previous placement.
	if plan.Taps != 2 {
		t.Errorf("taps = %d want 2", plan.Taps)
	}
	if plan.PrevPlacement.UprightCenter() == plan.Placement.UprightCenter() {
		t.Errorf("prev placement should lag behind: %v", plan.PrevPlacement.UprightCenter())
	}
	// No scene: cfg MblurN controls taps.
	in.Scene = nil
	in.Cfg = &config.Cfg{Cursor: true, MblurN: 4}
	plan2 := PlanCursor(g, in)
	if plan2.Taps != 4 {
		t.Errorf("cfg mblur taps = %d want 4", plan2.Taps)
	}
	// Blur near zero goes back to a single tap.
	in.Scene = &scene.Scene{Cursor: scene.SceneCursor{Show: true, Size: 1, ClickBounce: 1, MotionBlur: 0}}
	in.Live.CursorMotionBlur = 0
	plan3 := PlanCursor(g, in)
	if plan3.Taps != 1 || plan3.PrevPlacement.UprightCenter() != plan3.Placement.UprightCenter() {
		t.Errorf("zero blur taps = %d", plan3.Taps)
	}
}

func TestPlanCursorModel3DImpactsAndGlass(t *testing.T) {
	g := baseGeometry()
	in := baseInput()
	live := framegeometry.DefaultLiveParams()
	live.CursorModel3d = true
	in.Live = live
	track := cursor.New(
		[]cursor.Sample{{T: 0, X: 0.3, Y: 0.5}, {T: 1, X: 0.5, Y: 0.5}},
		[]float32{0.5},
		[]cursor.TypeChange{{T: 0, Type: "arrow"}},
	)
	in.Track = track
	in.T = 0.55 // click at 0.5, impact age 0.05 (delay 0.0495, duration 0.4)
	sculptName := "prism-glow/arrow"
	sc := &scene.Scene{Cursor: scene.SceneCursor{
		Show: true, Size: 1, ClickBounce: 1,
		CursorSprites: map[string]scene.SceneCursorSprite{
			"arrow": {HotspotX: 0.1, HotspotY: 0.1, Sculpt: &sculptName},
		},
	}}
	in.Scene = sc
	plan := PlanCursor(g, in)
	if plan == nil {
		t.Fatal("model3d plan failed")
	}
	if !plan.Placement.Tilted {
		t.Error("model3d placement must be tilted (identity plane when upright)")
	}
	if plan.Model == nil || !plan.Glass {
		t.Errorf("model/glass = %v / %v", plan.Model, plan.Glass)
	}
	if plan.Taps != 1 {
		t.Errorf("no motion blur model taps = %d", plan.Taps)
	}
	if len(plan.Impacts) != 1 {
		t.Fatalf("impacts = %d want 1", len(plan.Impacts))
	}
	cb := plan.Impacts[0]
	if cb.Mode != 16 || cb.Color[3] != plan.Alpha {
		t.Errorf("impact cb = %+v", cb)
	}
	// CPU backend collapses modelled trail to head only.
	live.CursorMotionBlur = 0.5
	in.Live = live
	planMB := PlanCursor(g, in)
	if planMB.Model == nil {
		t.Fatal("model blur plan failed")
	}
	b := planMB.ForBackend(true)
	if b.Taps != 1 || b.PrevPlacement.UprightCenter() != b.Placement.UprightCenter() {
		t.Errorf("for_backend cpu should force single head tap")
	}

	// Non-model glass sprite resolves via its Glass name.
	live.CursorModel3d = false
	in.Live = live
	glassName := "glass-lens/arrow"
	sc.Cursor.CursorSprites = map[string]scene.SceneCursorSprite{
		"arrow": {HotspotX: 0.1, HotspotY: 0.1, Glass: &glassName},
	}
	planGlass := PlanCursor(g, in)
	if planGlass == nil || planGlass.Model != nil || !planGlass.Glass {
		t.Errorf("flat glass plan = %+v", planGlass)
	}
	if planGlass.Placement.Tilted {
		t.Error("flat glass cursor stays upright")
	}
	unknown := "not-a-model"
	sc.Cursor.CursorSprites["arrow"] = scene.SceneCursorSprite{HotspotX: 0.1, HotspotY: 0.1, Glass: &unknown}
	if p := PlanCursor(g, in); p == nil || p.Glass {
		t.Errorf("unknown glass must not set glass: %+v", p)
	}
}
