// Package live ports the pure CPU helpers of crates/compositor/src/live.rs:
// colour parsing, seek/accumulator math, scene clip identity, cursor keys and
// breaks, hold/settle timing and preview render sizing. The live GPU player,
// decoder pool and render thread stay in the native layer.
package live

import (
	"math"
	"strconv"
	"strings"
	"time"

	"windowrec.local/compositor/cursor"
	"windowrec.local/compositor/framegeometry"
	"windowrec.local/compositor/scene"
)

const (
	PrefetchLeadSec   = 0.75
	SettleWindow      = 500 * time.Millisecond
	SettleStep        = 33 * time.Millisecond
	HoldRecomposeStep = 16667 * time.Microsecond
)

// ParseHexColor parses "#rrggbb" or "rrggbb" into RGBA 0..1.
func ParseHexColor(s string) ([4]float32, bool) {
	h := strings.TrimLeft(strings.TrimSpace(s), "#")
	if len(h) != 6 {
		return [4]float32{}, false
	}
	for i := 0; i < 6; i++ {
		if !((h[i] >= '0' && h[i] <= '9') || (h[i] >= 'a' && h[i] <= 'f') || (h[i] >= 'A' && h[i] <= 'F')) {
			return [4]float32{}, false
		}
	}
	r, err1 := strconv.ParseUint(h[0:2], 16, 8)
	g, err2 := strconv.ParseUint(h[2:4], 16, 8)
	b, err3 := strconv.ParseUint(h[4:6], 16, 8)
	if err1 != nil || err2 != nil || err3 != nil {
		return [4]float32{}, false
	}
	return [4]float32{float32(r) / 255, float32(g) / 255, float32(b) / 255, 1}, true
}

// WebcamSeekTime translates a screen source time to the camera time.
func WebcamSeekTime(screenSourceTimeSec, webcamOffsetSec float64) float64 {
	return math.Max(screenSourceTimeSec-webcamOffsetSec, 0)
}

// AnchorAcc is the playback accumulator that puts the clock at t after a frame at pts.
func AnchorAcc(t, pts float64) float64 {
	return math.Max(t-pts, 0)
}

// ShouldDrawWebcam reports whether the PiP box should be drawn.
func ShouldDrawWebcam(webcamPath, screenPath string, decoderIsReal bool) bool {
	return framegeometry.WebcamIsReal(webcamPath, screenPath) && decoderIsReal
}

// ConsumeAcc subtracts elapsed source time from the accumulator; backwards time resets it.
func ConsumeAcc(acc, before, after float64) float64 {
	if after >= before {
		return math.Max(acc-(after-before), 0)
	}
	return 0
}

// SameSourcePath compares paths case-insensitively.
func SameSourcePath(a, b string) bool {
	return strings.EqualFold(a, b)
}

// SceneClipMatches reports whether a clip matches paths and asset offset.
func SceneClipMatches(clip scene.SceneClip, screenPath, webcamPath string, webcamOffsetSec float64) bool {
	return SameSourcePath(clip.ScreenPath, screenPath) &&
		SameSourcePath(clip.WebcamPath, webcamPath) &&
		math.Abs(clip.WebcamOffsetSec-webcamOffsetSec) <= 1e-6
}

// FindSceneClipIndex finds the clip by exact identity, else by paths alone.
func FindSceneClipIndex(s *scene.Scene, screenPath, webcamPath string, webcamOffsetSec float64) (int, bool) {
	for i, clip := range s.Clips {
		if SceneClipMatches(clip, screenPath, webcamPath, webcamOffsetSec) {
			return i, true
		}
	}
	for i, clip := range s.Clips {
		if SameSourcePath(clip.ScreenPath, screenPath) && SameSourcePath(clip.WebcamPath, webcamPath) {
			return i, true
		}
	}
	return 0, false
}

// ResolveSceneClipIndex prefers the requested index when it matches, else falls back.
func ResolveSceneClipIndex(s *scene.Scene, requestedClipIndex int, screenPath, webcamPath string, webcamOffsetSec float64) (int, bool) {
	if requestedClipIndex >= 0 && requestedClipIndex < len(s.Clips) {
		if SceneClipMatches(s.Clips[requestedClipIndex], screenPath, webcamPath, webcamOffsetSec) {
			return requestedClipIndex, true
		}
	}
	return FindSceneClipIndex(s, screenPath, webcamPath, webcamOffsetSec)
}

// CursorKey is the cache key of a clip's cursor track.
func CursorKey(screenPath string, turned bool) string {
	path := screenPath + ".cursor.json"
	if turned {
		return path + "#turned"
	}
	return path
}

// OrientedCursor mirrors the track for a turned clip.
func OrientedCursor(track *cursor.CursorTrack, turned bool) *cursor.CursorTrack {
	if turned {
		return track.Turned()
	}
	return track
}

// Serves reports whether breaks[ ] restarts the spring at the chain's start and nowhere inside.
func Serves(breaks []float32, start, end float32) bool {
	hasStart := false
	for _, b := range breaks {
		if math.Abs(float64(b-start)) < 1e-6 {
			hasStart = true
		}
		if b > start+1e-6 && b < end-1e-6 {
			return false
		}
	}
	return hasStart
}

// CursorBreaksForClip returns the cursor break sets for a clip.
func CursorBreaksForClip(s *scene.Scene, clipIndex int) (scene.CursorBreaks, bool) {
	if s == nil {
		return scene.CursorBreaks{}, false
	}
	return s.CursorBreaks(clipIndex)
}

// ActiveBreaks returns the active break set and chain source window.
func ActiveBreaks(breaks *scene.CursorBreaks) ([]float32, [2]float32) {
	if breaks == nil {
		return []float32{}, [2]float32{float32(math.NaN()), float32(math.NaN())}
	}
	return append([]float32{}, breaks.ActiveSet()...), breaks.Window
}

// SceneForClip returns the scene filtered to a clip window.
func SceneForClip(s *scene.Scene, clipIndex int) *scene.Scene {
	if clipIndex >= 0 && clipIndex < len(s.Clips) {
		clip := s.Clips[clipIndex]
		return s.ForClipWindow(clipIndex, clip.SourceStartSec, clip.SourceEndSec)
	}
	copied := *s
	return &copied
}

// OpenSettleWindow opens a settle window from now.
func OpenSettleWindow(now time.Time) (*time.Time, time.Time) {
	until := now.Add(SettleWindow)
	return &until, now
}

// ShouldSettle reports whether the hold loop should recompose while settling.
func ShouldSettle(now time.Time, settleUntil *time.Time, lastSettle time.Time) bool {
	return settleUntil != nil && now.Before(*settleUntil) && now.Sub(lastSettle) >= SettleStep
}

// HoldClockSec is the hold clock: screen time + acc, capped at clip end, never below screen time.
func HoldClockSec(screenTimeSec, acc float64, clipEndSec *float64) float64 {
	t := screenTimeSec + acc
	if clipEndSec != nil {
		t = math.Min(t, *clipEndSec)
	}
	return math.Max(t, screenTimeSec)
}

// ShouldRecomposeHold reports whether the clock moved past the last composed time at step cadence.
func ShouldRecomposeHold(now, lastCompose time.Time, clockSec, composedSec float64) bool {
	return clockSec > composedSec && now.Sub(lastCompose) >= HoldRecomposeStep
}

// PreviewTransport is the play/pause surface PausedPreviews snapshots.
type PreviewTransport interface {
	Playing() bool
	SetPlaying(bool)
}

// KeyedView pairs a caller identity with a preview transport.
type KeyedView[K comparable] struct {
	Key  K
	View PreviewTransport
}

// PausedPreviews snapshots what every preview was doing before an export paused
// them, so each one gets its own state back.
type PausedPreviews[K comparable] struct {
	wasPlaying []struct {
		key     K
		playing bool
	}
}

// PausePreviews pauses every preview and records its prior play state.
func PausePreviews[K comparable](views []KeyedView[K]) *PausedPreviews[K] {
	p := &PausedPreviews[K]{wasPlaying: make([]struct {
		key     K
		playing bool
	}, 0, len(views))}
	for _, kv := range views {
		p.wasPlaying = append(p.wasPlaying, struct {
			key     K
			playing bool
		}{kv.Key, kv.View.Playing()})
		kv.View.SetPlaying(false)
	}
	return p
}

// Restore restores each snapshot preview found in views; previews born after the
// pause are left untouched, and destroyed previews are simply skipped.
func (p *PausedPreviews[K]) Restore(views []KeyedView[K]) {
	for _, kv := range views {
		for _, snap := range p.wasPlaying {
			if snap.key == kv.Key {
				kv.View.SetPlaying(snap.playing)
				break
			}
		}
	}
}

// NextClipIndex returns the clip that free playback continues with after active.
func NextClipIndex(s *scene.Scene, active int) (int, bool) {
	if active+1 < len(s.Clips) {
		return active + 1, true
	}
	return 0, false
}

// NormalizeRenderSize rounds render dimensions up to even values, at least 2.
func NormalizeRenderSize(w, h uint32) (uint32, uint32) {
	nw := (maxU32(w, 2) + 1) &^ 1
	nh := (maxU32(h, 2) + 1) &^ 1
	return nw, nh
}

// PreviewRenderSize fits the output ratio inside the preview panel (contain, scale<=1).
func PreviewRenderSize(s *scene.Scene, pw, ph uint32) (uint32, uint32) {
	pw, ph = maxU32(pw, 2), maxU32(ph, 2)
	if s == nil {
		return pw, ph
	}
	ow := float64(maxU32(s.Output.Width, 1))
	oh := float64(maxU32(s.Output.Height, 1))
	scale := math.Min(math.Min(float64(pw)/ow, float64(ph)/oh), 1)
	return NormalizeRenderSize(uint32(math.Round(ow*scale)), uint32(math.Round(oh*scale)))
}

func maxU32(a, b uint32) uint32 {
	if a > b {
		return a
	}
	return b
}
