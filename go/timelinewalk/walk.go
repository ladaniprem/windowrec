// Package timelinewalk ports the pure decision helpers of
// crates/compositor/src/timeline_walk.rs (hold-semantics frame step, container
// duration cover, clip-start acceptance, look-behind growth). The decoder loop
// itself stays in the native FFmpeg layer.
package timelinewalk

import "math"

// ClipStartTailToleranceSec bounds how far past the last frame a hold may reach.
const ClipStartTailToleranceSec = 0.5

// CatchUpDecodeSec is the catch-up decode window.
const CatchUpDecodeSec = 2.0

// NextFrameTime is what the decoder knows about the next frame without adopting it.
type NextFrameTime struct {
	Kind int // 0 = At, 1 = Unknown, 2 = Eof
	At   float64
}

// Constructors for NextFrameTime.
func At(t float64) NextFrameTime { return NextFrameTime{Kind: 0, At: t} }
func Unknown() NextFrameTime     { return NextFrameTime{Kind: 1} }
func Eof() NextFrameTime         { return NextFrameTime{Kind: 2} }

// FrameStep is what the advance loop should do with the pending frame.
type FrameStep int

const (
	// Commit adopts the frame and keeps looking.
	Commit FrameStep = iota
	// CommitAndStop adopts the frame and stops (the Unknown case).
	CommitAndStop
	// Hold adopts nothing: keep the current frame.
	Hold
)

// FrameStepFor is the pure hold-semantics decision. offsetSec puts the pts back
// in the target frame of reference (webcam + offset = screen).
func FrameStepFor(next NextFrameTime, offsetSec, targetSec float64) FrameStep {
	switch next.Kind {
	case 2: // Eof: hold the last known frame
		return Hold
	case 1: // Unknown: one honest frame step then hand back
		return CommitAndStop
	default:
		// `>` not `>=`: a frame whose pts equals target exactly is due.
		if next.At+offsetSec > targetSec {
			return Hold
		}
		return Commit
	}
}

// CoverContainerDuration returns the longer of the stream duration and the
// container duration (in microseconds; <= 0 means unknown).
func CoverContainerDuration(streamSec *float64, containerUs int64) *float64 {
	var container *float64
	if containerUs > 0 {
		s := float64(containerUs) / 1_000_000.0
		if !math.IsNaN(s) && !math.IsInf(s, 0) && s > 0 {
			container = &s
		}
	}
	switch {
	case streamSec != nil && container != nil:
		v := math.Max(*streamSec, *container)
		return &v
	case streamSec != nil:
		v := *streamSec
		return &v
	case container != nil:
		v := *container
		return &v
	default:
		return nil
	}
}

// AcceptsClipStart reports whether the frame a clip-start seek landed on
// (current) can stand in at target, or ok=false when only the first frame can
// tell. holdTailSec is how far past the last frame the hold may reach.
func AcceptsClipStart(current, target, holdTailSec float64) (bool, bool) {
	if current <= target && target-current <= holdTailSec+1e-6 {
		return true, true
	}
	if math.Abs(target-current) <= ClipStartTailToleranceSec+1e-6 {
		return true, true
	}
	if current <= target {
		return false, true
	}
	return false, false
}

// NextLookBehind returns how far before a clip start the next look-behind
// reaches, or ok=false once the previous window already reached holeReachSec
// or the stream start.
func NextLookBehind(back, from, holeReachSec float64) (float64, bool) {
	if from <= 0 || back >= holeReachSec {
		return 0, false
	}
	return math.Min(back*2, holeReachSec), true
}
