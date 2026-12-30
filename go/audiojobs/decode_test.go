package audiojobs

import (
	"errors"
	"math"
	"testing"

	"windowrec.local/compositor/audio"
	"windowrec.local/compositor/exportcontrol"
	"windowrec.local/compositor/regions"
)

func zeroPCM(n int) audio.PlanarPcm {
	return audio.PlanarPcm{make([]float32, n), make([]float32, n)}
}

func TestDecodeAndStretchClipAudioPipeline(t *testing.T) {
	rate := float64(audio.OutputSampleRate)
	// 1s source at 2x with 15 frames @30fps -> 24000 output samples, decode window requested.
	pcm := zeroPCM(audio.OutputSampleRate)
	for i := range pcm[0] {
		pcm[0][i], pcm[1][i] = 0.25, 0.25
	}
	segs := []regions.SpeedSegment{{StartSec: 0, EndSec: 1, Speed: 2, FrameCount: 15}}
	var calls []string
	var gotStart, gotEnd float64
	cfg := ClipAudioConfig{
		Decode: func(path string, start, end float64, c exportcontrol.ExportControl) (audio.PlanarPcm, bool, error) {
			calls = append(calls, "decode")
			gotStart, gotEnd = start, end
			return pcm, true, nil
		},
		Loudness: func(path string, c exportcontrol.ExportControl) (float32, error) {
			calls = append(calls, "loudness")
			return 6, nil
		},
	}
	out, ok := DecodeAndStretchClipAudio(3, "a.wav", 0.1, 1.1, segs, 30, exportcontrol.New(), cfg)
	if !ok {
		t.Fatal("pipeline failed")
	}
	if len(calls) != 2 || calls[0] != "decode" || calls[1] != "loudness" {
		t.Errorf("call order = %v", calls)
	}
	if gotStart != 0.1 || gotEnd != 1.1 {
		t.Errorf("decode window = %v..%v want .1..1.1", gotStart, gotEnd)
	}
	if len(out[0]) != 24000 {
		t.Errorf("stretched length = %d want 24000", len(out[0]))
	}
	want := float32(0.25) * float32(math.Pow(10, 6.0/20.0))
	if math.Abs(float64(out[0][12000]-want)) > 1e-3 {
		t.Errorf("gain applied = %v want %v", out[0][12000], want)
	}
	_ = rate
}

func TestDecodeAndStretchClipAudioSilentAndCancel(t *testing.T) {
	cfg := ClipAudioConfig{
		Decode: func(string, float64, float64, exportcontrol.ExportControl) (audio.PlanarPcm, bool, error) {
			return zeroPCM(10), false, nil
		},
		Loudness: func(string, exportcontrol.ExportControl) (float32, error) { return 0, nil },
	}
	if _, ok := DecodeAndStretchClipAudio(0, "a", 0, 1, nil, 30, exportcontrol.New(), cfg); ok {
		t.Error("no stream must yield silent clip")
	}
	// Pre-cancelled: decode not called.
	decodeCalled := false
	control := exportcontrol.New()
	control.Cancel()
	cfg2 := ClipAudioConfig{
		Decode: func(string, float64, float64, exportcontrol.ExportControl) (audio.PlanarPcm, bool, error) {
			decodeCalled = true
			return zeroPCM(10), true, nil
		},
		Loudness: cfg.Loudness,
	}
	if _, ok := DecodeAndStretchClipAudio(0, "a", 0, 1, nil, 30, control, cfg2); ok || decodeCalled {
		t.Errorf("pre-cancel ok=%v decodeCalled=%v", ok, decodeCalled)
	}
	// Cancellation during decode (returns ErrCancelled) → silent.
	control2 := exportcontrol.New()
	cfg3 := ClipAudioConfig{
		Decode: func(string, float64, float64, exportcontrol.ExportControl) (audio.PlanarPcm, bool, error) {
			control2.Cancel()
			return zeroPCM(10), true, exportcontrol.ErrCancelled
		},
		Loudness: cfg.Loudness,
	}
	if _, ok := DecodeAndStretchClipAudio(0, "a", 0, 1, nil, 30, control2, cfg3); ok {
		t.Error("cancelled decode must be silent")
	}
	// Cancellation after decode before conform/loudness: loudness not called.
	control3 := exportcontrol.New()
	loudCalled := false
	cfg4 := ClipAudioConfig{
		Decode: func(string, float64, float64, exportcontrol.ExportControl) (audio.PlanarPcm, bool, error) {
			control3.Cancel()
			return zeroPCM(audio.OutputSampleRate), true, nil
		},
		Loudness: func(string, exportcontrol.ExportControl) (float32, error) {
			loudCalled = true
			return 0, nil
		},
	}
	if _, ok := DecodeAndStretchClipAudio(0, "a", 0, 1, nil, 30, control3, cfg4); ok || loudCalled {
		t.Errorf("post-decode cancel ok=%v loudCalled=%v", ok, loudCalled)
	}
	// Decode error and loudness error both yield silent.
	cfg5 := ClipAudioConfig{
		Decode: func(string, float64, float64, exportcontrol.ExportControl) (audio.PlanarPcm, bool, error) {
			return nil, false, errors.New("boom")
		},
		Loudness: cfg.Loudness,
	}
	if _, ok := DecodeAndStretchClipAudio(0, "a", 0, 1, nil, 30, exportcontrol.New(), cfg5); ok {
		t.Error("decode error must be silent")
	}
	cfg6 := ClipAudioConfig{
		Decode: func(string, float64, float64, exportcontrol.ExportControl) (audio.PlanarPcm, bool, error) {
			return zeroPCM(48000), true, nil
		},
		Loudness: func(string, exportcontrol.ExportControl) (float32, error) {
			return 0, errors.New("measure failed")
		},
	}
	if _, ok := DecodeAndStretchClipAudio(0, "a", 0, 1, nil, 30, exportcontrol.New(), cfg6); ok {
		t.Error("loudness failure must be silent")
	}
	// Missing hooks also yield silent, no panic.
	if _, ok := DecodeAndStretchClipAudio(0, "a", 0, 1, nil, 30, exportcontrol.New(), ClipAudioConfig{}); ok {
		t.Error("nil decode hook must be silent")
	}
	cfg7 := ClipAudioConfig{Decode: func(string, float64, float64, exportcontrol.ExportControl) (audio.PlanarPcm, bool, error) {
		return zeroPCM(48000), true, nil
	}}
	if _, ok := DecodeAndStretchClipAudio(0, "a", 0, 1, nil, 30, exportcontrol.New(), cfg7); ok {
		t.Error("nil loudness hook must be silent")
	}
}
