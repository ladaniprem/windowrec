package audio

import (
	"math"
	"testing"
)

func TestAtempoFactors(t *testing.T) {
	if f, ok := AtempoFactors(1.25); !ok || len(f) != 1 || f[0] != 1.25 {
		t.Errorf("1.25 factors = %v ok=%v", f, ok)
	}
	if f, ok := AtempoFactors(0.5); !ok || len(f) != 1 || f[0] != 0.5 {
		t.Errorf("0.5 factors = %v ok=%v", f, ok)
	}
	f, ok := AtempoFactors(0.2)
	if !ok || len(f) != 3 || f[0] != 0.5 || f[1] != 0.5 || math.Abs(f[2]-0.8) > 1e-12 {
		t.Errorf("0.2 factors = %v ok=%v, want [0.5 0.5 0.8]", f, ok)
	}
	f, ok = AtempoFactors(250)
	if !ok || len(f) != 2 || f[0] != 100 || f[1] != 2.5 {
		t.Errorf("250 factors = %v ok=%v, want [100 2.5]", f, ok)
	}
	for _, speed := range []float64{0.07, 0.3, 1.0, 3.7, 4000} {
		f, ok := AtempoFactors(speed)
		if !ok {
			t.Fatalf("speed %v declined", speed)
		}
		product := 1.0
		for _, v := range f {
			product *= v
		}
		if math.Abs(product-speed) > 1e-9 {
			t.Errorf("product %v want %v", product, speed)
		}
	}
	if f, ok := AtempoFactors(0.1); !ok || len(f) != 4 {
		t.Errorf("0.1 factors len = %d ok=%v want 4", len(f), ok)
	}
	if _, ok := AtempoFactors(1.0 / 48000.0 / 3600.0); ok {
		t.Error("tiny ratio must decline")
	}
	if _, ok := AtempoFactors(math.SmallestNonzeroFloat64); ok {
		t.Error("subnormal must decline")
	}
	if _, ok := AtempoFactors(1e30); ok {
		t.Error("huge ratio must decline")
	}
}

func pitchHz(plane []float32, start int) int {
	window := minInt(OutputSampleRate, len(plane)-start-1)
	count := 0
	for i := start; i < start+window; i++ {
		if plane[i] <= 0 && plane[i+1] > 0 {
			count++
		}
	}
	return count
}

func TestWsolaFallbackStretchesAndKeepsPitch(t *testing.T) {
	pcm := sine(2.0)
	speed := 0.5
	target := int(math.Round(float64(len(pcm[0])) / speed))
	stretcher := NewWsolaTimeStretcher(OutputSampleRate, OutputChannels, speed, target)
	emitted := newPlanarPCMChannels(2)
	for _, chunk := range []PlanarPcm{stretcher.Push(pcm), stretcher.Flush()} {
		for c := 0; c < OutputChannels; c++ {
			emitted[c] = append(emitted[c], chunk[c]...)
		}
	}
	produced := float64(len(emitted[0]))
	if math.Abs(produced-float64(target))/float64(target) >= 0.02 {
		t.Errorf("WSOLA produced %v for target %v", produced, target)
	}
	measured := pitchHz(emitted[0], target/2)
	if math.Abs(float64(measured)-440) > 3 {
		t.Errorf("WSOLA pitch = %d Hz, want 440 ±3", measured)
	}
}

func TestWsolaPassthroughAtUnity(t *testing.T) {
	stretcher := NewWsolaTimeStretcher(OutputSampleRate, 2, 1.0, 0)
	input := PlanarPcm{{1, 2, 3}, {4, 5, 6}}
	out := stretcher.Push(input)
	if len(out[0]) != 3 || out[0][0] != 1 || out[1][2] != 6 {
		t.Errorf("passthrough push altered data: %v", out)
	}
	if flush := stretcher.Flush(); len(flush[0]) != 0 || len(flush[1]) != 0 {
		t.Errorf("passthrough flush must be empty: %v", flush)
	}
	// Missing channels fall back to the first channel.
	stretcher = NewWsolaTimeStretcher(OutputSampleRate, 2, 1.0, 0)
	out = stretcher.Push(PlanarPcm{{7, 8, 9}})
	if len(out) != 2 || out[1][1] != 8 {
		t.Errorf("channel fallback = %v", out)
	}
}

func TestStretchPCMToLengthExactLengths(t *testing.T) {
	for _, speed := range []float64{0.5, 1.25, 2.0, 100.0} {
		pcm := sine(0.5)
		target := int(math.Round(float64(len(pcm[0])) / speed))
		stretched := StretchPCMToLength(pcm, target)
		if len(stretched) != OutputChannels {
			t.Errorf("speed %v: channel count %d", speed, len(stretched))
		}
		for c, plane := range stretched {
			if len(plane) != target {
				t.Errorf("speed %v channel %d: length %d want %d", speed, c, len(plane), target)
			}
		}
	}
	if got := StretchPCMToLength(PlanarPcm{{1, 2, 3}}, 0); len(got) != 2 || len(got[0]) != 0 {
		t.Errorf("target 0 = %v", got)
	}
	if got := StretchPCMToLength(PlanarPcm{{}, {}}, 5); len(got[0]) != 5 || got[0][2] != 0 {
		t.Errorf("silent source = %v", got)
	}
	if got := StretchPCMToLength(PlanarPcm{{1, 2, 3}, {4, 5, 6}}, 3); got[0][2] != 3 || got[1][2] != 6 {
		t.Errorf("near-exact copy = %v", got)
	}
}
