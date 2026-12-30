package audio

import (
	"math"
	"testing"

	"windowrec.local/compositor/scene"
)

func planar(samples []float32) PlanarPcm {
	return PlanarPcm{append([]float32{}, samples...), append([]float32{}, samples...)}
}

func sine(secs float64) PlanarPcm {
	total := int(math.Round(secs * OutputSampleRate))
	pcm := PlanarPcm{make([]float32, total), make([]float32, total)}
	for i := 0; i < total; i++ {
		t := float64(i) / OutputSampleRate
		s := float32(math.Sin(2*math.Pi*440*t)) * 0.5
		pcm[0][i], pcm[1][i] = s, s
	}
	return pcm
}

func toneSegments(segments [][2]float64) PlanarPcm {
	var plane []float32
	for _, seg := range segments {
		amplitude := float32(math.Pow(10, seg[0]/20))
		count := int(math.Round(seg[1] * OutputSampleRate))
		for k := 0; k < count; k++ {
			t := float64(len(plane)) / OutputSampleRate
			plane = append(plane, amplitude*float32(math.Sin(2*math.Pi*1000*t)))
		}
	}
	return PlanarPcm{append([]float32{}, plane...), append([]float32{}, plane...)}
}

func loudnessOf(pcm PlanarPcm) (float64, bool) {
	m := newLoudnessMeter()
	m.push(pcm)
	return m.integrated()
}

func assertLUFS(t *testing.T, got float64, ok bool, want float64) {
	t.Helper()
	if !ok {
		t.Fatalf("signal above absolute gate must have a loudness (want %.1f)", want)
	}
	if math.Abs(got-want) > 0.1 {
		t.Errorf("measured %.3f LUFS, want %.1f ±0.1", got, want)
	}
}

func TestFinishAudioTrimAndClamp(t *testing.T) {
	for _, gainDB := range []float32{-12, -6.0206, 0, 6.0206, 12} {
		result := FinishAudio(planar([]float32{0.15, -0.15}), scene.SceneAudio{GainDB: gainDB})
		expected := float32(0.15) * float32(math.Pow(10, float64(gainDB)/20))
		if math.Abs(float64(result[0][0]-expected)) > 1e-6 {
			t.Errorf("gain %v dB: got %v want %v", gainDB, result[0][0], expected)
		}
		if math.Abs(float64(result[0][1]+expected)) > 1e-6 {
			t.Errorf("gain %v dB: second sample %v want %v", gainDB, result[0][1], -expected)
		}
	}
	quiet := FinishAudio(planar([]float32{0.5}), scene.SceneAudio{GainDB: -99})
	floor := float32(0.5) * float32(math.Pow(10, -12.0/20))
	if math.Abs(float64(quiet[0][0]-floor)) > 1e-6 {
		t.Errorf("clamped floor %v want %v", quiet[0][0], floor)
	}
	loud := FinishAudio(planar([]float32{0.1}), scene.SceneAudio{GainDB: 99})
	ceil := float32(0.1) * float32(math.Pow(10, 12.0/20))
	if math.Abs(float64(loud[0][0]-ceil)) > 1e-6 {
		t.Errorf("clamped ceiling %v want %v", loud[0][0], ceil)
	}
	// Rows are padded/truncated to the first channel's length.
	uneven := PlanarPcm{{1, 2, 3, 0.01}, {0.01}}
	res := FinishAudio(uneven, scene.SceneAudio{GainDB: 0})
	if len(res[1]) != 4 || res[1][3] != 0 || len(res[0]) != 4 {
		t.Errorf("channel resize wrong: %v", res)
	}
}

func TestSignalUnderCeilingUntouched(t *testing.T) {
	pcm := sine(1.0)
	result := FinishAudio(pcm, scene.SceneAudio{GainDB: 0})
	for c := range pcm {
		for i := range pcm[c] {
			if result[c][i] != pcm[c][i] {
				t.Fatalf("limiter must be transparent below ceiling: changed at %d/%d", c, i)
			}
		}
	}
}

func TestTruePeakEnvelopeBlockBoundaries(t *testing.T) {
	length := 2*TruePeakBlockSamples + 24
	pcm := make(PlanarPcm, 2)
	for c, step := range []int{7, 11} {
		ch := make([]float32, length)
		for i := range ch {
			ch[i] = float32((i*step)%31)/15.0 - 1.0
		}
		pcm[c] = ch
	}
	env := truePeakEnvelope(pcm)
	margin := 2 * TruePeakHalfTaps
	for _, boundary := range []int{TruePeakBlockSamples, 2 * TruePeakBlockSamples} {
		start, end := boundary-margin, boundary+margin
		excerpt := PlanarPcm{append([]float32{}, pcm[0][start:end]...), append([]float32{}, pcm[1][start:end]...)}
		ref := truePeakEnvelope(excerpt)
		for i := 0; i < 4; i++ {
			if env[boundary-2+i] != ref[margin-2+i] {
				t.Errorf("boundary %d index %d: envelope %v excerpt %v", boundary, i, env[boundary-2+i], ref[margin-2+i])
			}
		}
	}
}

func TestSampleBoundAndLimiterCeiling(t *testing.T) {
	quiet := PlanarPcm{{0.1, 0.1}, {-0.1, -0.1}}
	for i := range quiet[0] {
		quiet[0][i] = 0.1
		quiet[1][i] = -0.1
	}
	// Fill to 64 as the Rust test does.
	quiet = PlanarPcm{make([]float32, 64), make([]float32, 64)}
	for i := 0; i < 64; i++ {
		quiet[0][i], quiet[1][i] = 0.1, -0.1
	}
	if !truePeakIsBoundedBelowCeiling(quiet) {
		t.Error("0.1 samples must be safely below the ceiling bound")
	}
	near := make([]float32, 64)
	for i := range near {
		near[i] = LimiterCeiling * 0.99
	}
	if truePeakIsBoundedBelowCeiling(PlanarPcm{near}) {
		t.Error("near-ceiling samples must not skip peak interpolation")
	}
	over := false
	for _, p := range truePeakEnvelope(PlanarPcm{near}) {
		if p > LimiterCeiling {
			over = true
			break
		}
	}
	if !over {
		t.Error("constant near-ceiling signal must reconstruct above ceiling")
	}

	// Tone at +6 dBFS with +12 dB trim and a hot burst.
	pcm := sine(1.0)
	for c := range pcm {
		for i := range pcm[c] {
			if i >= 24000 && i < 24480 {
				pcm[c][i] *= 40
			} else {
				pcm[c][i] *= 4
			}
		}
	}
	length := len(pcm[0])
	result := FinishAudio(pcm, scene.SceneAudio{GainDB: 12})
	if len(result[0]) != length {
		t.Errorf("length changed: %d want %d", len(result[0]), length)
	}
	var peak float32
	for _, ch := range result {
		for _, s := range ch {
			if a := absF(s); a > peak {
				peak = a
			}
		}
	}
	if peak > LimiterCeiling*(1+1e-6) {
		t.Errorf("peak %v over ceiling %v", peak, LimiterCeiling)
	}
	if peak <= LimiterCeiling*0.99 {
		t.Errorf("ceiling should be used, got %v", peak)
	}
}

func TestLimiterGainRampAndStereoLink(t *testing.T) {
	const spike = 24000
	plane := make([]float32, 48000)
	for i := range plane {
		plane[i] = 0.5
	}
	plane[spike] = 2.0
	pcm := PlanarPcm{append([]float32{}, plane...), append([]float32{}, plane...)}
	env := make([]float32, len(plane))
	for i := range plane {
		env[i] = maxF(absF(pcm[0][i]), absF(pcm[1][i]))
	}
	limiterGains(env, 1, func(sample int, gain float32) {
		for c := range pcm {
			pcm[c][sample] *= gain
		}
	})
	out := pcm[0]
	if out[spike-LimiterLookahead-1] != 0.5 {
		t.Errorf("untouched before ramp: %v", out[spike-LimiterLookahead-1])
	}
	if math.Abs(float64(out[spike]-LimiterCeiling)) > 1e-6 {
		t.Errorf("peak lands on ceiling: %v want %v", out[spike], LimiterCeiling)
	}
	floor := 0.5 * LimiterCeiling / 2
	step := (0.5 - floor) / LimiterLookahead
	for i := spike - LimiterLookahead; i < spike-1; i++ {
		fall := out[i] - out[i+1]
		if fall < 0 || fall > step*1.01 {
			t.Errorf("sample %d: drop %v is not a straight %v ramp", i, fall, step)
		}
	}
	later := spike + int(math.Round(5*float64(LimiterReleaseSec)*48000))
	if !(out[later] > 0.495 && out[later] <= 0.5) {
		t.Errorf("not recovered: %v", out[later])
	}
	// Left-only peak lowers the right by the same gain.
	link := PlanarPcm{make([]float32, 4800), make([]float32, 4800)}
	for i := range link[0] {
		link[0][i], link[1][i] = 0.5, 0.5
	}
	link[0][2400] = 2.0
	limitPeaks(&link)
	if math.Abs(float64(link[1][2400]-0.5*LimiterCeiling/2)) > 1e-6 {
		t.Errorf("stereo linked gain: %v want %v", link[1][2400], 0.5*LimiterCeiling/2)
	}
}

func TestIntersamplePeakHeldUnderCeiling(t *testing.T) {
	const length = 48000
	plane := make([]float32, length)
	for i := range plane {
		plane[i] = float32(math.Sin(math.Pi/2*float64(i) + math.Pi/4))
	}
	for _, s := range plane {
		if absF(s) > LimiterCeiling {
			t.Fatalf("test setup: sample %v over ceiling", s)
		}
	}
	result := FinishAudio(PlanarPcm{append([]float32{}, plane...), append([]float32{}, plane...)}, scene.SceneAudio{GainDB: 0})
	var peak float32
	for _, s := range result[0][length/4 : 3*length/4] {
		peak = maxF(peak, absF(s))
	}
	amplitude := peak * float32(math.Sqrt2)
	if amplitude > LimiterCeiling*1.01 {
		t.Errorf("tone peaks at %v over ceiling %v", amplitude, LimiterCeiling)
	}
	if amplitude <= LimiterCeiling*0.98 {
		t.Errorf("tone pushed too far under ceiling: %v", amplitude)
	}
}

func TestLoudnessMeterEBU(t *testing.T) {
	got, ok := loudnessOf(toneSegments([][2]float64{{-23, 20}}))
	assertLUFS(t, got, ok, -23)
	got, ok = loudnessOf(toneSegments([][2]float64{{-33, 20}}))
	assertLUFS(t, got, ok, -33)

	got, ok = loudnessOf(toneSegments([][2]float64{{-36, 10}, {-23, 60}, {-36, 10}}))
	assertLUFS(t, got, ok, -23)
	got, ok = loudnessOf(toneSegments([][2]float64{{-26, 20}, {-20, 20.1}, {-26, 20}}))
	assertLUFS(t, got, ok, -23)

	got, ok = loudnessOf(toneSegments([][2]float64{{-72, 10}, {-36, 10}, {-23, 60}, {-36, 10}, {-72, 10}}))
	assertLUFS(t, got, ok, -23)
	if _, ok := loudnessOf(toneSegments([][2]float64{{-80, 5}})); ok {
		t.Error("tone under absolute gate must have no loudness")
	}
	if _, ok := loudnessOf(PlanarPcm{make([]float32, 48000), make([]float32, 48000)}); ok {
		t.Error("silence must have no loudness")
	}

	// Feeding the meter in uneven windows changes nothing.
	pcm := toneSegments([][2]float64{{-30, 3}, {-18, 4}, {-40, 3}})
	meter := newLoudnessMeter()
	start := 0
	for _, length := range []int{1, 4799, 4801, 100000, 7} {
		end := start + length
		chunk := PlanarPcm{pcm[0][start:end], pcm[1][start:end]}
		meter.push(chunk)
		start = end
	}
	meter.push(PlanarPcm{pcm[0][start:], pcm[1][start:]})
	whole, okWhole := loudnessOf(pcm)
	windowed, okWin := meter.integrated()
	if !okWhole || !okWin || math.Abs(windowed-whole) > 1e-9 {
		t.Errorf("windowed loudness = %v (ok=%v), whole = %v (ok=%v)", windowed, okWin, whole, okWhole)
	}
}

func TestFadesAndEnvelope(t *testing.T) {
	rate := float64(OutputSampleRate)
	fin, fout := ResolveFadeSamples(int(rate), 0.1, 0.2)
	if fin != int(math.Round(0.1*rate)) || fout != int(math.Round(0.2*rate)) {
		t.Errorf("fit fades = %v %v", fin, fout)
	}
	length := int(2 * rate)
	fin, fout = ResolveFadeSamples(length, 6, 4)
	if fin != int(math.Round(1.2*rate)) || fout != int(math.Round(0.8*rate)) || fin+fout > length+1 {
		t.Errorf("proportional fades = %v %v len %v", fin, fout, length)
	}
	fin, fout = ResolveFadeSamples(100, 10, 0)
	if fin != 100 || fout != 0 {
		t.Errorf("long fade in = %v %v", fin, fout)
	}
	if math.Abs(float64(FadeEnvelope(99, 100, fin, fout)-0.99)) > 1e-3 {
		t.Errorf("fade end = %v", FadeEnvelope(99, 100, fin, fout))
	}
	if FadeEnvelope(0, 100, 10, 10) != 0 || math.Abs(float64(FadeEnvelope(5, 100, 10, 10)-0.5)) > 1e-6 ||
		FadeEnvelope(50, 100, 10, 10) != 1 || math.Abs(float64(FadeEnvelope(95, 100, 10, 10)-0.5)) > 1e-6 {
		t.Error("fade envelope shape wrong")
	}
}

func TestOverlayAndDuck(t *testing.T) {
	prog := PlanarPcm{make([]float32, 10), make([]float32, 10)}
	for i := range prog[0] {
		prog[0][i], prog[1][i] = 0.25, 0.25
	}
	decoded := PlanarPcm{[]float32{1, 1, 1, 1}, []float32{1, 1, 1, 1}}
	OverlayTrackPCM(&prog, decoded, 2, 0.5, 0, 0, 4, nil)
	if prog[0][0] != 0.25 || math.Abs(float64(prog[0][2]-0.75)) > 1e-6 || prog[0][7] != 0.25 {
		t.Errorf("overlay placement wrong: %v", prog[0])
	}
	// Past the end is a no-op.
	OverlayTrackPCM(&prog, decoded, 10, 1, 0, 0, 4, nil)
	// Truncated at programme end.
	OverlayTrackPCM(&prog, planar([]float32{1, 1, 1, 1}), 8, 1, 0, 0, 4, nil)
	if math.Abs(float64(prog[0][8]-1.25)) > 1e-6 || math.Abs(float64(prog[0][9]-1.25)) > 1e-6 {
		t.Errorf("overlay truncation wrong: %v", prog[0])
	}
	// Empty duck curve means no ducking.
	if DuckGainAt(nil, 0) != 1 {
		t.Error("empty duck curve must be unity")
	}
	// Silence: no ducking.
	silence := PlanarPcm{make([]float32, 48000*2), make([]float32, 48000*2)}
	for _, g := range DuckCurve(silence) {
		if g != 1 {
			t.Errorf("silence ducked: %v", g)
		}
	}
	// Speech for 1 s then 2 s silence: dips during speech, recovers at the end.
	voice := PlanarPcm{make([]float32, 3*48000), make([]float32, 3*48000)}
	for i := 0; i < 48000; i++ {
		s := float32(0.2 * math.Sin(2*math.Pi*500*float64(i)/48000))
		voice[0][i], voice[1][i] = s, s
	}
	curve := DuckCurve(voice)
	if len(curve) != 300 {
		t.Fatalf("curve blocks = %d want 300", len(curve))
	}
	if curve[0] < 0.9 {
		t.Errorf("ramp starts at unity, got %v", curve[0])
	}
	if curve[25] > 0.4 {
		t.Errorf("music should be ducked by the attack end, got %v", curve[25])
	}
	if curve[100] > 0.4 {
		t.Errorf("music should be ducked during speech, got %v", curve[100])
	}
	if CurveEnd := curve[len(curve)-1]; CurveEnd < 0.99 {
		t.Errorf("music should recover after silence, got %v", CurveEnd)
	}
}

func TestLoudnessGainFor(t *testing.T) {
	if got := LoudnessGainFor(-23, true); got != 7 {
		t.Errorf("gain -23 = %v want 7", got)
	}
	if got := LoudnessGainFor(-10, true); got != -6 {
		t.Errorf("gain -10 = %v want -6", got)
	}
	if got := LoudnessGainFor(-50, true); got != float32(LoudnessMaxBoostDB) {
		t.Errorf("gain -50 = %v want %v", got, LoudnessMaxBoostDB)
	}
	if got := LoudnessGainFor(0, false); got != 0 {
		t.Errorf("no loudness = %v want 0", got)
	}
}
