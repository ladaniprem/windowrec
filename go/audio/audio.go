// Package audio ports the pure DSP parts of crates/compositor/src/audio.rs:
// output finishing (trim gain + true-peak limiter), ITU-R BS.1770 loudness
// metering, ducking curve, fades, and PCM overlay helpers. FFmpeg decode/encode
// and the AAC encoder stay in the native layer.
package audio

import (
	"math"

	"windowrec.local/compositor/scene"
)

const (
	OutputSampleRate        = 48_000
	OutputChannels          = 2
	Bitrate                 = 256_000
	BoundaryFadeSamples     = 240
	LimiterCeiling          = float32(0.7943282)
	LimiterLookahead        = 240
	LimiterReleaseSec       = float32(0.08)
	LimiterMaxMakeupDB      = 3.0
	LimiterMakeupPasses     = 6
	LimiterMakeupTolLU      = 0.1
	TruePeakOversampling    = 4
	TruePeakHalfTaps        = 6
	TruePeakBlockSamples    = 16_384
	TruePeakSubblockSamples = 256
	LoudnessTargetLUFS      = -16.0
	LoudnessMaxBoostDB      = 12.0
	LoudnessStep            = OutputSampleRate / 10
	DuckDepthDB             = float32(-10.0)
	DuckThresholdDBFS       = float32(-35.0)
	DuckHoldSec             = 0.5
	DuckAttackSec           = 0.25
	DuckReleaseSec          = 0.6
	DuckBlock               = OutputSampleRate / 100
)

// PlanarPcm is planar float PCM: one slice per channel, shared sample count.
type PlanarPcm [][]float32

// FinishAudio applies the editor output trim, then keeps the programme under the
// true-peak ceiling. The result keeps the same length on every channel.
func FinishAudio(pcm PlanarPcm, settings scene.SceneAudio) PlanarPcm {
	samples := 0
	if len(pcm) > 0 {
		samples = len(pcm[0])
	}
	if samples == 0 {
		return pcm
	}
	for c := range pcm {
		if len(pcm[c]) < samples {
			grown := make([]float32, samples)
			copy(grown, pcm[c])
			pcm[c] = grown
		} else {
			pcm[c] = pcm[c][:samples]
		}
	}
	trim := float32(math.Pow(10, float64(clampF(settings.GainDB, -12, 12))/20))
	for c := range pcm {
		for i := range pcm[c] {
			pcm[c][i] *= trim
		}
	}
	limitPeaks(&pcm)
	return pcm
}

var truePeakKernelCache [3][2 * TruePeakHalfTaps]float32

func init() {
	half := float64(TruePeakHalfTaps)
	for phase := 0; phase < TruePeakOversampling-1; phase++ {
		fraction := float64(phase+1) / float64(TruePeakOversampling)
		var weights [2 * TruePeakHalfTaps]float64
		var sum float64
		for tap := 0; tap < 2*TruePeakHalfTaps; tap++ {
			t := (float64(tap) - (half - 1)) - fraction
			pt := math.Pi * t
			sinc := math.Sin(pt) / pt
			w := sinc * 0.5 * (1 + math.Cos(pt/half))
			weights[tap] = w
			sum += w
		}
		for tap, w := range weights {
			truePeakKernelCache[phase][tap] = float32(w / sum)
		}
	}
}

func truePeakAfterPoint(window []float32) float32 {
	var p0, p1, p2 float32
	k0 := truePeakKernelCache[0]
	k1 := truePeakKernelCache[1]
	k2 := truePeakKernelCache[2]
	for t := 0; t < 2*TruePeakHalfTaps; t++ {
		x := window[t]
		p0 += k0[t] * x
		p1 += k1[t] * x
		p2 += k2[t] * x
	}
	return maxF(maxF(absF(p0), absF(p1)), absF(p2))
}

func truePeakEnvelope(pcm PlanarPcm) []float32 {
	env, _ := truePeakEnvelopeWithSkip(pcm, 0)
	return env
}

func truePeakEnvelopeWithSkip(pcm PlanarPcm, skipBelow float32) ([]float32, int) {
	length := 0
	if len(pcm) > 0 {
		length = len(pcm[0])
	}
	env := make([]float32, length)
	half := TruePeakHalfTaps
	width := 2 * half
	padded := make([]float32, minInt(length, TruePeakBlockSamples)+width)
	skipped := 0
	for _, channel := range pcm {
		if len(channel) < length {
			// Match safe slicing: treat as shorter channel (rust would panic; clamp).
			continue
		}
		var before float32
		for start := 0; start < length; start += TruePeakBlockSamples {
			peaks := env[start:minInt(start+TruePeakBlockSamples, length)]
			end := start + len(peaks)
			srcStart := maxInt(start-half, 0)
			srcEnd := minInt(end+half, length)
			source := channel[srcStart:srcEnd]
			left := maxInt(half-start, 0)
			right := left + len(source)
			for i := 0; i < left; i++ {
				padded[i] = 0
			}
			copy(padded[left:right], source)
			for i := right; i < len(peaks)+width && i < len(padded); i++ {
				padded[i] = 0
			}
			for subStart := 0; subStart < len(peaks); subStart += TruePeakSubblockSamples {
				subEnd := minInt(subStart+TruePeakSubblockSamples, len(peaks))
				if skipBelow > 0 {
					allQuiet := true
					for _, s := range padded[subStart : subEnd+width] {
						if absF(s) > skipBelow {
							allQuiet = false
							break
						}
					}
					if allQuiet {
						for index := subStart; index < subEnd; index++ {
							a := absF(channel[start+index])
							if a > peaks[index] {
								peaks[index] = a
							}
						}
						last := subEnd - 1
						before = truePeakAfterPoint(padded[last+1 : last+1+width])
						skipped++
						continue
					}
				}
				for index := subStart; index < subEnd; index++ {
					after := truePeakAfterPoint(padded[index+1 : index+1+width])
					m := peaks[index]
					m = maxF(m, absF(channel[start+index]))
					m = maxF(m, before)
					m = maxF(m, after)
					peaks[index] = m
					before = after
				}
			}
		}
	}
	return env, skipped
}

func truePeakSampleBound() float64 {
	kernelBound := 1.0
	for _, k := range truePeakKernelCache {
		var sum float64
		for _, tap := range k {
			sum += math.Abs(float64(tap))
		}
		if sum > kernelBound {
			kernelBound = sum
		}
	}
	roundingMargin := 1.0 + float64(float32(math.Nextafter32(1, 2)-1))*float64(4*TruePeakHalfTaps)
	return float64(LimiterCeiling) / (kernelBound * roundingMargin)
}

func truePeakIsBoundedBelowCeiling(pcm PlanarPcm) bool {
	bound := truePeakSampleBound()
	for _, ch := range pcm {
		for _, s := range ch {
			if float64(absF(s)) > bound {
				return false
			}
		}
	}
	return true
}

func gainToCeiling(peak float32) float32 {
	if peak > LimiterCeiling {
		return LimiterCeiling / peak
	}
	return 1
}

type minEntry struct {
	index int
	gain  float32
}

func limiterGains(envelope []float32, makeup float32, apply func(sample int, gain float32)) {
	length := len(envelope)
	window := LimiterLookahead
	release := 1.0 - float32(math.Exp(-1.0/(float64(LimiterReleaseSec)*float64(OutputSampleRate))))
	held := make([]minEntry, 0, window+1)
	head := 0
	ring := make([]float32, LimiterLookahead)
	for i := range ring {
		ring[i] = 1
	}
	ringSum := float64(LimiterLookahead)
	next := 0
	gain := float32(1)
	for index := 1 - window; index < length; index++ {
		horizon := minInt(index+window, length)
		if horizon < 0 {
			horizon = 0
		}
		for next < horizon {
			needed := gainToCeiling(makeup * envelope[next])
			for len(held) > head && held[len(held)-1].gain >= needed {
				held = held[:len(held)-1]
			}
			held = append(held, minEntry{next, needed})
			next++
		}
		first := maxInt(index, 0)
		for head < len(held) && held[head].index < first {
			head++
		}
		minimum := float32(1)
		if head < len(held) {
			minimum = held[head].gain
		}
		slot := (index + window) % LimiterLookahead
		ringSum += float64(minimum - ring[slot])
		ring[slot] = minimum
		if index < 0 {
			continue
		}
		sample := index
		avg := float32(ringSum / float64(LimiterLookahead))
		rec := gain + (1-gain)*release
		gain = minF(minF(avg, rec), gainToCeiling(makeup*envelope[sample]))
		apply(sample, makeup*gain)
	}
}

func limitedLoudness(pcm PlanarPcm, envelope []float32, makeup float32) (float64, bool) {
	meter := newLoudnessMeter()
	if len(pcm) == OutputChannels {
		left, right := pcm[0], pcm[1]
		limiterGains(envelope, makeup, func(sample int, gain float32) {
			meter.pushStereoSample(left[sample]*gain, right[sample]*gain)
		})
		return meter.integrated()
	}
	block := make([][]float32, len(pcm))
	for i := range block {
		block[i] = make([]float32, 0, LoudnessStep)
	}
	limiterGains(envelope, makeup, func(sample int, gain float32) {
		for ci, ch := range pcm {
			block[ci] = append(block[ci], ch[sample]*gain)
		}
		if len(block[0]) == LoudnessStep || sample+1 == len(envelope) {
			meter.push(block)
			for i := range block {
				block[i] = block[i][:0]
			}
		}
	})
	return meter.integrated()
}

func loudnessMakeup(pcm PlanarPcm, envelope []float32) float32 {
	meter := newLoudnessMeter()
	meter.push(pcm)
	target, ok := meter.integrated()
	if !ok {
		return 1
	}
	makeupDB := 0.0
	havePrev := false
	var prevDB, prevLUFS float64
	for pass := 0; pass < LimiterMakeupPasses; pass++ {
		makeup := float32(math.Pow(10, makeupDB/20))
		limited, ok := limitedLoudness(pcm, envelope, makeup)
		if !ok {
			break
		}
		shortfall := target - limited
		if math.Abs(shortfall) < LimiterMakeupTolLU {
			break
		}
		slope := 1.0
		if havePrev {
			s := (limited - prevLUFS) / (makeupDB - prevDB)
			if s > 0.1 {
				slope = s
			} else {
				slope = 0.1
			}
		}
		prevDB, prevLUFS, havePrev = makeupDB, limited, true
		next := clampF64(makeupDB+shortfall/slope, 0, LimiterMaxMakeupDB)
		if next == makeupDB {
			break
		}
		makeupDB = next
	}
	return float32(math.Pow(10, makeupDB/20))
}

func limitPeaks(pcm *PlanarPcm) {
	if truePeakIsBoundedBelowCeiling(*pcm) {
		return
	}
	bound := truePeakSampleBound()
	maxMakeup := math.Pow(10, LimiterMaxMakeupDB/20)
	pass1Skip := float32(bound / maxMakeup)
	envelope, _ := truePeakEnvelopeWithSkip(*pcm, pass1Skip)
	over := false
	for _, peak := range envelope {
		if peak > LimiterCeiling {
			over = true
			break
		}
	}
	if !over {
		return
	}
	makeup := loudnessMakeup(*pcm, envelope)
	applyLimiter(pcm, envelope, makeup)
	residual, _ := truePeakEnvelopeWithSkip(*pcm, float32(bound))
	for _, peak := range residual {
		if peak > LimiterCeiling {
			applyLimiter(pcm, residual, 1)
			break
		}
	}
}

func applyLimiter(pcm *PlanarPcm, envelope []float32, makeup float32) {
	limiterGains(envelope, makeup, func(sample int, gain float32) {
		for c := range *pcm {
			(*pcm)[c][sample] *= gain
		}
	})
}

// K weighting at 48 kHz as [b0, b1, b2, a1, a2]; transposed direct form II.
var kWeighting = [2][5]float64{
	{1.53512485958697, -2.69169618940638, 1.19839281085285, -1.69065929318241, 0.73248077421585},
	{1.0, -2.0, 1.0, -1.99004745483398, 0.99007225036621},
}

// LoudnessMeter is an ITU-R BS.1770-4 integrated loudness meter.
type LoudnessMeter struct {
	state      [OutputChannels][2][2]float64
	steps      []float64
	partial    float64
	partialLen int
}

func newLoudnessMeter() *LoudnessMeter {
	return &LoudnessMeter{}
}

func (m *LoudnessMeter) pushStereoSample(left, right float32) {
	var energy float64
	for ci, sample := range [2]float64{float64(left), float64(right)} {
		x := sample
		for s := 0; s < 2; s++ {
			c := kWeighting[s]
			z := &m.state[ci][s]
			y := c[0]*x + z[0]
			z[0] = c[1]*x - c[3]*y + z[1]
			z[1] = c[2]*x - c[4]*y
			x = y
		}
		energy += x * x
	}
	m.partial += energy
	m.partialLen++
	if m.partialLen == LoudnessStep {
		m.steps = append(m.steps, m.partial/float64(LoudnessStep))
		m.partial = 0
		m.partialLen = 0
	}
}

func (m *LoudnessMeter) push(pcm PlanarPcm) {
	length := 0
	if len(pcm) > 0 {
		length = len(pcm[0])
	}
	for index := 0; index < length; index++ {
		var energy float64
		for ci := range m.state {
			var sample float32
			if ci < len(pcm) && index < len(pcm[ci]) {
				sample = pcm[ci][index]
			}
			x := float64(sample)
			for s := 0; s < 2; s++ {
				c := kWeighting[s]
				z := &m.state[ci][s]
				y := c[0]*x + z[0]
				z[0] = c[1]*x - c[3]*y + z[1]
				z[1] = c[2]*x - c[4]*y
				x = y
			}
			energy += x * x
		}
		m.partial += energy
		m.partialLen++
		if m.partialLen == LoudnessStep {
			m.steps = append(m.steps, m.partial/float64(LoudnessStep))
			m.partial = 0
			m.partialLen = 0
		}
	}
}

func lufs(power float64) float64 { return -0.691 + 10*math.Log10(power) }

func (m *LoudnessMeter) integrated() (float64, bool) {
	if len(m.steps) < 4 {
		return 0, false
	}
	audible := make([]float64, 0, len(m.steps)-3)
	for i := 0; i+4 <= len(m.steps); i++ {
		power := (m.steps[i] + m.steps[i+1] + m.steps[i+2] + m.steps[i+3]) / 4
		if lufs(power) > -70 {
			audible = append(audible, power)
		}
	}
	if len(audible) == 0 {
		return 0, false
	}
	var sum float64
	for _, p := range audible {
		sum += p
	}
	relativeGate := lufs(sum/float64(len(audible))) - 10
	var gatedSum float64
	gatedCount := 0
	for _, p := range audible {
		if lufs(p) > relativeGate {
			gatedSum += p
			gatedCount++
		}
	}
	if gatedCount == 0 {
		return 0, false
	}
	return lufs(gatedSum / float64(gatedCount)), true
}

// LoudnessGainFor maps measured loudness to the normalization gain in dB.
func LoudnessGainFor(loudness float64, ok bool) float32 {
	if !ok {
		return 0
	}
	return float32(math.Min(LoudnessTargetLUFS-loudness, LoudnessMaxBoostDB))
}

// ApplyGainDB multiplies every sample by gainDb; 0 dB is a no-op.
func ApplyGainDB(pcm *PlanarPcm, gainDB float32) {
	if gainDB == 0 {
		return
	}
	gain := float32(math.Pow(10, float64(gainDB)/20))
	for _, ch := range *pcm {
		for i := range ch {
			ch[i] *= gain
		}
	}
}

// Hann returns a Hann window of length samples.
func Hann(length int) []float32 {
	if length <= 1 {
		return make([]float32, length)
	}
	w := make([]float32, length)
	for i := range w {
		w[i] = 0.5 - 0.5*float32(math.Cos(2*math.Pi*float64(i)/float64(length-1)))
	}
	return w
}

// ResolveFadeSamples fits fade lengths into len, scaling both proportionally.
func ResolveFadeSamples(length int, fadeInSec, fadeOutSec float64) (int, int) {
	if length == 0 {
		return 0, 0
	}
	rate := float64(OutputSampleRate)
	fadeIn := math.Max(fadeInSec, 0) * rate
	fadeOut := math.Max(fadeOutSec, 0) * rate
	total := fadeIn + fadeOut
	if total > float64(length) && total > 0 {
		scale := float64(length) / total
		fadeIn *= scale
		fadeOut *= scale
	}
	return int(math.Round(fadeIn)), int(math.Round(fadeOut))
}

// FadeEnvelope is the linear ramp factor at sample k of a length-sample track.
func FadeEnvelope(k, length, fadeIn, fadeOut int) float32 {
	v := float32(1)
	if fadeIn > 0 && k < fadeIn {
		v = minF(v, float32(k)/float32(fadeIn))
	}
	if fadeOut > 0 && length > k {
		remaining := length - k
		if remaining <= fadeOut {
			v = minF(v, float32(remaining)/float32(fadeOut))
		}
	}
	return v
}

// DuckCurve returns the music-bed gain per DuckBlock of the programme.
func DuckCurve(voice PlanarPcm) []float32 {
	length := 0
	if len(voice) > 0 {
		length = len(voice[0])
	}
	blocks := (length + DuckBlock - 1) / DuckBlock
	threshold := float32(math.Pow(10, float64(DuckThresholdDBFS)/10))
	speaking := make([]bool, blocks)
	for block := 0; block < blocks; block++ {
		start := block * DuckBlock
		end := minInt(start+DuckBlock, length)
		samples := float32((end - start) * len(voice))
		var energy float32
		for _, ch := range voice {
			for i := start; i < end; i++ {
				energy += ch[i] * ch[i]
			}
		}
		if samples > 0 {
			speaking[block] = energy/samples > threshold
		}
	}
	blocksOf := func(sec float64) int { return int(math.Round(sec * 100)) }
	attack := blocksOf(DuckAttackSec)
	hold := blocksOf(DuckHoldSec)
	release := blocksOf(DuckReleaseSec)
	ducked := make([]bool, blocks)
	last := -1
	for block := 0; block < blocks; block++ {
		if speaking[block] {
			last = block
		}
		ducked[block] = last >= 0 && block-last <= hold
	}
	next := -1
	for block := blocks - 1; block >= 0; block-- {
		if speaking[block] {
			next = block
		}
		if next >= 0 && next-block <= attack {
			ducked[block] = true
		}
	}
	down := DuckDepthDB / float32(attack)
	up := -DuckDepthDB / float32(release)
	db := float32(0)
	curve := make([]float32, blocks)
	for i, downHere := range ducked {
		if downHere {
			db = maxF(db+down, DuckDepthDB)
		} else {
			db = minF(db+up, 0)
		}
		curve[i] = float32(math.Pow(10, float64(db)/20))
	}
	return curve
}

// DuckGainAt samples the duck curve at programme sample, interpolated between blocks.
func DuckGainAt(curve []float32, sample int) float32 {
	if len(curve) == 0 {
		return 1
	}
	block := sample / DuckBlock
	from := curve[len(curve)-1]
	if block < len(curve) {
		from = curve[block]
	}
	to := from
	if block+1 < len(curve) {
		to = curve[block+1]
	}
	return from + (to-from)*float32(sample%DuckBlock)/float32(DuckBlock)
}

// OverlayTrackPCM sums a decoded track into the programme at offset samples,
// scaled by gain and track fades, then by the duck curve.
func OverlayTrackPCM(programme *PlanarPcm, decoded PlanarPcm, offset int, gain float32, fadeInSec, fadeOutSec float64, fullLen int, duck []float32) {
	programmeLen := 0
	if len(*programme) > 0 {
		programmeLen = len((*programme)[0])
	}
	if offset >= programmeLen {
		return
	}
	room := programmeLen - offset
	decodedLen := 0
	for _, ch := range decoded {
		if len(ch) > decodedLen {
			decodedLen = len(ch)
		}
	}
	envelopeLen := maxInt(fullLen, decodedLen)
	fadeIn, fadeOut := ResolveFadeSamples(envelopeLen, fadeInSec, fadeOutSec)
	for channel := 0; channel < OutputChannels; channel++ {
		if channel >= len(decoded) || channel >= len(*programme) {
			continue
		}
		source := decoded[channel]
		count := minInt(len(source), room)
		dst := (*programme)[channel]
		for k := 0; k < count; k++ {
			dst[offset+k] += source[k] * gain *
				FadeEnvelope(k, envelopeLen, fadeIn, fadeOut) *
				DuckGainAt(duck, offset+k)
		}
	}
}

func clampF(v, lo, hi float32) float32 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func clampF64(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func minF(a, b float32) float32 {
	if a < b {
		return a
	}
	return b
}

func maxF(a, b float32) float32 {
	if a > b {
		return a
	}
	return b
}

func absF(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
