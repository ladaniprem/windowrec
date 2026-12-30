package shaderfx

import (
	"math"
	"strings"
	"testing"

	"windowrec.local/compositor/framegeometry"
	"windowrec.local/compositor/scene"
)

func TestModuleSourceAndParams(t *testing.T) {
	params := []scene.ShaderParamDecl{{Name: "strength", Type: scene.ParamNumber}, {Name: "tint", Type: scene.ParamColor}}
	user := "fn effect(uv: vec2<f32>) -> vec4<f32> { return frame(uv); }\n"
	src := ModuleSource(user, params, false)
	if !strings.HasPrefix(src, user+"\nstruct FxParams {\n") {
		t.Errorf("user code must come first with its line numbers:\n%.120s", src)
	}
	if !strings.Contains(src, "    strength: f32,\n") || !strings.Contains(src, "    tint: vec4<f32>,\n") {
		t.Errorf("FxParams fields missing:\n%s", src[:300])
	}
	if !strings.Contains(src, "struct FxContext") || !strings.Contains(src, "fn fx_fs") {
		t.Error("v1 prelude missing")
	}
	if strings.Contains(src, "fx_image") || strings.Contains(src, "fn image(") {
		t.Error("image prelude must be omitted when the effect has no image")
	}
	withImage := ModuleSource(user, params, true)
	if !strings.Contains(withImage, "fx_image") || !strings.Contains(withImage, "fn image(") {
		t.Error("image prelude missing for an effect with an image")
	}
	if !strings.Contains(withImage, PreludeImage) || !strings.Contains(withImage, PreludeV1) {
		t.Error("module must contain both exact preludes")
	}
	// No params: the struct still has the unused field WGSL requires.
	empty := ModuleSource(user, nil, false)
	if !strings.Contains(empty, "struct FxParams {\n    unused: f32,\n};") {
		t.Error("empty params struct must declare unused")
	}
}

func TestCheckParams(t *testing.T) {
	ok := []scene.ShaderParamDecl{
		{Name: "strength", Type: scene.ParamNumber},
		{Name: "a", Type: scene.ParamNumber},
		{Name: "tint_2", Type: scene.ParamColor},
	}
	if err := CheckParams(ok); err != nil {
		t.Errorf("valid params refused: %v", err)
	}
	if err := CheckParams(nil); err != nil {
		t.Errorf("empty params refused: %v", err)
	}
	bad := []scene.ShaderParamDecl{
		{Name: "Strength"},
		{Name: "2x"},
		{Name: "unused"},
		{Name: "a-b"},
		{Name: ""},
		{Name: strings.Repeat("a", 33)},
		{Name: "é"},
	}
	for _, p := range bad {
		if err := CheckParams([]scene.ShaderParamDecl{p}); err == nil {
			t.Errorf("parameter %q must be refused", p.Name)
		}
	}
	if err := CheckParams([]scene.ShaderParamDecl{{Name: "a"}, {Name: "a", Type: scene.ParamColor}}); err == nil {
		t.Error("duplicate parameter must be refused")
	}
	if err := CheckParams([]scene.ShaderParamDecl{{Name: strings.Repeat("a", 32)}}); err != nil {
		t.Errorf("32-char name must be accepted: %v", err)
	}
}

func TestFootageCopyPx(t *testing.T) {
	cases := []struct {
		cut  [4]float32
		tex  [2]float32
		w, h uint32
	}{
		{[4]float32{0, 0, 1, 1}, [2]float32{3840, 2160}, 3840, 2160},
		{[4]float32{0.25, 0.5, 0.75, 1}, [2]float32{1920, 1088}, 960, 544},
		{[4]float32{0, 0, 1, 1}, [2]float32{7680, 4320}, 4096, 4096},
		{[4]float32{0.5, 0.5, 0.5, 0.5}, [2]float32{1920, 1080}, 1, 1},
	}
	for _, c := range cases {
		w, h := FootageCopyPx(c.cut, c.tex)
		if w != c.w || h != c.h {
			t.Errorf("cut %v tex %v -> (%d,%d), want (%d,%d)", c.cut, c.tex, w, h, c.w, c.h)
		}
	}
}

func TestRegionProgress(t *testing.T) {
	e := scene.SceneShaderEffect{StartSec: 1, EndSec: 3}
	got := Region(e, 2, 99)
	if got != ([4]float32{0.5, 2, 1, 0}) {
		t.Errorf("source region = %v", got)
	}
	if got := Region(e, 0, 99); got[0] != 0 || got[2] != 0 {
		t.Errorf("clamped zero region = %v", got)
	}
	if got := Region(e, 4, 99); got[0] != 1 || got[2] != 3 {
		t.Errorf("past-end region = %v", got)
	}
	ps, pe := 10.0, 20.0
	e.ProgrammeStartSec, e.ProgrammeEndSec = &ps, &pe
	got = Region(e, 1, 15)
	if got != ([4]float32{0.5, 10, 5, 0}) {
		t.Errorf("programme region = %v", got)
	}
	// Missing one of the two programme bounds falls back to source time.
	e.ProgrammeEndSec = nil
	if got := Region(e, 2, 15); got[1] != 2 || got[2] != 1 {
		t.Errorf("partial programme bounds = %v", got)
	}
}

func TestFxContextAndWithImage(t *testing.T) {
	e := scene.SceneShaderEffect{StartSec: 0, EndSec: 4}
	cursor := [2]float32{0.4, 0.5}
	fq := framegeometry.FootageQuad{
		Corners:    [4][2]float32{{0.1, 0.2}, {0.9, 0.2}, {0.9, 0.8}, {0.1, 0.8}},
		Projective: true,
	}
	inputs := FxFrameInputs{
		Cursor: &cursor,
		Clicks: []FxClick{
			{Point: [2]float32{0.25, 0.75}, Age: 0.5},
			{Point: [2]float32{0.5, 0.5}, Age: 1.5},
		},
		Footage:       fq,
		FootageAspect: 1.777,
	}
	ctx := Context(e, 1, 2.5, [2]float32{1920, 1080}, inputs)
	if ctx.Time != 2.5 || math.Abs(float64(ctx.Aspect)-16.0/9.0) > 1e-5 {
		t.Errorf("time/aspect = %v/%v", ctx.Time, ctx.Aspect)
	}
	if ctx.Region != ([4]float32{0.25, 4, 1, 0}) {
		t.Errorf("ctx region = %v", ctx.Region)
	}
	if ctx.Cursor != ([4]float32{0.4, 0.5, 1, 0}) {
		t.Errorf("cursor = %v", ctx.Cursor)
	}
	if ctx.Clicks[0] != ([4]float32{0.25, 0.75, 0.5, 1}) || ctx.Clicks[1] != ([4]float32{0.5, 0.5, 1.5, 1}) || ctx.Clicks[2] != ([4]float32{}) {
		t.Errorf("clicks = %v", ctx.Clicks)
	}
	if !close4F(ctx.Footage, [4]float32{0.1, 0.2, 0.8, 0.6}) {
		t.Errorf("footage bounds = %v", ctx.Footage)
	}
	if ctx.FootageCorners[0] != ([4]float32{0.1, 0.2, 0.9, 0.2}) || ctx.FootageCorners[1] != ([4]float32{0.9, 0.8, 0.1, 0.8}) {
		t.Errorf("footage corners = %v", ctx.FootageCorners)
	}
	if ctx.FootageAspect != 1.777 || ctx.FootageWarp != 1 || ctx.Camera != ([4]float32{}) || ctx.Image != ([4]float32{}) {
		t.Errorf("footage/camera/image fields = %+v", ctx)
	}
	// Nil cursor, empty clicks, bilinear quad and camera override.
	cam := [4]float32{0.1, 0.2, 0.3, 0.4}
	ctx2 := Context(e, 0, 0, [2]float32{1920, 0}, FxFrameInputs{Footage: framegeometry.FootageQuad{}, Camera: &cam})
	if ctx2.Cursor != ([4]float32{}) || ctx2.Clicks[0] != ([4]float32{}) || ctx2.FootageWarp != 0 || ctx2.Camera != cam {
		t.Errorf("empty inputs context = %+v", ctx2)
	}
	if ctx2.Aspect != 1920 {
		t.Errorf("height 0 aspect = %v, want resolution width", ctx2.Aspect)
	}
	withImg := ctx.WithImage(200, 100)
	if withImg.Image != ([4]float32{200, 100, 2, 1}) || ctx.Image != ([4]float32{}) {
		t.Errorf("with image = %v (original mutated? %v)", withImg.Image, ctx.Image)
	}
	if ctx.WithImage(640, 0).Image != ([4]float32{640, 0, 640, 1}) {
		t.Errorf("height 0 image = %v", ctx.WithImage(640, 0).Image)
	}
}

func TestTierThresholds(t *testing.T) {
	cases := []struct {
		reads uint64
		tier  Tier
		name  string
	}{
		{0, TierLight, "light"},
		{8, TierLight, "light"},
		{9, TierMedium, "medium"},
		{32, TierMedium, "medium"},
		{33, TierHeavy, "heavy"},
		{128, TierHeavy, "heavy"},
		{129, TierVeryHeavy, "very-heavy"},
	}
	for _, c := range cases {
		if got := TierOf(c.reads); got != c.tier || got.Name() != c.name {
			t.Errorf("%d reads -> %v/%s, want %v/%s", c.reads, got, got.Name(), c.tier, c.name)
		}
	}
}

func close4F(a, b [4]float32) bool {
	for i := range a {
		if math.Abs(float64(a[i]-b[i])) > 1e-5 {
			return false
		}
	}
	return true
}
