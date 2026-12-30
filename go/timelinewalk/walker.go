package timelinewalk

import "windowrec.local/compositor/regions"

// FrameWalk tells the clip walker what to do with the current frame.
type FrameWalk int

const (
	// FrameContinue adopts the frame and continues.
	FrameContinue FrameWalk = iota
	// FrameEndClip adopts the frame and ends the clip's span early.
	FrameEndClip
	// FrameStopTimeline stops the whole timeline without calling onClipEnd.
	FrameStopTimeline
)

// WalkClipSegments drives a single clip's lifecycle hooks: onClipStart before
// frame 0, emitFrame over speedSegments, then onClipEnd with the produced frame
// count. ok=false when the timeline was stopped early by a frame callback.
func WalkClipSegments(
	clipIndex int,
	sourceEndSec float64,
	speedSegments []regions.SpeedSegment,
	frames *uint64,
	onClipStart func(clipIndex int, sourceEndSec float64, segs []regions.SpeedSegment) error,
	emitFrame func(frames *uint64, segment *regions.SpeedSegment, segmentFrame uint64) (FrameWalk, error),
	onClipEnd func(clipIndex int, sourceEndSec float64, produced uint64, segs []regions.SpeedSegment) error,
) (bool, error) {
	if err := onClipStart(clipIndex, sourceEndSec, speedSegments); err != nil {
		return false, err
	}
	framesBeforeClip := *frames
	for i := range speedSegments {
		segment := &speedSegments[i]
		for segmentFrame := uint64(0); segmentFrame < segment.FrameCount; segmentFrame++ {
			walk, err := emitFrame(frames, segment, segmentFrame)
			if err != nil {
				return false, err
			}
			switch walk {
			case FrameContinue:
				*frames = *frames + 1
			case FrameEndClip:
				goto clipDone
			case FrameStopTimeline:
				return false, nil
			}
		}
	}
clipDone:
	if err := onClipEnd(clipIndex, sourceEndSec, *frames-framesBeforeClip, speedSegments); err != nil {
		return false, err
	}
	return true, nil
}
