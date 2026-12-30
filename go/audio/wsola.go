package audio

import "math"

// Wsola time-stretch constants (mirror audio.rs).
const (
	defaultFrameSec  = 0.04
	minFrameSec      = 0.005
	defaultSearchSec = 0.01
	targetGrains     = 8
	passthroughEps   = 1e-3
	atempoMaxStages  = 8
)

// WsolaTimeStretcher is the pitch-preserving time stretcher. All channels share
// the positions chosen on a mono downmix.
type WsolaTimeStretcher struct {
	channels     int
	passthrough  bool
	n            int
	hs           int
	ha           float64
	searchRadius int64
	window       []float32
	buf          PlanarPcm
	mono         []float32
	bufStart     int64
	bufHead      int
	out          PlanarPcm
	winSum       []float32
	outStart     int
	idealPos     float64
	grainPos     int64
	frame        int
	placedAny    bool
}

// NewWsolaTimeStretcher builds a stretcher. expectedOutputSamples, when > 0,
// shrinks the grain to keep at most TARGET_GRAINS in flight.
func NewWsolaTimeStretcher(sampleRate, channels int, speed float64, expectedOutputSamples int) *WsolaTimeStretcher {
	channels = maxInt(channels, 1)
	passthrough := math.Abs(speed-1.0) < passthroughEps
	n := int(math.Round(float64(sampleRate) * defaultFrameSec))
	n = maxInt(n, 4)
	if n%2 != 0 {
		n++
	}
	hs := n / 2
	if expectedOutputSamples > 0 {
		minHs := maxInt(2, int(math.Round(float64(sampleRate)*minFrameSec/2)))
		targetHs := expectedOutputSamples / targetGrains
		hs = minInt(hs, maxInt(minHs, targetHs))
	}
	n = hs * 2
	sr := minInt(int(math.Round(float64(sampleRate)*defaultSearchSec)), hs)
	buf := make(PlanarPcm, channels)
	for i := range buf {
		buf[i] = make([]float32, 0)
	}
	out := make(PlanarPcm, channels)
	for i := range out {
		out[i] = make([]float32, 0)
	}
	return &WsolaTimeStretcher{
		channels:     channels,
		passthrough:  passthrough,
		n:            n,
		hs:           hs,
		ha:           float64(hs) * speed,
		searchRadius: int64(sr),
		window:       Hann(n),
		buf:          buf,
		out:          out,
	}
}

// Push adds a PCM chunk and returns the emitted output.
func (s *WsolaTimeStretcher) Push(planar PlanarPcm) PlanarPcm {
	if s.passthrough {
		res := newPlanarPCMChannels(s.channels)
		for c := 0; c < s.channels; c++ {
			if c < len(planar) {
				res[c] = append([]float32{}, planar[c]...)
			} else if len(planar) > 0 {
				res[c] = append([]float32{}, planar[0]...)
			}
		}
		return res
	}
	s.append(planar)
	return s.process(false)
}

// Flush emits the remaining buffered audio.
func (s *WsolaTimeStretcher) Flush() PlanarPcm {
	if s.passthrough {
		return s.emptyChunk()
	}
	return s.process(true)
}

func newPlanarPCMChannels(channels int) PlanarPcm {
	res := make(PlanarPcm, channels)
	for i := range res {
		res[i] = make([]float32, 0)
	}
	return res
}

func (s *WsolaTimeStretcher) emptyChunk() PlanarPcm {
	return newPlanarPCMChannels(s.channels)
}

func (s *WsolaTimeStretcher) append(planar PlanarPcm) {
	addLen := 0
	if len(planar) > 0 {
		addLen = len(planar[0])
	}
	if addLen == 0 {
		return
	}
	for channel := 0; channel < s.channels; channel++ {
		var source []float32
		if channel < len(planar) {
			source = planar[channel]
		} else if len(planar) > 0 {
			source = planar[0]
		}
		count := minInt(addLen, len(source))
		s.buf[channel] = append(s.buf[channel], source[:count]...)
		if len(source) < addLen {
			targetLen := len(s.buf[channel]) + addLen - len(source)
			for len(s.buf[channel]) < targetLen {
				s.buf[channel] = append(s.buf[channel], 0)
			}
		}
	}
	for i := 0; i < addLen; i++ {
		var sum float32
		for channel := 0; channel < s.channels; channel++ {
			if channel < len(planar) && i < len(planar[channel]) {
				sum += planar[channel][i]
			} else if len(planar) > 0 && i < len(planar[0]) {
				sum += planar[0][i]
			}
		}
		s.mono = append(s.mono, sum/float32(s.channels))
	}
}

func (s *WsolaTimeStretcher) bufLen() int { return len(s.buf[0]) - s.bufHead }

func (s *WsolaTimeStretcher) bufEnd() int64 { return s.bufStart + int64(s.bufLen()) }

func (s *WsolaTimeStretcher) sampleAt(channel int, absoluteIndex int64) float32 {
	index := absoluteIndex - s.bufStart
	if index < 0 {
		return 0
	}
	pos := s.bufHead + int(index)
	if pos < 0 || pos >= len(s.buf[channel]) {
		return 0
	}
	return s.buf[channel][pos]
}

func (s *WsolaTimeStretcher) monoAt(absoluteIndex int64) float32 {
	index := absoluteIndex - s.bufStart
	if index < 0 {
		return 0
	}
	pos := s.bufHead + int(index)
	if pos < 0 || pos >= len(s.mono) {
		return 0
	}
	return s.mono[pos]
}

func (s *WsolaTimeStretcher) process(finalChunk bool) PlanarPcm {
	emitted := s.emptyChunk()
	for {
		searchTarget := int64(math.Round(s.idealPos + s.ha))
		requiredEnd := maxInt64(
			s.grainPos+int64(s.n),
			maxInt64(s.grainPos+int64(s.hs)+int64(s.n), searchTarget+s.searchRadius+int64(s.n)),
		)
		if !finalChunk && s.bufEnd() < requiredEnd {
			break
		}
		if s.grainPos+int64(s.n) > s.bufEnd() {
			break
		}
		s.placeGrain(s.grainPos)
		placedFrame := s.frame
		referenceStart := s.grainPos + int64(s.hs)
		bestDelta := s.findBestDelta(referenceStart, searchTarget)
		s.grainPos = searchTarget + bestDelta
		s.idealPos += s.ha
		s.frame++
		s.collect(placedFrame*s.hs, &emitted)
		s.discardBelow(s.grainPos)
	}
	if finalChunk {
		s.collectAll(&emitted)
	}
	return emitted
}

func (s *WsolaTimeStretcher) placeGrain(position int64) {
	outputAbsolute := s.frame * s.hs
	s.ensureOut(outputAbsolute + s.n)
	base := outputAbsolute - s.outStart
	for channel := 0; channel < s.channels; channel++ {
		for k := 0; k < s.n; k++ {
			sample := s.sampleAt(channel, position+int64(k))
			s.out[channel][base+k] += sample * s.window[k]
		}
	}
	for k := 0; k < s.n; k++ {
		s.winSum[base+k] += s.window[k]
	}
	s.placedAny = true
}

func (s *WsolaTimeStretcher) findBestDelta(referenceStart, target int64) int64 {
	if referenceStart+int64(s.n) > s.bufEnd() {
		return 0
	}
	var referenceEnergy float32
	for k := 0; k < s.n; k++ {
		sample := s.monoAt(referenceStart + int64(k))
		referenceEnergy += sample * sample
	}
	if referenceEnergy == 0 {
		return 0
	}
	bestDelta := int64(0)
	bestScore := float32(math.Inf(-1))
	low := maxInt64(-s.searchRadius, s.bufStart-target)
	high := minInt64(s.searchRadius, s.bufEnd()-int64(s.n)-target)
	for delta := low; delta <= high; delta++ {
		candidateStart := target + delta
		var dot, energy float32
		for k := 0; k < s.n; k++ {
			candidate := s.monoAt(candidateStart + int64(k))
			dot += candidate * s.monoAt(referenceStart+int64(k))
			energy += candidate * candidate
		}
		score := float32(0)
		if energy > 0 {
			score = dot / float32(math.Sqrt(float64(energy)))
		}
		if score > bestScore {
			bestScore = score
			bestDelta = delta
		}
	}
	return bestDelta
}

func growZeroF32(s []float32, n int) []float32 {
	if len(s) >= n {
		return s
	}
	out := make([]float32, n)
	copy(out, s)
	return out
}

func (s *WsolaTimeStretcher) ensureOut(absoluteEnd int) {
	needed := absoluteEnd - s.outStart
	if needed <= len(s.out[0]) {
		return
	}
	nextLen := maxInt(needed, maxInt(len(s.out[0])*2, s.n*4))
	for channel := 0; channel < s.channels; channel++ {
		s.out[channel] = growZeroF32(s.out[channel], nextLen)
	}
	s.winSum = growZeroF32(s.winSum, nextLen)
}

func (s *WsolaTimeStretcher) collect(absoluteEnd int, emitted *PlanarPcm) {
	count := absoluteEnd - s.outStart
	if count <= 0 {
		return
	}
	for channel := 0; channel < s.channels; channel++ {
		for i := 0; i < count; i++ {
			weight := s.winSum[i]
			sample := s.out[channel][i]
			if weight > 1e-6 {
				sample /= weight
			}
			(*emitted)[channel] = append((*emitted)[channel], sample)
		}
		s.out[channel] = append([]float32{}, s.out[channel][count:]...)
	}
	s.winSum = append([]float32{}, s.winSum[count:]...)
	s.outStart = absoluteEnd
}

func (s *WsolaTimeStretcher) collectAll(emitted *PlanarPcm) {
	if !s.placedAny {
		return
	}
	end := (s.frame-1)*s.hs + s.n
	s.collect(end, emitted)
}

func (s *WsolaTimeStretcher) discardBelow(absoluteIndex int64) {
	dropCount := absoluteIndex - s.bufStart
	if dropCount <= 0 {
		return
	}
	head := minInt(int(dropCount), s.bufLen())
	s.bufHead += head
	s.bufStart = absoluteIndex
	if s.bufHead > len(s.buf[0])-s.bufHead {
		for channel := 0; channel < s.channels; channel++ {
			s.buf[channel] = append([]float32{}, s.buf[channel][s.bufHead:]...)
		}
		s.mono = append([]float32{}, s.mono[s.bufHead:]...)
		s.bufHead = 0
	}
}

// AtempoFactors splits a speed into factors accepted by atempo ([0.5, 100]).
// ok=false when more than ATEMPO_MAX_STAGES would be needed.
func AtempoFactors(speed float64) ([]float64, bool) {
	var factors []float64
	remaining := speed
	for remaining > 100 || remaining < 0.5 {
		if len(factors) >= atempoMaxStages {
			return nil, false
		}
		if remaining > 100 {
			factors = append(factors, 100)
			remaining /= 100
		} else {
			factors = append(factors, 0.5)
			remaining /= 0.5
		}
	}
	factors = append(factors, remaining)
	return factors, true
}

// StretchPCMToLength resamples a cached PCM buffer to exactly targetSamples,
// without changing pitch. Uses WSOLA (the atempo filter path stays native).
func StretchPCMToLength(pcm PlanarPcm, targetSamples int) PlanarPcm {
	if targetSamples == 0 {
		return newPlanarPCMChannels(OutputChannels)
	}
	sourceSamples := 0
	if len(pcm) > 0 {
		sourceSamples = len(pcm[0])
	}
	if sourceSamples == 0 {
		out := newPlanarPCMChannels(OutputChannels)
		for c := range out {
			out[c] = make([]float32, targetSamples)
		}
		return out
	}
	if absInt(sourceSamples-targetSamples) <= 1 {
		exact := newPlanarPCMChannels(OutputChannels)
		for c := range exact {
			exact[c] = make([]float32, targetSamples)
			if c < len(pcm) {
				copy(exact[c], pcm[c][:minInt(len(pcm[c]), targetSamples)])
			}
		}
		return exact
	}
	speed := float64(sourceSamples) / float64(targetSamples)
	stretcher := NewWsolaTimeStretcher(OutputSampleRate, OutputChannels, speed, targetSamples)
	chunks := []PlanarPcm{stretcher.Push(pcm), stretcher.Flush()}
	exact := newPlanarPCMChannels(OutputChannels)
	for c := 0; c < OutputChannels; c++ {
		exact[c] = make([]float32, targetSamples)
		written := 0
		for _, chunk := range chunks {
			if c >= len(chunk) {
				continue
			}
			source := chunk[c]
			count := minInt(len(source), targetSamples-written)
			if count > 0 {
				copy(exact[c][written:written+count], source[:count])
				written += count
			}
			if written == targetSamples {
				break
			}
		}
	}
	return exact
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func maxInt64(a, b int64) int64 {
	if a > b {
		return a
	}
	return b
}

func minInt64(a, b int64) int64 {
	if a < b {
		return a
	}
	return b
}
