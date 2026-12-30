package audio

import (
	"math"
	"testing"

	"windowrec.local/compositor/regions"
	"windowrec.local/compositor/scene"
)

func TestMixAlignedTracksAtOffsetsAndFullScale(t *testing.T) {
	rate := float64(OutputSampleRate)
	track := func(origin float64, samples ...float32) AlignedTrack {
		plane := append([]float32{}, samples...)
		return AlignedTrack{OriginSec: origin, PCM: PlanarPcm{plane, append([]float32{}, plane...)}}
	}
	// Track origin 1.0s, target starts at 0.5s: skip 0.5s (24000 samples).
	big := make([]float32, OutputSampleRate+1)
	for i := range big {
		big[i] = 0.5
	}
	big[24000] = 0.25
	mixed := MixAlignedTracks([]AlignedTrack{track(0.0, big...)}, 0.5, 1000)
	if len(mixed) != 2 || len(mixed[0]) != 1000 {
		t.Fatalf("shape = %v,%v", len(mixed), len(mixed[0]))
	}
	if mixed[0][0] != 0.25 || mixed[0][999] != 0.5 {
		t.Errorf("trimmed track should skip prefetch, got %v/%v", mixed[0][0], mixed[0][999])
	}
	// Track starting slightly later in the target is zero-padded at the front.
	lateStart := 1.0 - 3/rate
	late := MixAlignedTracks([]AlignedTrack{track(1.0, 1, 1, 1)}, lateStart, 5)
	if late[0][0] != 0 || late[0][2] != 0 || late[0][3] != 1 || late[0][4] != 1 {
		t.Errorf("late track = %v", late[0])
	}
	// Early decoded track has its leading prefetch trimmed.
	early := MixAlignedTracks([]AlignedTrack{track(0.5, 0.2, 0.2, 0.2, 0.2)}, 1.0, 2)
	if early[0][0] != 0 || early[0][1] != 0 {
		t.Errorf("fully prefetched track should be silent, got %v", early[0])
	}
	// Sums above full scale are preserved for the limiter.
	hot := MixAlignedTracks([]AlignedTrack{track(1, 1.2, 1.2), track(1, 1.2, 1.2)}, 1, 2)
	if math.Abs(float64(hot[0][0]-2.4)) > 1e-6 {
		t.Errorf("hot mix = %v want 2.4", hot[0][0])
	}
}

func TestConformAndStretchClipPCM(t *testing.T) {
	rate := float64(OutputSampleRate)
	// One segment matching the allocation: exact reuse (kept + zero pad to output).
	// 1 frame at 30 fps = 1600 samples at 48 kHz.
	pcm := PlanarPcm{make([]float32, 1600), make([]float32, 1600)}
	for i := range pcm[0] {
		pcm[0][i], pcm[1][i] = 0.25, -0.25
	}
	seg := regions.SpeedSegment{StartSec: 0, EndSec: 1600 / rate, Speed: 1, FrameCount: 1}
	got := ConformOwnedClipPCM(pcm, []regions.SpeedSegment{seg}, 30)
	if len(got[0]) != 1600 || got[0][1599] != 0.25 || got[1][0] != -0.25 {
		t.Errorf("conform reuse wrong: len=%d last=%v", len(got[0]), got[0][len(got[0])-1])
	}
	// 1 s of audio at 2x with 15 frames at 30 fps gives 0.5 s = 24000 samples.
	pcm3 := PlanarPcm{make([]float32, 48000), make([]float32, 48000)}
	for i := 0; i < 48000; i++ {
		pcm3[0][i], pcm3[1][i] = 0.5, 0.5
	}
	segs := []regions.SpeedSegment{{StartSec: 0, EndSec: 1, Speed: 2, FrameCount: 15}}
	out := StretchClipPCMBySpeed(pcm3, segs, 30)
	if len(out[0]) != 24000 || len(out[1]) != 24000 {
		t.Errorf("stretched len = %v want 24000", len(out[0]))
	}
	if math.Abs(float64(out[0][12000]-0.5)) > 1e-2 {
		t.Errorf("stretched level = %v want 0.5", out[0][12000])
	}
	// Conform falls through to stretch when the grid disagrees.
	srcCopy := PlanarPcm{append([]float32{}, pcm3[0]...), append([]float32{}, pcm3[1]...)}
	out2 := ConformOwnedClipPCM(srcCopy, segs, 30)
	if len(out2[0]) != 24000 {
		t.Errorf("conform stretch len = %v", len(out2[0]))
	}
	// Multiple segments concatenate their stretched chunks; empty segment becomes silence.
	multi := StretchClipPCMBySpeed(sine(0.1), []regions.SpeedSegment{
		{StartSec: 0, EndSec: 0.05, Speed: 1, FrameCount: 1},    // 1600 output samples
		{StartSec: 0.05, EndSec: 0.05, Speed: 1, FrameCount: 2}, // zero input, 3200 zeros
	}, 30)
	if len(multi[0]) != 1600+3200 {
		t.Errorf("multi chunk len = %v want 4800", len(multi[0]))
	}
	if multi[0][1600] != 0 || multi[0][4799] != 0 {
		t.Errorf("empty segment must be silent, got %v", multi[0][1600])
	}
}

func TestBuildConcatPlanOffsetsAndBoundaryFades(t *testing.T) {
	plan := BuildAudioConcatPlan([]uint64{30, 15, 30}, []bool{true, false, true}, 30)
	if len(plan.Segments) != 3 || plan.TotalSamples != 48000+24000+48000 {
		t.Errorf("plan = %+v", plan)
	}
	if plan.Segments[1].StartSample != 48000 || !plan.Segments[1].Silence || plan.Segments[2].StartSample != 72000 {
		t.Errorf("segments = %+v", plan.Segments)
	}
	if p := BuildAudioConcatPlan([]uint64{30}, nil, 0); p.TotalSamples != 0 || !p.Segments[0].Silence {
		t.Errorf("fps 0/missing audio plan = %+v", p)
	}
	mk := func(v float32, n int) *PlanarPcm {
		pcm := PlanarPcm{make([]float32, n), make([]float32, n)}
		for c := range pcm {
			for i := range pcm[c] {
				pcm[c][i] = v
			}
		}
		return &pcm
	}
	// Two 200-sample clips: boundary fade 100 (min(240, 100, 100)).
	plan2 := AudioConcatPlan{
		TotalSamples: 400,
		Segments: []AudioConcatSegmentPlan{
			{StartSample: 0, SampleCount: 200},
			{StartSample: 200, SampleCount: 200},
		},
	}
	clips := []*PlanarPcm{mk(1, 200), mk(1, 200)}
	out := AssembleConcatenatedPCM(clips, plan2)
	fade := 100
	if out[0][200-fade-1] != 1 {
		t.Errorf("sample before fade changed: %v", out[0][200-fade-1])
	}
	// At k=0 tail is *cos(0)=1 and next is *sin(0)=0.
	if math.Abs(float64(out[0][200-fade]-1)) > 1e-6 {
		t.Errorf("tail start = %v want 1", out[0][200-fade])
	}
	if math.Abs(float64(out[0][200])) > 1e-6 {
		t.Errorf("next start = %v want 0", out[0][200])
	}
	if !(out[0][200-fade+50] < 1 && out[0][200-fade+50] > 0 && out[0][200+50] > 0 && out[0][200+50] < 1) {
		t.Errorf("crossfade values wrong: tail %v head %v", out[0][200-fade+50], out[0][200+50])
	}
	// AssembleOwnedPCM single-clip fast path reuses allocation and zero-pads.
	only := mk(0.25, 300)
	fast := AssembleOwnedPCM([]*PlanarPcm{only}, AudioConcatPlan{
		TotalSamples: 400,
		Segments:     []AudioConcatSegmentPlan{{StartSample: 0, SampleCount: 400}},
	})
	if len(fast[0]) != 400 || fast[0][299] != 0.25 || fast[0][300] != 0 {
		t.Errorf("owned fast path len=%v", len(fast[0]))
	}
	// Silent middle segment leaves a hole in concatenation.
	clips3 := []*PlanarPcm{mk(1, 100), mk(5, 100), mk(1, 100)}
	plan3 := BuildAudioConcatPlan([]uint64{1, 1, 1}, []bool{true, false, true}, 48000.0/100.0)
	out3 := AssembleConcatenatedPCM(clips3, plan3)
	if out3[0][100] != 0 {
		t.Errorf("silent segment should leave zero, got %v", out3[0][100])
	}
}

func TestOverlayClickHits(t *testing.T) {
	prog := PlanarPcm{make([]float32, 96000), make([]float32, 96000)}
	down := PlanarPcm{{0.5, 0.5}, {0.5, 0.5}}
	up := PlanarPcm{{0.25, 0.25}, {0.25, 0.25}}
	hits := []scene.SceneClickHit{
		{TimeSec: 0, Gain: 1, Release: false},
		{TimeSec: 0.5 / float64(OutputSampleRate), Gain: 2, Release: true},
		{TimeSec: 1, Gain: 9, Release: false},
	}
	OverlayClickHits(&prog, down, up, hits)
	if math.Abs(float64(prog[0][0]-0.5)) > 1e-6 {
		t.Errorf("down hit at 0 = %v", prog[0][0])
	}
	// 0.5 sample rounds to sample 1. The down hit's second sample is 0.5 there and
	// the release hit adds up 0.25 * gain 2 = 0.5, for a total of 1.0.
	if math.Abs(float64(prog[0][1]-1.0)) > 1e-6 {
		t.Errorf("release hit at half sample = %v want 1.0", prog[0][1])
	}
	if prog[0][47999] != 0 {
		t.Errorf("sample before 1s hit = %v", prog[0][47999])
	}
	// Clamped gain 4 on 0.5 => 2.0, past full scale (no clip here).
	if math.Abs(float64(prog[0][48000]-2.0)) > 1e-6 {
		t.Errorf("clamped hit gain = %v want 2", prog[0][48000])
	}
	if prog[0][4800] != 0 {
		t.Errorf("unexpected click at 0.1s: %v", prog[0][4800])
	}
}
