// Speed regions and clocks, ported from crates/compositor/src/regions.rs
// (speed_segments_for_window, speed_at, ProgrammeClock, ScreenClock).
package regions

import (
	"math"
	"sort"

	"windowrec.local/compositor/scene"
)

// SpeedFrameEpsilonSec is the shared video/audio frame quantization epsilon.
const SpeedFrameEpsilonSec = 0.001

const minSpeedSegmentSec = 0.0001

// SpeedSegment is one contiguous span of a clip window with a constant speed.
type SpeedSegment struct {
	StartSec       float64
	EndSec         float64
	Speed          float64
	OutputStartSec float64
	FirstFrame     uint64
	FrameCount     uint64
}

// OutputEndSec is the continuous programme time at the span's end.
func (s SpeedSegment) OutputEndSec() float64 {
	return s.OutputStartSec + (s.EndSec-s.StartSec)/s.Speed
}

// SourceTime returns the source time of the i-th frame of the span: where the
// programme grid places it.
func (s SpeedSegment) SourceTime(i uint64, fps float64) float64 {
	programmeSec := float64(s.FirstFrame+i) / fps
	return math.Max(s.StartSec+(programmeSec-s.OutputStartSec)*s.Speed, s.StartSec)
}

func framesDue(t, fps float64) uint64 {
	v := math.Ceil((t - SpeedFrameEpsilonSec) * fps)
	if v <= 0 {
		return 0
	}
	return uint64(v)
}

func pushSpeedSegment(spans *[]SpeedSegment, startSec, endSec, speed float64, outputSec *float64, fps float64) {
	duration := endSec - startSec
	if duration <= minSpeedSegmentSec {
		return
	}
	outputStart := *outputSec
	*outputSec += duration / speed
	first := framesDue(outputStart, fps)
	next := framesDue(*outputSec, fps)
	count := uint64(0)
	if next > first {
		count = next - first
	}
	*spans = append(*spans, SpeedSegment{
		StartSec: startSec, EndSec: endSec, Speed: speed,
		OutputStartSec: outputStart, FirstFrame: first, FrameCount: count,
	})
}

// SpeedSegmentsForWindow splits the kept window into contiguous spans; outside
// regions the speed is 1x.
func SpeedSegmentsForWindow(regions []scene.SceneSpeedRegion, sourceStartSec, sourceEndSec, outputStartSec, fps float64) []SpeedSegment {
	if sourceEndSec <= sourceStartSec || !isFinite(fps) || fps <= 0 {
		return nil
	}
	var overlapping []scene.SceneSpeedRegion
	for _, r := range regions {
		if r.StartSec < sourceEndSec && r.EndSec > sourceStartSec {
			overlapping = append(overlapping, r)
		}
	}
	sort.SliceStable(overlapping, func(i, j int) bool { return overlapping[i].StartSec < overlapping[j].StartSec })
	var spans []SpeedSegment
	outputSec := outputStartSec
	cursor := sourceStartSec
	for _, region := range overlapping {
		start := math.Max(math.Max(region.StartSec, sourceStartSec), cursor)
		end := math.Min(region.EndSec, sourceEndSec)
		if end <= start {
			continue
		}
		if start > cursor {
			pushSpeedSegment(&spans, cursor, start, 1.0, &outputSec, fps)
		}
		speed := 1.0
		if isFinite(region.Speed) && region.Speed > 0 {
			speed = region.Speed
		}
		pushSpeedSegment(&spans, start, end, speed, &outputSec, fps)
		cursor = end
	}
	if cursor < sourceEndSec {
		pushSpeedSegment(&spans, cursor, sourceEndSec, 1.0, &outputSec, fps)
	}
	return spans
}

// SpeedAt returns the active speed multiplier at absolute source time t for
// activeClipIndex. 1.0 outside any region.
func SpeedAt(regions []scene.SceneSpeedRegion, activeClipIndex int, t float64) float64 {
	for _, r := range regions {
		belongs := true
		if r.ClipIndex != nil {
			belongs = *r.ClipIndex == activeClipIndex
		}
		if belongs && t >= r.StartSec && t < r.EndSec {
			if isFinite(r.Speed) && r.Speed > 0 {
				return r.Speed
			}
			return 1.0
		}
	}
	return 1.0
}

// ProgrammeClock maps clip source time to output programme time.
type ProgrammeClock struct {
	framesBefore uint64
	segments     []SpeedSegment
	fps          float64
}

// ProgrammeClockForClip builds the clock for clipIndex; ok is false if the index
// is out of range or fps is unusable.
func ProgrammeClockForClip(s *scene.Scene, clipIndex int, fps float64) (*ProgrammeClock, bool) {
	if !isFinite(fps) || fps <= 0 || clipIndex < 0 || clipIndex >= len(s.Clips) {
		return nil, false
	}
	segmentsOf := func(i int, outputStart float64) []SpeedSegment {
		clip := s.Clips[i]
		var regions []scene.SceneSpeedRegion
		for _, r := range s.SpeedRegions {
			if r.ClipIndex == nil || *r.ClipIndex == i {
				regions = append(regions, r)
			}
		}
		return SpeedSegmentsForWindow(regions, clip.SourceStartSec, clip.SourceEndSec, outputStart, fps)
	}
	outputSec := 0.0
	for i := 0; i < clipIndex; i++ {
		if segs := segmentsOf(i, outputSec); len(segs) > 0 {
			outputSec = segs[len(segs)-1].OutputEndSec()
		}
	}
	return &ProgrammeClock{
		framesBefore: framesDue(outputSec, fps),
		segments:     segmentsOf(clipIndex, outputSec),
		fps:          fps,
	}, true
}

// At returns programme time at sourceSec, clamped to the clip window.
func (c *ProgrammeClock) At(sourceSec float64) float64 {
	frames := c.framesBefore
	for _, s := range c.segments {
		next := s.FirstFrame + s.FrameCount
		if sourceSec < s.EndSec {
			k := (s.OutputStartSec + math.Max(sourceSec-s.StartSec, 0)/s.Speed) * c.fps
			lo, hi := float64(s.FirstFrame), float64(next)
			if k < lo {
				k = lo
			}
			if k > hi {
				k = hi
			}
			return k / c.fps
		}
		frames = next
	}
	return float64(frames) / c.fps
}

// ScreenClock is the viewer-facing clock: integral of dt/speed, continuous.
type ScreenClock struct {
	spans [][3]float64 // (start, end, speed), sorted and disjoint
}

// NewScreenClock builds the clock for clipIndex with the same membership rule
// as SpeedAt.
func NewScreenClock(regions []scene.SceneSpeedRegion, clipIndex int) ScreenClock {
	var spans [][3]float64
	for _, r := range regions {
		if r.ClipIndex != nil && *r.ClipIndex != clipIndex {
			continue
		}
		speed := 1.0
		if isFinite(r.Speed) && r.Speed > 0 {
			speed = r.Speed
		}
		spans = append(spans, [3]float64{r.StartSec, r.EndSec, speed})
	}
	sort.SliceStable(spans, func(i, j int) bool { return spans[i][0] < spans[j][0] })
	coveredTo := math.Inf(-1)
	out := spans[:0]
	for _, sp := range spans {
		start := math.Max(sp[0], coveredTo)
		if sp[1] > start {
			sp[0] = start
			out = append(out, sp)
			coveredTo = sp[1]
		}
	}
	return ScreenClock{spans: out}
}

// At returns screen time at source time t, in seconds.
func (c ScreenClock) At(t float32) float32 {
	tf := float64(t)
	screen := tf
	for _, sp := range c.spans {
		start, end, speed := sp[0], sp[1], sp[2]
		if tf <= start {
			break
		}
		screen -= (math.Min(tf, end) - start) * (1.0 - 1.0/speed)
	}
	return float32(screen)
}

// SourceAt is the inverse of At: source time shown at screen time screen.
func (c ScreenClock) SourceAt(screen float32) float32 {
	sc := float64(screen)
	lead := 0.0
	for _, sp := range c.spans {
		start, end, speed := sp[0], sp[1], sp[2]
		screenStart := start - lead
		if sc <= screenStart {
			break
		}
		screenEnd := screenStart + (end-start)/speed
		if sc < screenEnd {
			return float32(start + (sc-screenStart)*speed)
		}
		lead += (end - start) * (1.0 - 1.0/speed)
	}
	return float32(sc + lead)
}

func isFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}
