package audio

import (
	"math"
	"testing"

	"windowrec.local/compositor/scene"
)

func TestMixClickHitsGuardsAndDecodeHook(t *testing.T) {
	prog := func() PlanarPcm {
		p := make(PlanarPcm, 2)
		for c := range p {
			p[c] = make([]float32, 200)
		}
		return p
	}
	end := 1.0
	hits := []scene.SceneClickHit{{TimeSec: 0, Gain: 1, Release: false}}
	clicks := &scene.SceneClickSound{DownPath: "down.wav", UpPath: "up.wav", Hits: hits}
	// Empty hits/paths/programme: untouched without decoding.
	calls := 0
	decode := func(path string, a, b float64) (PlanarPcm, bool) {
		calls++
		if a != 0 || b != ClickHitWindowSec {
			t.Errorf("decode window = %v..%v want 0..%v", a, b, ClickHitWindowSec)
		}
		if path == "down.wav" {
			return PlanarPcm{{0.25}, {0.25}}, true
		}
		return PlanarPcm{{0.5}, {0.5}}, true
	}
	for name, c := range map[string]*scene.SceneClickSound{
		"no hits": {DownPath: "down.wav", UpPath: "up.wav"},
		"no down": {UpPath: "up.wav", Hits: hits},
		"no up":   {DownPath: "down.wav", Hits: hits},
		"nil":     nil,
	} {
		calls = 0
		if got := MixClickHits(prog(), c, decode); calls != 0 {
			t.Errorf("%s: decode calls = %d want 0", name, calls)
		} else if got[0][0] != 0 {
			t.Errorf("%s: programme modified %v", name, got[0][0])
		}
	}
	if got := MixClickHits(PlanarPcm{}, clicks, decode); len(got) != 0 {
		t.Error("empty programme should pass through")
	}
	// Happy path: two decodes + overlay at hit.
	calls = 0
	out := MixClickHits(prog(), clicks, decode)
	if calls != 2 {
		t.Errorf("decode calls = %d want 2", calls)
	}
	if math.Abs(float64(out[0][0]-0.25)) > 1e-6 {
		t.Errorf("down hit sum = %v want .25", out[0][0])
	}
	// Decode failure leaves picture/programme untouched.
	fail := func(string, float64, float64) (PlanarPcm, bool) { return PlanarPcm{}, false }
	if got := MixClickHits(prog(), clicks, fail); got[0][0] != 0 {
		t.Error("failed decode must leave programme untouched")
	}
	// One path empty result also skips overlay.
	halfFail := func(path string, _, _ float64) (PlanarPcm, bool) {
		if path == "up.wav" {
			return PlanarPcm{}, false
		}
		return PlanarPcm{{0.25}, {0.25}}, true
	}
	if got := MixClickHits(prog(), clicks, halfFail); got[0][0] != 0 {
		t.Error("half-failed decode must leave programme untouched")
	}
	_ = end
}
