package timelinewalk

import (
	"fmt"
	"math"
	"sort"

	"windowrec.local/compositor/config"
	"windowrec.local/compositor/cursor"
	"windowrec.local/compositor/framegeometry"
	"windowrec.local/compositor/live"
	"windowrec.local/compositor/regions"
	"windowrec.local/compositor/scene"
)

// ClipSource is one timeline clip passed to the composited export walk.
type ClipSource struct {
	Screen          string
	Webcam          string
	SourceStartSec  float64
	SourceEndSec    float64
	WebcamOffsetSec float64
	HasAudio        bool
}

// ExportDecoder is a FrameDecoder with duration and frame handle access.
type ExportDecoder interface {
	FrameDecoder
	AvailableDurationSec() (float64, bool)
	CurFrameHandle() any
}

// Compositor is the compositor surface walk_timeline drives.
type Compositor interface {
	SetSegmentationDeterministic(bool)
	SetHasWebcam(bool)
	SetScene(*scene.Scene)
	SetCursor(*cursor.CursorTrack)
	ClearCursor()
	SetCursorTime(*float32)
	SetTimelineTime(*float32)
	SetProgrammeTime(*float32)
	ComposeFrame(screen, webcam any, frames float32, cfg *config.Cfg) error
}

// WalkTimelineParams bundles walk_timeline arguments.
type WalkTimelineParams struct {
	Clips       []ClipSource
	Cfg         *config.Cfg
	OutFPS      int32
	Scene       *scene.Scene
	ScreenDecs  map[string]ExportDecoder
	WebcamDecs  map[string]ExportDecoder
	Only        []uint64
	OpenDecoder func(path string) (ExportDecoder, error)
	Compositor  Compositor
	OnClipStart func(clipIndex int, sourceEndSec float64, segs []regions.SpeedSegment) error
	OnFrame     func(frameIndex uint64) error
	OnClipEnd   func(clipIndex int, sourceEndSec float64, produced uint64, segs []regions.SpeedSegment) error
}

func ptr32(v float32) *float32 { return &v }

type cachedCursor struct {
	rawKey string
	breaks []float32
	track  *cursor.CursorTrack
}

func floatSlicesEqual(a, b []float32) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func binarySearchU64(list []uint64, value uint64) bool {
	i := sort.Search(len(list), func(i int) bool { return list[i] >= value })
	return i < len(list) && list[i] == value
}

// WalkTimeline drives the composited multiclip timeline: clip iteration, decoder
// reuse, availability clamping, per-clip scene windowing, clip-start seeks, cursor
// binding, speed segments and hold-semantic decoder advancement by output frame.
func WalkTimeline(p *WalkTimelineParams) (uint64, error) {
	comp := p.Compositor
	comp.SetSegmentationDeterministic(true)
	screenDecs := p.ScreenDecs
	if screenDecs == nil {
		screenDecs = map[string]ExportDecoder{}
	}
	webcamDecs := p.WebcamDecs
	if webcamDecs == nil {
		webcamDecs = map[string]ExportDecoder{}
	}
	openDecoder := p.OpenDecoder
	if openDecoder == nil {
		return 0, fmt.Errorf("no decoder factory supplied")
	}
	var baseScene *scene.Scene = p.Scene
	cursorEnabled := baseScene != nil
	cursorSmoothing := float32(0)
	if baseScene != nil {
		cursorSmoothing = baseScene.Cursor.Smoothing
	}
	var cursorTracks []cachedCursor
	rawCursorTracks := map[string]*cursor.CursorTrack{}
	rawCursorLoaded := map[string]bool{}
	var activeRaw string
	var activeBreaks []float32
	activeSet := false

	var frames uint64
	programmeSec := 0.0
	only := p.Only
	onlyEnabled := p.Only != nil
	var onlyLast uint64
	if onlyEnabled && len(only) > 0 {
		onlyLast = only[len(only)-1]
	}
	onClipStart := p.OnClipStart
	if onClipStart == nil {
		onClipStart = func(int, float64, []regions.SpeedSegment) error { return nil }
	}
	onFrame := p.OnFrame
	if onFrame == nil {
		onFrame = func(uint64) error { return nil }
	}
	onClipEnd := p.OnClipEnd
	if onClipEnd == nil {
		onClipEnd = func(int, float64, uint64, []regions.SpeedSegment) error { return nil }
	}

clipsLoop:
	for clipIndex, clip := range p.Clips {
		if onlyEnabled && (len(only) == 0 || frames > onlyLast) {
			break
		}
		hasCamera := framegeometry.WebcamIsReal(clip.Webcam, clip.Screen)
		comp.SetHasWebcam(hasCamera)
		webcamKey := clip.Screen
		if hasCamera {
			webcamKey = clip.Webcam
		}
		if _, ok := screenDecs[clip.Screen]; !ok {
			dec, err := openDecoder(clip.Screen)
			if err != nil {
				return frames, err
			}
			screenDecs[clip.Screen] = dec
		}
		if _, ok := webcamDecs[webcamKey]; !ok {
			dec, err := openDecoder(webcamKey)
			if err != nil {
				return frames, err
			}
			webcamDecs[webcamKey] = dec
		}
		sdec := screenDecs[clip.Screen]
		wdec := webcamDecs[webcamKey]
		screenAvail, hasScreenAvail := sdec.AvailableDurationSec()
		webcamAvail, hasWebcamAvail := wdec.AvailableDurationSec()
		if hasCamera && hasWebcamAvail && webcamAvail+clip.WebcamOffsetSec+ClipStartTailToleranceSec < clip.SourceStartSec {
			return frames, fmt.Errorf("Cannot export clip %d: the camera video ends before this clip starts. Record the camera again or remove its track before exporting.", clipIndex+1)
		}
		sourceEndSec := clip.SourceEndSec
		if hasScreenAvail && screenAvail < sourceEndSec {
			sourceEndSec = screenAvail
		}
		if sourceEndSec <= clip.SourceStartSec {
			continue
		}
		var clipScene *scene.Scene
		if baseScene != nil {
			clipScene = baseScene.ForClipWindow(clipIndex, clip.SourceStartSec, sourceEndSec)
		}
		var speedRegions []scene.SceneSpeedRegion
		if clipScene != nil {
			speedRegions = clipScene.SpeedRegions
		}
		speedSegments := regions.SpeedSegmentsForWindow(speedRegions, clip.SourceStartSec, sourceEndSec, programmeSec, float64(p.OutFPS))
		turned := clipScene != nil && clipScene.ScreenTurned()
		if clipScene != nil {
			comp.SetScene(clipScene)
		}

		screenHoldTail := float64(ClipStartTailToleranceSec)
		if hasScreenAvail && screenAvail > clip.SourceStartSec {
			screenHoldTail = math.Inf(1)
		}
		ok, err := SeekClipStart(sdec, clip.SourceStartSec, screenHoldTail, screenHoldTail)
		if err != nil {
			return frames, fmt.Errorf("Cannot export clip %d: could not read the screen video: %w", clipIndex+1, err)
		}
		if !ok {
			return frames, fmt.Errorf("Cannot export clip %d: the screen video has no readable frame at the clip's start.", clipIndex+1)
		}
		webcamStart := clip.SourceStartSec
		if hasCamera {
			webcamStart = math.Max(clip.SourceStartSec-clip.WebcamOffsetSec, 0)
		}
		webcamHoldTail, webcamHoleReach := screenHoldTail, screenHoldTail
		if hasCamera {
			webcamHoldTail, webcamHoleReach = float64(ClipStartTailToleranceSec), math.Inf(1)
		}
		ok, err = SeekClipStart(wdec, webcamStart, webcamHoldTail, webcamHoleReach)
		if err != nil || !ok {
			if hasCamera {
				if err != nil {
					return frames, fmt.Errorf("Cannot export clip %d: the camera video has no readable frame at the clip's start: %w", clipIndex+1, err)
				}
				return frames, fmt.Errorf("Cannot export clip %d: the camera video has no readable frame at the clip's start. Record the camera again or remove its track before exporting.", clipIndex+1)
			}
			if err != nil {
				return frames, fmt.Errorf("Cannot export clip %d: could not read the screen video: %w", clipIndex+1, err)
			}
			return frames, fmt.Errorf("Cannot export clip %d: the screen video has no readable frame at the clip's start.", clipIndex+1)
		}

		if cursorEnabled {
			rawKey := live.CursorKey(clip.Screen, turned)
			var breaks []float32
			if br, ok := baseScene.CursorBreaks(clipIndex); ok {
				breaks = append([]float32{}, br.ActiveSet()...)
			}
			if !activeSet || activeRaw != rawKey || !floatSlicesEqual(activeBreaks, breaks) {
				cachedIdx := -1
				for i := range cursorTracks {
					if cursorTracks[i].rawKey == rawKey && floatSlicesEqual(cursorTracks[i].breaks, breaks) {
						cachedIdx = i
						break
					}
				}
				var entry *cachedCursor
				if cachedIdx >= 0 {
					e := cursorTracks[cachedIdx]
					cursorTracks = append(cursorTracks[:cachedIdx], cursorTracks[cachedIdx+1:]...)
					entry = &e
				} else {
					if !rawCursorLoaded[rawKey] {
						path := clip.Screen + ".cursor.json"
						if raw, err := cursor.Load(path, 0, 24*3600); err == nil {
							rawCursorTracks[rawKey] = raw
						} else {
							rawCursorTracks[rawKey] = nil
						}
						rawCursorLoaded[rawKey] = true
					}
					raw := rawCursorTracks[rawKey]
					if raw != nil {
						rawForClip := raw
						if turned {
							rawForClip = raw.Turned()
						}
						if len(cursorTracks) == 2 {
							cursorTracks = cursorTracks[:len(cursorTracks)-1]
						}
						track := rawForClip.SmoothedWithBreaks(cursorSmoothing, breaks)
						entry = &cachedCursor{rawKey: rawKey, breaks: append([]float32{}, breaks...), track: track}
					}
				}
				if entry != nil {
					comp.SetCursor(entry.track)
					cursorTracks = append([]cachedCursor{*entry}, cursorTracks...)
					activeRaw = rawKey
					activeBreaks = append([]float32{}, breaks...)
					activeSet = true
				} else {
					comp.ClearCursor()
					comp.SetCursorTime(nil)
					activeSet = false
					activeRaw = ""
					activeBreaks = nil
				}
			}
		}

		framesBeforeClip := frames
		framesLocal := &frames
		keepWalking, err := WalkClipSegments(clipIndex, sourceEndSec, speedSegments, framesLocal, onClipStart,
			func(_ *uint64, segment *regions.SpeedSegment, segmentFrame uint64) (FrameWalk, error) {
				f := *framesLocal
				targetSourceTime := segment.SourceTime(segmentFrame, float64(p.OutFPS))
				if onlyEnabled {
					if len(only) == 0 || f > onlyLast {
						return FrameStopTimeline, nil
					}
					if !binarySearchU64(only, f) {
						return FrameContinue, nil
					}
					if err := CatchUp(sdec, targetSourceTime, clip.SourceStartSec); err != nil {
						return FrameContinue, err
					}
					if err := CatchUp(wdec, targetSourceTime-clip.WebcamOffsetSec, math.Max(clip.SourceStartSec-clip.WebcamOffsetSec, 0)); err != nil {
						return FrameContinue, err
					}
				}
				ok, err := AdvanceDecoderTo(sdec, targetSourceTime, 0)
				if err != nil {
					return FrameContinue, err
				}
				if !ok {
					return FrameEndClip, nil
				}
				ok, err = AdvanceDecoderTo(wdec, targetSourceTime, clip.WebcamOffsetSec)
				if err != nil {
					return FrameContinue, err
				}
				if !ok {
					return FrameEndClip, nil
				}
				if !sdec.CurFrame() || !wdec.CurFrame() {
					return FrameEndClip, nil
				}
				comp.SetTimelineTime(ptr32(float32(targetSourceTime)))
				comp.SetProgrammeTime(ptr32(float32(float64(f) / float64(p.OutFPS))))
				if cursorEnabled && activeSet {
					comp.SetCursorTime(ptr32(float32(targetSourceTime)))
				}
				if err := comp.ComposeFrame(sdec.CurFrameHandle(), wdec.CurFrameHandle(), float32(f), p.Cfg); err != nil {
					return FrameContinue, err
				}
				if err := onFrame(f); err != nil {
					return FrameContinue, err
				}
				return FrameContinue, nil
			}, onClipEnd)
		if err != nil {
			return frames, err
		}
		if !keepWalking {
			break clipsLoop
		}
		var planned uint64
		for _, seg := range speedSegments {
			planned += seg.FrameCount
		}
		if len(speedSegments) > 0 {
			if frames-framesBeforeClip == planned {
				programmeSec = speedSegments[len(speedSegments)-1].OutputEndSec()
			} else {
				programmeSec = float64(frames) / float64(p.OutFPS)
			}
		}
	}
	comp.SetCursorTime(nil)
	comp.SetTimelineTime(nil)
	comp.SetProgrammeTime(nil)
	comp.SetSegmentationDeterministic(false)
	return frames, nil
}
