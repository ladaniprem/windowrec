package live

import (
	"math"
	"testing"
	"time"

	"windowrec.local/compositor/cursor"
	"windowrec.local/compositor/scene"
)

type fakePreview struct{ playing bool }

func (f *fakePreview) Playing() bool     { return f.playing }
func (f *fakePreview) SetPlaying(v bool) { f.playing = v }

func TestPausedPreviewsSnapshotAndRestore(t *testing.T) {
	// Paused preview stays paused across the export.
	paused := &fakePreview{}
	snap := PausePreviews([]KeyedView[int]{{7, paused}})
	if paused.Playing() {
		t.Error("export must pause the preview")
	}
	snap.Restore([]KeyedView[int]{{7, paused}})
	if paused.Playing() {
		t.Error("paused preview must stay paused after restore")
	}
	// Playing preview gets playback back.
	playing := &fakePreview{playing: true}
	snap2 := PausePreviews([]KeyedView[int]{{1, playing}})
	if playing.Playing() {
		t.Error("preview must be paused for the encode")
	}
	snap2.Restore([]KeyedView[int]{{1, playing}})
	if !playing.Playing() {
		t.Error("playing preview must resume")
	}
	// Each preview restored independently, not by majority.
	a, b := &fakePreview{playing: true}, &fakePreview{}
	snap3 := PausePreviews([]KeyedView[int]{{1, a}, {2, b}})
	snap3.Restore([]KeyedView[int]{{1, a}, {2, b}})
	if !a.Playing() || b.Playing() {
		t.Errorf("independent restore = %v/%v", a.Playing(), b.Playing())
	}
	// Preview born during export keeps its own transport; existing restored.
	existing := &fakePreview{}
	snap4 := PausePreviews([]KeyedView[int]{{1, existing}})
	newborn := &fakePreview{playing: true}
	snap4.Restore([]KeyedView[int]{{1, existing}, {2, newborn}})
	if !newborn.Playing() || existing.Playing() {
		t.Errorf("newborn/existing = %v/%v", newborn.Playing(), existing.Playing())
	}
	// Preview destroyed during export is skipped while survivors restore.
	kept, doomed := &fakePreview{playing: true}, &fakePreview{playing: true}
	snap5 := PausePreviews([]KeyedView[int]{{1, kept}, {2, doomed}})
	snap5.Restore([]KeyedView[int]{{1, kept}})
	if !kept.Playing() {
		t.Error("survivor must restore")
	}
}

func TestParseHexColorAndMathHelpers(t *testing.T) {
	c, ok := ParseHexColor(" #ff0080 ")
	if !ok || c != ([4]float32{1, 0, 128.0 / 255, 1}) {
		t.Errorf("hex colour = %v ok=%v", c, ok)
	}
	for _, bad := range []string{"", "#fff", "#ff00", "#ff008g", "ff00801", "#zzzzzz"} {
		if _, ok := ParseHexColor(bad); ok {
			t.Errorf("%q must fail", bad)
		}
	}
	if WebcamSeekTime(5, 2) != 3 || WebcamSeekTime(1, 2) != 0 {
		t.Error("webcam seek time wrong")
	}
	if AnchorAcc(10, 8) != 2 || AnchorAcc(10, 12) != 0 {
		t.Error("anchor acc wrong")
	}
	if ConsumeAcc(0.5, 1, 1.2) < 0.2999 || ConsumeAcc(0.5, 1, 1.2) > 0.3001 || ConsumeAcc(0.5, 2, 1) != 0 {
		t.Error("consume acc wrong")
	}
	if !ShouldDrawWebcam("cam.mp4", "screen.mp4", true) || ShouldDrawWebcam("", "screen.mp4", true) ||
		ShouldDrawWebcam("screen.mp4", "screen.mp4", true) || ShouldDrawWebcam("cam.mp4", "screen.mp4", false) {
		t.Error("should_draw_webcam wrong")
	}
}

func TestClipMatchingAndCursorHelpers(t *testing.T) {
	s := &scene.Scene{Clips: []scene.SceneClip{
		{ScreenPath: `C:\Rec\A.mp4`, WebcamPath: "cam.mp4", WebcamOffsetSec: 0.1},
		{ScreenPath: `C:\Rec\A.mp4`, WebcamPath: "cam.mp4", WebcamOffsetSec: 0.2},
	}}
	if !SceneClipMatches(s.Clips[0], `c:\rec\a.mp4`, "CAM.MP4", 0.1) {
		t.Error("case/offset match failed")
	}
	if SceneClipMatches(s.Clips[0], `c:\rec\a.mp4`, "CAM.MP4", 0.3) {
		t.Error("different offset must not match")
	}
	if idx, ok := FindSceneClipIndex(s, `c:\rec\a.mp4`, "cam.mp4", 0.5); !ok || idx != 0 {
		t.Errorf("path fallback index = %d ok=%v want 0", idx, ok)
	}
	if idx, ok := ResolveSceneClipIndex(s, 1, `c:\rec\a.mp4`, "cam.mp4", 0.2); !ok || idx != 1 {
		t.Errorf("requested identity = %d ok=%v want 1", idx, ok)
	}
	if idx, ok := ResolveSceneClipIndex(s, 1, `c:\rec\a.mp4`, "cam.mp4", 0.1); !ok || idx != 0 {
		t.Errorf("mismatched request falls back = %d ok=%v want 0", idx, ok)
	}
	if _, ok := ResolveSceneClipIndex(s, 0, "other.mp4", "cam.mp4", 0.1); ok {
		t.Error("unknown clip must fail")
	}

	if got := CursorKey(`C:\Rec\A.mp4`, false); got != `C:\Rec\A.mp4.cursor.json` {
		t.Errorf("cursor key = %q", got)
	}
	if got := CursorKey(`C:\Rec\A.mp4`, true); got != `C:\Rec\A.mp4.cursor.json#turned` {
		t.Errorf("turned cursor key = %q", got)
	}
	tr := cursor.New([]cursor.Sample{{T: 0, X: 0.2, Y: 0.3}, {T: 1, X: 0.2, Y: 0.3}}, nil, nil)
	if OrientedCursor(tr, false) != tr {
		t.Error("unturned cursor must be identity")
	}
	if got := OrientedCursor(tr, true); got == tr || got.SampleCount() != tr.SampleCount() {
		t.Error("turned cursor should return a mirrored track")
	}
	if !Serves([]float32{1, 5}, 1, 3) {
		t.Error("break at start and none inside should serve")
	}
	if Serves([]float32{1, 2}, 1, 3) {
		t.Error("break inside the chain must not serve")
	}
	if Serves([]float32{2}, 1, 3) {
		t.Error("missing start break must not serve")
	}

	// Break lookup for a real scene with a cut.
	s2 := &scene.Scene{
		Clips: []scene.SceneClip{
			{ScreenPath: "a.mp4", SourceStartSec: 0, SourceEndSec: 2},
			{ScreenPath: "a.mp4", SourceStartSec: 2, SourceEndSec: 4},
			{ScreenPath: "a.mp4", SourceStartSec: 4, SourceEndSec: 5},
		},
	}
	br, ok := CursorBreaksForClip(s2, 1)
	if !ok {
		t.Fatal("clip 1 breaks missing")
	}
	active, win := ActiveBreaks(&br)
	if len(active) == 0 || len(win) != 2 {
		t.Errorf("active breaks = %v window %v", active, win)
	}
	none, nanWin := ActiveBreaks(nil)
	if len(none) != 0 || !math.IsNaN(float64(nanWin[0])) || !math.IsNaN(float64(nanWin[1])) {
		t.Errorf("nil breaks = %v %v", none, nanWin)
	}
	filtered := SceneForClip(s2, 1)
	if filtered.ActiveClipIndex != 1 || len(filtered.Clips) != 3 {
		t.Errorf("scene for clip = active %d clips %d", filtered.ActiveClipIndex, len(filtered.Clips))
	}
	fallback := SceneForClip(s2, 99)
	if fallback.ActiveClipIndex != 0 {
		t.Errorf("invalid clip fallback mutated active: %d", fallback.ActiveClipIndex)
	}
}

func TestTimingAndPreviewRenderSize(t *testing.T) {
	now := time.Now()
	until, start := OpenSettleWindow(now)
	if until == nil || !until.After(now) || start != now {
		t.Errorf("settle window = %v %v", until, start)
	}
	if !ShouldSettle(now.Add(40*time.Millisecond), until, now) {
		t.Error("should settle inside window after step")
	}
	if ShouldSettle(now.Add(10*time.Millisecond), until, now.Add(10*time.Millisecond)) {
		t.Error("must wait SettleStep")
	}
	if ShouldSettle(now.Add(time.Second), until, now) {
		t.Error("must stop after window")
	}
	if ShouldSettle(now, nil, now) {
		t.Error("nil window must not settle")
	}
	end := 8.0
	if got := HoldClockSec(5, 2, nil); got != 7 {
		t.Errorf("hold clock = %v want 7", got)
	}
	if got := HoldClockSec(5, 4, &end); got != 8 {
		t.Errorf("hold clock capped = %v want 8", got)
	}
	if got := HoldClockSec(5, -9, &end); got != 5 {
		t.Errorf("hold clock floor = %v want 5", got)
	}
	if !ShouldRecomposeHold(now.Add(20*time.Millisecond), now, 2, 1) {
		t.Error("moved clock at cadence should recompose")
	}
	if ShouldRecomposeHold(now.Add(20*time.Millisecond), now, 1, 1) {
		t.Error("unchanged clock must not recompose")
	}
	if ShouldRecomposeHold(now.Add(10*time.Millisecond), now, 2, 1) {
		t.Error("too soon must not recompose")
	}
	s := &scene.Scene{Clips: []scene.SceneClip{{}, {}}}
	if idx, ok := NextClipIndex(s, 0); !ok || idx != 1 {
		t.Errorf("next clip = %d ok=%v", idx, ok)
	}
	if _, ok := NextClipIndex(s, 1); ok {
		t.Error("no next clip after last")
	}
	if w, h := NormalizeRenderSize(1, 3); w != 2 || h != 4 {
		t.Errorf("normalize = %v x %v want 2x4", w, h)
	}
	if w, h := NormalizeRenderSize(800, 450); w != 800 || h != 450 {
		t.Errorf("normalize even = %v x %v", w, h)
	}
	// No scene: panel size clamped to >=2.
	if w, h := PreviewRenderSize(nil, 1, 0); w != 2 || h != 2 {
		t.Errorf("nil scene preview size = %v x %v", w, h)
	}
	// Scene output 1920x1080 in an 800x800 panel: contain => 800x450.
	sc := &scene.Scene{Output: scene.SceneOutput{Width: 1920, Height: 1080}}
	if w, h := PreviewRenderSize(sc, 800, 800); w != 800 || h != 450 {
		t.Errorf("preview size contain = %v x %v want 800x450", w, h)
	}
	// Never upscales past the output size.
	if w, h := PreviewRenderSize(sc, 4000, 4000); w != 1920 || h != 1080 {
		t.Errorf("preview size cap = %v x %v want 1920x1080", w, h)
	}
	// Odd rounded target normalizes to even.
	sc2 := &scene.Scene{Output: scene.SceneOutput{Width: 1921, Height: 1081}}
	w, h := PreviewRenderSize(sc2, 500, 500)
	if w%2 != 0 || h%2 != 0 {
		t.Errorf("preview size must be normalized even: %v x %v", w, h)
	}
}
