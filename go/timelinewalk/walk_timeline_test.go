package timelinewalk

import (
	"math"
	"os"
	"path/filepath"
	"testing"

	"windowrec.local/compositor/config"
	"windowrec.local/compositor/cursor"
	"windowrec.local/compositor/regions"
	"windowrec.local/compositor/scene"
)

type walkFakeDecoder struct {
	frames      []float64
	idx         int
	has         bool
	duration    float64
	hasDur      bool
	seekCalls   int
	commitCalls int
}

func newWalkDecoder(frames []float64, dur float64, hasDur bool) *walkFakeDecoder {
	d := &walkFakeDecoder{frames: frames, duration: dur, hasDur: hasDur}
	if len(frames) > 0 {
		d.idx, d.has = 0, true
	}
	return d
}

func framesAtFPS(fps int, seconds float64) []float64 {
	n := int(math.Round(seconds * float64(fps)))
	out := make([]float64, n+1)
	for i := range out {
		out[i] = float64(i) / float64(fps)
	}
	return out
}

func (d *walkFakeDecoder) CurFrame() bool { return d.has }
func (d *walkFakeDecoder) CurTimeSec() float64 {
	if !d.has {
		return 0
	}
	return d.frames[d.idx]
}
func (d *walkFakeDecoder) PeekNextTimeSec() (NextFrameTime, error) {
	next := d.idx + 1
	if !d.has || next >= len(d.frames) {
		return Eof(), nil
	}
	return At(d.frames[next]), nil
}
func (d *walkFakeDecoder) CommitPeek() (bool, error) {
	d.commitCalls++
	next := d.idx + 1
	if !d.has || next >= len(d.frames) {
		return false, nil
	}
	d.idx = next
	d.has = true
	return true, nil
}
func (d *walkFakeDecoder) SeekTo(from float64) (bool, error) {
	d.seekCalls++
	for i, f := range d.frames {
		if f >= from {
			d.idx, d.has = i, true
			return true, nil
		}
	}
	return false, nil
}
func (d *walkFakeDecoder) SeekToOrLast(target float64) (bool, error) {
	d.seekCalls++
	if len(d.frames) == 0 {
		return false, nil
	}
	for i, f := range d.frames {
		if f >= target {
			d.idx, d.has = i, true
			return true, nil
		}
	}
	d.idx, d.has = len(d.frames)-1, true
	return true, nil
}
func (d *walkFakeDecoder) AvailableDurationSec() (float64, bool) {
	return d.duration, d.hasDur
}
func (d *walkFakeDecoder) CurFrameHandle() any { return d.idx }

type composeCall struct {
	screen, webcam any
	frame          float32
	cfg            *config.Cfg
}

type walkFakeCompositor struct {
	deterministic  []bool
	hasWebcam      []bool
	scenes         []*scene.Scene
	cursorSets     []*cursor.CursorTrack
	cursorClears   int
	cursorTimes    []*float32
	timelineTimes  []*float32
	programmeTimes []*float32
	composes       []composeCall
}

func (c *walkFakeCompositor) SetSegmentationDeterministic(v bool) {
	c.deterministic = append(c.deterministic, v)
}
func (c *walkFakeCompositor) SetHasWebcam(v bool)             { c.hasWebcam = append(c.hasWebcam, v) }
func (c *walkFakeCompositor) SetScene(s *scene.Scene)         { c.scenes = append(c.scenes, s) }
func (c *walkFakeCompositor) SetCursor(t *cursor.CursorTrack) { c.cursorSets = append(c.cursorSets, t) }
func (c *walkFakeCompositor) ClearCursor()                    { c.cursorClears++ }
func (c *walkFakeCompositor) SetCursorTime(t *float32)        { c.cursorTimes = append(c.cursorTimes, t) }
func (c *walkFakeCompositor) SetTimelineTime(t *float32) {
	c.timelineTimes = append(c.timelineTimes, t)
}
func (c *walkFakeCompositor) SetProgrammeTime(t *float32) {
	c.programmeTimes = append(c.programmeTimes, t)
}
func (c *walkFakeCompositor) ComposeFrame(sf, wf any, frames float32, cfg *config.Cfg) error {
	c.composes = append(c.composes, composeCall{sf, wf, frames, cfg})
	return nil
}

func TestWalkTimelineSingleClipNoScene(t *testing.T) {
	comp := &walkFakeCompositor{}
	cfg := &config.Cfg{MblurN: 1}
	var startCalls []int
	var endCalls []struct {
		idx      int
		produced uint64
	}
	var frameCalls []uint64
	openCount := 0
	p := &WalkTimelineParams{
		Clips:  []ClipSource{{Screen: "s.mp4", Webcam: "", SourceStartSec: 0, SourceEndSec: 1}},
		Cfg:    cfg,
		OutFPS: 30,
		OpenDecoder: func(path string) (ExportDecoder, error) {
			openCount++
			return newWalkDecoder(framesAtFPS(30, 1.2), 1.2, true), nil
		},
		Compositor: comp,
		OnClipStart: func(clip int, _ float64, _ []regions.SpeedSegment) error {
			startCalls = append(startCalls, clip)
			return nil
		},
		OnFrame: func(f uint64) error { frameCalls = append(frameCalls, f); return nil },
		OnClipEnd: func(clip int, _ float64, produced uint64, _ []regions.SpeedSegment) error {
			endCalls = append(endCalls, struct {
				idx      int
				produced uint64
			}{clip, produced})
			return nil
		},
	}
	frames, err := WalkTimeline(p)
	if err != nil {
		t.Fatal(err)
	}
	if frames != 30 {
		t.Errorf("frames = %d want 30", frames)
	}
	if openCount != 2 {
		t.Errorf("open calls = %d want 2 (screen + webcam stand-in decoder)", openCount)
	}
	if len(startCalls) != 1 || len(endCalls) != 1 || endCalls[0].produced != 30 {
		t.Errorf("hooks start=%v end=%+v", startCalls, endCalls)
	}
	if len(frameCalls) != 30 || frameCalls[0] != 0 || frameCalls[29] != 29 {
		t.Errorf("onFrame count=%d first/last %v", len(frameCalls), frameCalls)
	}
	if len(comp.composes) != 30 {
		t.Errorf("composes = %d want 30", len(comp.composes))
	}
	if comp.composes[0].cfg != cfg || comp.composes[0].frame != 0 {
		t.Errorf("compose cfg/frame wrong: %+v", comp.composes[0])
	}
	if len(comp.deterministic) != 2 || !comp.deterministic[0] || comp.deterministic[1] {
		t.Errorf("deterministic toggles = %v", comp.deterministic)
	}
	if len(comp.hasWebcam) != 1 || comp.hasWebcam[0] {
		t.Errorf("hasWebcam = %v want false (empty webcam path)", comp.hasWebcam)
	}
	if len(comp.scenes) != 0 {
		t.Errorf("no scene should set scene: %d", len(comp.scenes))
	}
	if comp.timelineTimes[0] == nil || *comp.timelineTimes[0] != 0 || comp.timelineTimes[len(comp.timelineTimes)-1] != nil {
		t.Errorf("timeline times start/end wrong")
	}
	if comp.programmeTimes[0] == nil || *comp.programmeTimes[0] != 0 || comp.programmeTimes[len(comp.programmeTimes)-1] != nil {
		t.Errorf("programme times start/end wrong")
	}
	// Last composed frame target time = 29/30.
	if comp.composes[29].frame != 29 {
		t.Errorf("last compose frame = %v want 29", comp.composes[29].frame)
	}
}

func TestWalkTimelineReusesDecodersAcrossCuts(t *testing.T) {
	comp := &walkFakeCompositor{}
	openCount := 0
	startClips := []int{}
	ends := []uint64{}
	p := &WalkTimelineParams{
		Clips: []ClipSource{
			{Screen: "a.mp4", SourceStartSec: 0, SourceEndSec: 0.5},
			{Screen: "a.mp4", SourceStartSec: 0.5, SourceEndSec: 1},
		},
		Cfg:    &config.Cfg{},
		OutFPS: 30,
		OpenDecoder: func(path string) (ExportDecoder, error) {
			openCount++
			return newWalkDecoder(framesAtFPS(30, 1.2), 1.2, true), nil
		},
		Compositor: comp,
		OnClipStart: func(clip int, _ float64, _ []regions.SpeedSegment) error {
			startClips = append(startClips, clip)
			return nil
		},
		OnClipEnd: func(_ int, _ float64, produced uint64, _ []regions.SpeedSegment) error {
			ends = append(ends, produced)
			return nil
		},
	}
	frames, err := WalkTimeline(p)
	if err != nil {
		t.Fatal(err)
	}
	if frames != 30 || len(startClips) != 2 || len(ends) != 2 || ends[0] != 15 || ends[1] != 15 {
		t.Errorf("frames=%d starts=%v ends=%v", frames, startClips, ends)
	}
	if openCount != 2 {
		t.Errorf("decoders opened %d times, want 2 total across 2 clips (reused)", openCount)
	}
	if len(comp.hasWebcam) != 2 || comp.hasWebcam[0] || comp.hasWebcam[1] {
		t.Errorf("hasWebcam per clip = %v", comp.hasWebcam)
	}
	if len(comp.composes) != 30 || comp.composes[15].frame != 15 {
		t.Errorf("compose count/index wrong: %d", len(comp.composes))
	}
}

func TestWalkTimelineWebcamEndsBeforeClipStartError(t *testing.T) {
	comp := &walkFakeCompositor{}
	p := &WalkTimelineParams{
		Clips:  []ClipSource{{Screen: "s.mp4", Webcam: "cam.mp4", SourceStartSec: 5, SourceEndSec: 6}},
		Cfg:    &config.Cfg{},
		OutFPS: 30,
		OpenDecoder: func(path string) (ExportDecoder, error) {
			if path == "cam.mp4" {
				return newWalkDecoder(framesAtFPS(30, 0.2), 0.2, true), nil
			}
			return newWalkDecoder(framesAtFPS(30, 10), 10, true), nil
		},
		Compositor:  comp,
		OnClipStart: func(int, float64, []regions.SpeedSegment) error { return nil },
		OnFrame:     func(uint64) error { return nil },
		OnClipEnd:   func(int, float64, uint64, []regions.SpeedSegment) error { return nil },
	}
	_, err := WalkTimeline(p)
	if err == nil {
		t.Fatal("expected camera-ends-before-clip-start error")
	}
	want := "Cannot export clip 1: the camera video ends before this clip starts"
	if len(err.Error()) < len(want) || err.Error()[:len(want)] != want {
		t.Errorf("error = %q want prefix %q", err, want)
	}
	if len(comp.hasWebcam) != 1 || !comp.hasWebcam[0] {
		t.Errorf("hasWebcam = %v want true for a real camera", comp.hasWebcam)
	}
}

func TestWalkTimelineOnlySelectsFrames(t *testing.T) {
	comp := &walkFakeCompositor{}
	var got []uint64
	endCalls := 0
	p := &WalkTimelineParams{
		Clips:  []ClipSource{{Screen: "s.mp4", SourceStartSec: 0, SourceEndSec: 1}},
		Cfg:    &config.Cfg{},
		OutFPS: 30,
		Only:   []uint64{5, 7},
		OpenDecoder: func(path string) (ExportDecoder, error) {
			return newWalkDecoder(framesAtFPS(30, 1.2), 1.2, true), nil
		},
		Compositor:  comp,
		OnClipStart: func(int, float64, []regions.SpeedSegment) error { return nil },
		OnFrame:     func(f uint64) error { got = append(got, f); return nil },
		OnClipEnd: func(int, float64, uint64, []regions.SpeedSegment) error {
			endCalls++
			return nil
		},
	}
	frames, err := WalkTimeline(p)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0] != 5 || got[1] != 7 {
		t.Errorf("only frames = %v want [5 7]", got)
	}
	if len(comp.composes) != 2 {
		t.Errorf("composes = %d want 2", len(comp.composes))
	}
	if frames != 8 {
		t.Errorf("frames after StopTimeline = %d want 8", frames)
	}
	if endCalls != 0 {
		t.Errorf("onClipEnd should be skipped on StopTimeline, got %d", endCalls)
	}
}

func TestWalkTimelineCursorBinding(t *testing.T) {
	dir := t.TempDir()
	screenPath := filepath.Join(dir, "rec.mp4")
	sidecar := screenPath + ".cursor.json"
	if err := os.WriteFile(sidecar, []byte(`{"samples":[{"timeMs":0,"cx":0.1,"cy":0.2},{"timeMs":1000,"cx":0.5,"cy":0.6}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	base := &scene.Scene{
		Clips:  []scene.SceneClip{{ScreenPath: screenPath, SourceStartSec: 0, SourceEndSec: 1}},
		Cursor: scene.SceneCursor{Show: true, Smoothing: 0.5},
	}
	base.Effects.Frame = scene.FrameNone
	comp := &walkFakeCompositor{}
	p := &WalkTimelineParams{
		Clips:  []ClipSource{{Screen: screenPath, SourceStartSec: 0, SourceEndSec: 1}},
		Cfg:    &config.Cfg{},
		OutFPS: 30,
		Scene:  base,
		OpenDecoder: func(path string) (ExportDecoder, error) {
			return newWalkDecoder(framesAtFPS(30, 1.2), 1.2, true), nil
		},
		Compositor:  comp,
		OnClipStart: func(int, float64, []regions.SpeedSegment) error { return nil },
		OnFrame:     func(uint64) error { return nil },
		OnClipEnd:   func(int, float64, uint64, []regions.SpeedSegment) error { return nil },
	}
	frames, err := WalkTimeline(p)
	if err != nil {
		t.Fatal(err)
	}
	if frames != 30 {
		t.Errorf("frames = %d want 30", frames)
	}
	if len(comp.cursorSets) != 1 || comp.cursorSets[0] == nil || comp.cursorSets[0].SampleCount() == 0 {
		t.Errorf("cursor set calls = %d", len(comp.cursorSets))
	}
	if comp.cursorClears != 0 {
		t.Errorf("cursor clears = %d want 0", comp.cursorClears)
	}
	if len(comp.cursorTimes) != 31 { // 30 frames + final nil
		t.Errorf("cursor time calls = %d want 31", len(comp.cursorTimes))
	}
	if comp.cursorTimes[0] == nil || comp.cursorTimes[len(comp.cursorTimes)-1] != nil {
		t.Errorf("cursor times first/last wrong")
	}
	if len(comp.scenes) != 1 || comp.scenes[0] == nil {
		t.Errorf("clip scene not set: %d", len(comp.scenes))
	}
}
