package audio

import (
	"math"
	"testing"

	"windowrec.local/compositor/scene"
)

func TestTrimDecodedWindow(t *testing.T) {
	pcm := PlanarPcm{{0, 1, 2, 3, 4}, {0, 10, 20, 30, 40}}
	if !TrimDecodedWindow(&pcm, 1, 3) {
		t.Fatal("trim failed")
	}
	if len(pcm[0]) != 3 || pcm[0][0] != 1 || pcm[0][2] != 3 || pcm[1][0] != 10 || pcm[1][2] != 30 {
		t.Errorf("trimmed = %v", pcm)
	}
	pcm2 := PlanarPcm{{1, 2}, {1, 2}}
	if TrimDecodedWindow(&pcm2, 1, 2) {
		t.Error("short channel must fail trim")
	}
	// start 0 keeps data in place.
	pcm3 := PlanarPcm{{1, 2, 3}, {4, 5, 6}}
	if !TrimDecodedWindow(&pcm3, 0, 2) || len(pcm3[0]) != 2 || pcm3[0][1] != 2 || pcm3[1][1] != 5 {
		t.Errorf("zero-start trim = %v", pcm3)
	}
}

func TestExternalTrackWindowAndGain(t *testing.T) {
	end := 3.0
	tr := scene.SceneAudioTrack{StartSec: 0.5, GainDB: 100, TrimStartSec: 0.2, TrimEndSec: &end, FadeInSec: 0.1, FadeOutSec: 0.2, Kind: scene.TrackMusic}
	// 2s programme at 48k; offset .5s => 24000; remaining 1.5s => trimEnd=min(3,.2+1.5=1.7)=1.7;
	// fullLen=(3-.2)*48000=134400.
	offset, ts, te, fullLen, ok := ExternalTrackWindow(96000, tr)
	if !ok || offset != 24000 || ts != 0.2 || math.Abs(te-1.7) > 1e-9 || fullLen != 134400 {
		t.Errorf("window = %d %v %v %d ok=%v", offset, ts, te, fullLen, ok)
	}
	// Starts past the end: rejected before decoding.
	if _, _, _, _, ok := ExternalTrackWindow(48000, scene.SceneAudioTrack{StartSec: 1, TrimStartSec: 0, TrimEndSec: &end}); ok {
		t.Error("offset past programme must fail")
	}
	// Missing concrete trim end: rejected.
	if _, _, _, _, ok := ExternalTrackWindow(48000, scene.SceneAudioTrack{TrimStartSec: 0}); ok {
		t.Error("nil trimEnd must fail")
	}
	// Empty window: rejected.
	zero := 0.5
	if _, _, _, _, ok := ExternalTrackWindow(48000, scene.SceneAudioTrack{TrimStartSec: 0.5, TrimEndSec: &zero}); ok {
		t.Error("empty trim window must fail")
	}
	// Gain clamps +12 dB and normalisation is added; -60 dB floor.
	if g := ExternalTrackGain(tr, 0); math.Abs(float64(g-3.9810717)) > 1e-4 {
		t.Errorf("gain +12 = %v want 3.981", g)
	}
	quiet := tr
	quiet.GainDB = -99
	if g := ExternalTrackGain(quiet, 0); math.Abs(float64(g-0.001)) > 1e-6 {
		t.Errorf("gain -60 dB = %v want .001", g)
	}
	if g := ExternalTrackGain(tr, -6); math.Abs(float64(g-1.99526)) > 1e-4 {
		t.Errorf("gain +12-6 = %v want ~1.995", g)
	}
}

func TestMixExternalTracksOrderDuckAndCallbacks(t *testing.T) {
	const sr = OutputSampleRate
	// 1s programme, 1000-valued base so output differences are visible.
	programme := PlanarPcm{make([]float32, sr/2), make([]float32, sr/2)}
	for i := range programme[0] {
		programme[0][i], programme[1][i] = 0.1, 0.1
	}
	end := 0.25
	voice := scene.SceneAudioTrack{Path: "voice.wav", StartSec: 0, TrimStartSec: 0, TrimEndSec: &end, GainDB: 0, Kind: scene.TrackVoiceover}
	music := scene.SceneAudioTrack{Path: "music.wav", StartSec: 0, TrimStartSec: 0, TrimEndSec: &end, GainDB: 0, Kind: scene.TrackMusic}
	var decodeOrder []string
	decode := func(path string, start, end float64) (PlanarPcm, bool) {
		decodeOrder = append(decodeOrder, path)
		n := int(math.Round((end - start) * sr))
		if n <= 0 {
			return PlanarPcm{}, false
		}
		plane := make([]float32, n)
		val := float32(0.2)
		if path == "music.wav" {
			val = 0.3
		}
		for i := range plane {
			plane[i] = val
		}
		return PlanarPcm{plane, append([]float32{}, plane...)}, true
	}
	loudCalls := 0
	loud := func(path string) float32 {
		loudCalls++
		return 6 // +6 dB normalisation for voice
	}
	out := MixExternalTracks(programme, []scene.SceneAudioTrack{music, voice}, decode, loud)
	if len(decodeOrder) != 2 || decodeOrder[0] != "voice.wav" || decodeOrder[1] != "music.wav" {
		t.Errorf("decode order = %v (voice must go first)", decodeOrder)
	}
	if loudCalls != 1 {
		t.Errorf("loudness called %d times want 1 (voice only)", loudCalls)
	}
	if len(out[0]) != len(programme[0]) {
		t.Errorf("programme length changed: %d", len(out[0]))
	}
	// Voice: .2 * 10^(6/20) = .2 * 1.99526 = .39905 added onto .1.
	firstVoice := float32(0.1 + 0.2*float32(math.Pow(10, 6.0/20.0)))
	// Music is ducked under the programme (which now contains voice), so it adds less
	// than the raw .3 and the sample sits between the voice-only level and voice+.3.
	if out[0][0] < firstVoice || out[0][0] >= firstVoice+0.3-1e-5 {
		t.Errorf("voice+ducked music sample 0 = %v, voice level %v", out[0][0], firstVoice)
	}
	// Voice alone matches the voice-only expectation.
	baseVoice := PlanarPcm{make([]float32, sr/2), make([]float32, sr/2)}
	for i := range baseVoice[0] {
		baseVoice[0][i], baseVoice[1][i] = 0.1, 0.1
	}
	voiceOnly := MixExternalTracks(baseVoice, []scene.SceneAudioTrack{voice}, decode, loud)
	if math.Abs(float64(voiceOnly[0][0]-firstVoice)) > 1e-4 {
		t.Errorf("voice-only sample 0 = %v want %v", voiceOnly[0][0], firstVoice)
	}
	// Empty programme passes through untouched.
	empty := PlanarPcm{}
	if got := MixExternalTracks(empty, []scene.SceneAudioTrack{voice}, decode, nil); len(got) != 0 {
		t.Error("empty programme must pass through")
	}
	// No tracks: unchanged.
	base := PlanarPcm{{0.5, 0.5}, {0.5, 0.5}}
	if got := MixExternalTracks(base, nil, decode, nil); got[0][0] != 0.5 {
		t.Error("no tracks must leave programme unchanged")
	}
	// Decode failure skips the track.
	failDecode := func(string, float64, float64) (PlanarPcm, bool) { return PlanarPcm{}, false }
	base2 := PlanarPcm{{0.5, 0.5}, {0.5, 0.5}}
	if got := MixExternalTracks(base2, []scene.SceneAudioTrack{music}, failDecode, nil); got[0][0] != 0.5 {
		t.Error("failed decode must skip track")
	}
}
