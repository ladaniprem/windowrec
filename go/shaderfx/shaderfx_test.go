package shaderfx

import (
	"encoding/json"
	"math"
	"testing"

	"windowrec.local/compositor/scene"
)

func fptr(v float32) *float32 { return &v }

func TestActiveEffectsAndBounds(t *testing.T) {
	effs := []scene.SceneShaderEffect{
		{StartSec: 0, EndSec: 2, Code: "a"},
		{StartSec: 2, EndSec: 4, Code: "b"},
	}
	active := ActiveEffects(effs, 1.5)
	if len(active) != 1 || active[0].Code != "a" {
		t.Fatalf("active at 1.5 = %+v", active)
	}
	if got := ActiveEffects(effs, 2); len(got) != 1 || got[0].Code != "b" {
		t.Fatalf("end is exclusive, got %+v", got)
	}
	b := Bounds([4][2]float32{{-1, -2}, {3, -1}, {2, 4}, {-2, 1}})
	if b != ([4]float32{-2, -2, 5, 6}) {
		t.Errorf("bounds = %v", b)
	}
}

func TestSampleTrackHoldLinearAndBezier(t *testing.T) {
	scalar := func(v float32) scene.ShaderParamValue { return scene.ShaderParamValue{Scalar: v} }
	track := []scene.ShaderKeyframe{
		{AtSec: 1, Value: scalar(10)},
		{AtSec: 3, Value: scalar(30)},
	}
	if got := SampleTrack(track, 0); len(got) != 1 || got[0] != 10 {
		t.Errorf("before first = %v, want 10", got)
	}
	if got := SampleTrack(track, 2); len(got) != 1 || got[0] != 20 {
		t.Errorf("linear mid = %v, want 20", got)
	}
	if got := SampleTrack(track, 9); len(got) != 1 || got[0] != 30 {
		t.Errorf("after last = %v, want 30", got)
	}
	hold := append([]scene.ShaderKeyframe{}, track...)
	hold[0].Hold = true
	if got := SampleTrack(hold, 2); got[0] != 10 {
		t.Errorf("hold mid = %v, want 10", got)
	}
	bez := append([]scene.ShaderKeyframe{}, track...)
	bez[0].Bezier = &[4]float32{0.16, 1, 0.3, 1}
	if got := SampleTrack(bez, 2); !(got[0] > 20 && got[0] < 30) {
		t.Errorf("ease bezier mid = %v, want between 20 and 30", got)
	}
	// Vector interpolation component-wise.
	vec := []scene.ShaderKeyframe{
		{AtSec: 0, Value: scene.ShaderParamValue{Vector: []float32{0, 10}, IsVector: true}},
		{AtSec: 1, Value: scene.ShaderParamValue{Vector: []float32{2, 20}, IsVector: true}},
	}
	got := SampleTrack(vec, 0.5)
	if len(got) != 2 || got[0] != 1 || got[1] != 15 {
		t.Errorf("vector mid = %v, want [1 15]", got)
	}
	if SampleTrack(nil, 1) != nil {
		t.Error("empty track must be nil")
	}
}

func TestSpringValueEndsAtOne(t *testing.T) {
	for _, bounce := range []float32{0, 0.3, 0.9} {
		if got := springValue(bounce, 0); math.Abs(float64(got)) > 1e-4 {
			t.Errorf("bounce %v start = %v, want 0", bounce, got)
		}
		if got := springValue(bounce, 1); math.Abs(float64(got-1)) > 1e-4 {
			t.Errorf("bounce %v end = %v, want 1", bounce, got)
		}
		if got := springValue(bounce, 0.5); got < -0.5 || got > 2.5 {
			t.Errorf("bounce %v mid = %v out of range", bounce, got)
		}
	}
}

func TestPackParamsAlignmentAndAnimation(t *testing.T) {
	scalar := func(v float32) scene.ShaderParamValue { return scene.ShaderParamValue{Scalar: v} }
	vec4 := scene.ShaderParamValue{Vector: []float32{1, 2, 3, 4}, IsVector: true}
	effect := scene.SceneShaderEffect{
		Params: []scene.ShaderParamDecl{
			{Name: "a", Type: scene.ParamNumber},
			{Name: "c", Type: scene.ParamColor},
			{Name: "p", Type: scene.ParamPoint},
			{Name: "anim", Type: scene.ParamToggle},
		},
		Values: map[string]scene.ShaderParamValue{"a": scalar(5), "c": vec4, "p": {Vector: []float32{7, 8}, IsVector: true}},
		Animate: map[string][]scene.ShaderKeyframe{
			"anim": {{AtSec: 0, Value: scalar(0)}, {AtSec: 2, Value: scalar(1)}},
		},
	}
	// Layout: a at byte 0, c at 16, p at 32, anim at 40 → padded to 48 bytes (12 words).
	words := PackParams(effect, 1)
	if len(words) != 12 {
		t.Fatalf("len = %d words, want 12: %v", len(words), words)
	}
	if words[0] != 5 || words[4] != 1 || words[5] != 2 || words[8] != 7 || words[9] != 8 {
		t.Errorf("words = %v", words)
	}
	if !(words[10] > 0.4 && words[10] < 0.6) {
		t.Errorf("animated param word = %v, want ~0.5", words[10])
	}
	empty := PackParams(scene.SceneShaderEffect{}, 0)
	if len(empty) != 4 {
		t.Errorf("empty effect words = %d, want 4", len(empty))
	}
}

func TestSourceHashEvictionAndParamsSource(t *testing.T) {
	a := scene.SceneShaderEffect{Contract: 1, Code: "fn effect() {}"}
	b := a
	b.Code = "fn other() {}"
	if SourceHash(a) == SourceHash(b) {
		t.Error("different code must hash differently")
	}
	img := "pic.png"
	withImg := a
	withImg.Image = &img
	if SourceHash(withImg) == SourceHash(a) {
		t.Error("image presence must change the hash")
	}
	entries := map[uint64]uint64{0: 10, 1: 5, 2: 20}
	if victim, ok := EvictionVictim(entries, []scene.SceneShaderEffect{a}); !ok || victim != 1 {
		t.Errorf("victim = %v ok=%v, want 1", victim, ok)
	}
	if victim, ok := EvictionVictim(map[uint64]uint64{SourceHash(a): 1}, []scene.SceneShaderEffect{a}); ok {
		t.Errorf("all shown must not evict, got %v", victim)
	}
	emptySrc := ParamsSource(nil)
	if emptySrc != "struct FxParams {\n    unused: f32,\n};\n@group(0) @binding(3) var<uniform> params: FxParams;\n" {
		t.Errorf("empty params source = %q", emptySrc)
	}
	src := ParamsSource([]scene.ShaderParamDecl{{Name: "tint", Type: scene.ParamColor}})
	if src != "struct FxParams {\n    tint: vec4<f32>,\n};\n@group(0) @binding(3) var<uniform> params: FxParams;\n" {
		t.Errorf("params source = %q", src)
	}
}

func TestSceneShaderEffectJSONDefaultsAndValues(t *testing.T) {
	raw := []byte(`{"startSec":0,"endSec":2,"code":"fn effect() {}","params":[{"name":"n","type":"number"}],"values":{"n":1.5,"c":[1,2,3,4]},"animate":{"n":[{"atSec":0,"value":0},{"atSec":1,"value":2,"spring":0.4}]}}`)
	var e scene.SceneShaderEffect
	if err := json.Unmarshal(raw, &e); err != nil {
		t.Fatal(err)
	}
	if e.Contract != 1 || e.Target != scene.TargetImage {
		t.Errorf("defaults wrong: contract=%d target=%q", e.Contract, e.Target)
	}
	if e.Values["n"].Scalar != 1.5 || !e.Values["c"].IsVector || len(e.Values["c"].Vector) != 4 {
		t.Errorf("values = %+v", e.Values)
	}
	if len(e.Animate["n"]) != 2 || e.Animate["n"][1].Spring == nil || *e.Animate["n"][1].Spring != 0.4 {
		t.Errorf("animate = %+v", e.Animate)
	}
	if f := fptr(0); f == nil {
		t.Fatal("unreachable")
	}
}
