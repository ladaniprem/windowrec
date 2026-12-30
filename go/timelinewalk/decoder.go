package timelinewalk

import "math"

// FrameDecoder is the minimal decoder surface the timeline walk needs.
// The native FFmpeg implementation provides it in the C++ layer.
type FrameDecoder interface {
	// CurFrame reports whether there is a current (non-null) frame.
	CurFrame() bool
	CurTimeSec() float64
	PeekNextTimeSec() (NextFrameTime, error)
	// CommitPeek adopts the peeked frame; ok=false when the frame is null.
	CommitPeek() (bool, error)
	// SeekTo seeks forward to `from` (rounding forward); ok=false when no frame.
	SeekTo(from float64) (bool, error)
	// SeekToOrLast is SeekTo with a fallback to the last frame.
	SeekToOrLast(target float64) (bool, error)
}

// AdvanceDecoderTo moves a decoder to target with hold semantics: keep the last
// frame whose pts <= target. Returns false when the decoder has no frame.
func AdvanceDecoderTo(dec FrameDecoder, target, timelineOffsetSec float64) (bool, error) {
	if !dec.CurFrame() {
		return false, nil
	}
	for {
		next, err := dec.PeekNextTimeSec()
		if err != nil {
			return false, err
		}
		switch FrameStepFor(next, timelineOffsetSec, target) {
		case Hold:
			return true, nil
		case Commit:
			ok, err := dec.CommitPeek()
			if err != nil {
				return false, err
			}
			if !ok {
				return false, nil
			}
		case CommitAndStop:
			ok, err := dec.CommitPeek()
			if err != nil {
				return false, err
			}
			return ok, nil
		}
	}
}

// CatchUp advances a decoder left behind by skipped frames (partial render_frames
// walk) without changing the frame hold semantics would show at target.
func CatchUp(dec FrameDecoder, target, clipStart float64) error {
	if target-dec.CurTimeSec() <= CatchUpDecodeSec {
		return nil
	}
	next, err := dec.PeekNextTimeSec()
	if err != nil {
		return err
	}
	switch next.Kind {
	case 2: // Eof: held frame is already correct
		return nil
	case 0: // At
		if next.At > target {
			return nil
		}
		if _, err := dec.CommitPeek(); err != nil {
			return err
		}
		if target-dec.CurTimeSec() <= CatchUpDecodeSec {
			return nil
		}
	}
	back := float64(CatchUpDecodeSec)
	for {
		from := math.Max(target-back, clipStart)
		ok, err := dec.SeekTo(from)
		if err != nil {
			return err
		}
		if from <= clipStart || (ok && dec.CurTimeSec() <= target) {
			return nil
		}
		back *= 2
	}
}

func landsBy(dec FrameDecoder, from, target float64) (bool, error) {
	ok, err := dec.SeekTo(from)
	if err != nil {
		return false, err
	}
	return ok && dec.CurTimeSec() <= target, nil
}

// SeekClipStart seeks a clip start; holds the preceding frame across a gap via
// look-behind, bounded by holdTailSec at EOF and holeReachSec for interior gaps.
func SeekClipStart(dec FrameDecoder, target, holdTailSec, holeReachSec float64) (bool, error) {
	ok, err := dec.SeekToOrLast(target)
	if err != nil {
		return false, err
	}
	if !ok {
		return false, nil
	}
	current := dec.CurTimeSec()
	if accepted, known := AcceptsClipStart(current, target, holdTailSec); known {
		if !accepted && target-current <= holeReachSec+1e-6 {
			next, err := dec.PeekNextTimeSec()
			if err != nil {
				return false, err
			}
			return next.Kind == 0 && next.At > target, nil
		}
		return accepted, nil
	}
	return SeekBeforeGap(dec, target, holeReachSec)
}

// SeekBeforeGap recovers a preceding frame after an indexed seek lands beyond an
// interior gap, then advances with hold semantics.
func SeekBeforeGap(dec FrameDecoder, target, holeReachSec float64) (bool, error) {
	hi := target
	back := float64(ClipStartTailToleranceSec)
	for {
		from := math.Max(target-back, 0)
		lands, err := landsBy(dec, from, target)
		if err != nil {
			return false, err
		}
		if lands {
			lo := from
			for hi-lo > ClipStartTailToleranceSec {
				mid := (lo + hi) / 2
				l, err := landsBy(dec, mid, target)
				if err != nil {
					return false, err
				}
				if l {
					lo = mid
				} else {
					hi = mid
				}
			}
			if _, err := dec.SeekTo(lo); err != nil {
				return false, err
			}
			return AdvanceDecoderTo(dec, target, 0)
		}
		hi = from
		wider, ok := NextLookBehind(back, from, holeReachSec)
		if !ok {
			break
		}
		back = wider
	}
	first, err := dec.SeekTo(0)
	if err != nil {
		return false, err
	}
	return first && dec.CurTimeSec() > target, nil
}
