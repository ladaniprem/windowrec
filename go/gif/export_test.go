package gif

import (
	"bytes"
	"errors"
	"image/color"
	"image/gif"
	"math"
	"os"
	"path/filepath"
	"testing"

	"windowrec.local/compositor/config"
	"windowrec.local/compositor/cursor"
	"windowrec.local/compositor/exportcontrol"
	"windowrec.local/compositor/scene"
	"windowrec.local/compositor/timelinewalk"
)

type gifFakeDecoder struct {
	frames []float64
	idx    int
	has    bool
	hasDur bool
	dur    float64
}

func newGifDecoder(fps int, seconds float64, dur float64) *gifFakeDecoder {
	n := int(math.Round(seconds * float64(fps)))
	frames := make([]float64, n+1)
	for i := range frames {
		frames[i] = float64(i) / float64(fps)
	}
	return &gifFakeDecoder{frames: frames, idx: 0, has: true, hasDur: true, dur: dur}
}
func (d *gifFakeDecoder) CurFrame() bool { return d.has }
func (d *gifFakeDecoder) CurTimeSec() float64 {
	return d.frames[d.idx]
}
func (d *gifFakeDecoder) PeekNextTimeSec() (timelinewalk.NextFrameTime, error) {
	if d.idx+1 >= len(d.frames) {
		return timelinewalk.Eof(), nil
	}
	return timelinewalk.At(d.frames[d.idx+1]), nil
}
func (d *gifFakeDecoder) CommitPeek() (bool, error) {
	if d.idx+1 >= len(d.frames) {
		return false, nil
	}
	d.idx++
	return true, nil
}
func (d *gifFakeDecoder) SeekTo(from float64) (bool, error) {
	for i, f := range d.frames {
		if f >= from {
			d.idx = i
			return true, nil
		}
	}
	return false, nil
}
func (d *gifFakeDecoder) SeekToOrLast(target float64) (bool, error) {
	if len(d.frames) == 0 {
		return false, nil
	}
	for i, f := range d.frames {
		if f >= target {
			d.idx = i
			return true, nil
		}
	}
	d.idx = len(d.frames) - 1
	return true, nil
}
func (d *gifFakeDecoder) AvailableDurationSec() (float64, bool) { return d.dur, d.hasDur }
func (d *gifFakeDecoder) CurFrameHandle() any                   { return d.idx }

type gifFakeCompositor struct {
	width, height uint32
	frames        [][]byte
	composed      int
}

func (c *gifFakeCompositor) SetSegmentationDeterministic(bool) {}
func (c *gifFakeCompositor) SetHasWebcam(bool)                 {}
func (c *gifFakeCompositor) SetScene(*scene.Scene)             {}
func (c *gifFakeCompositor) SetCursor(*cursor.CursorTrack)     {}
func (c *gifFakeCompositor) ClearCursor()                      {}
func (c *gifFakeCompositor) SetCursorTime(*float32)            {}
func (c *gifFakeCompositor) SetTimelineTime(*float32)          {}
func (c *gifFakeCompositor) SetProgrammeTime(*float32)         {}
func (c *gifFakeCompositor) ComposeFrame(any, any, float32, *config.Cfg) error {
	c.composed++
	return nil
}
func (c *gifFakeCompositor) Readback() (uint32, uint32, []byte, error) {
	idx := c.composed - 1
	if idx < 0 {
		idx = 0
	}
	if idx >= len(c.frames) {
		idx = len(c.frames) - 1
	}
	return c.width, c.height, append([]byte{}, c.frames[idx]...), nil
}

func solidRGBA(w, h uint32, c color.NRGBA) []byte {
	out := make([]byte, w*h*4)
	for i := 0; i < int(w*h); i++ {
		out[i*4], out[i*4+1], out[i*4+2], out[i*4+3] = c.R, c.G, c.B, c.A
	}
	return out
}

func gifParams(w, h, fps uint32, loop *uint16, dither bool) GifExportParams {
	return GifExportParams{Width: &w, Height: &h, FPS: &fps, LoopCount: loop, Dither: dither}
}

func gifTestSetup(t *testing.T, width, height uint32, frames [][]byte) (*gifFakeCompositor, *ExportGifParams) {
	t.Helper()
	comp := &gifFakeCompositor{width: width, height: height, frames: frames}
	params := gifParams(width, height, 10, nil, false)
	p := &ExportGifParams{
		Clips:      []timelinewalk.ClipSource{{Screen: "s.mp4", SourceStartSec: 0, SourceEndSec: float64(len(frames)) / 10}},
		OutPath:    filepath.Join(t.TempDir(), "out.gif"),
		Cfg:        &config.Cfg{},
		Params:     params,
		Compositor: comp,
		Readback:   comp.Readback,
		OpenDecoder: func(path string) (timelinewalk.ExportDecoder, error) {
			return newGifDecoder(10, float64(len(frames)+2)/10, 10), nil
		},
	}
	return comp, p
}

func TestExportGifBasicFramesAndStats(t *testing.T) {
	const w, h = 4, 3
	red := solidRGBA(w, h, color.NRGBA{R: 255, A: 255})
	green := solidRGBA(w, h, color.NRGBA{G: 255, A: 255})
	_, p := gifTestSetup(t, w, h, [][]byte{red, green})
	var progress []uint64
	p.Progress = func(n uint64) { progress = append(progress, n) }
	stats, err := ExportGif(p)
	if err != nil {
		t.Fatal(err)
	}
	if stats.Frames != 2 {
		t.Errorf("frames = %d want 2", stats.Frames)
	}
	if math.Abs(stats.VideoDurationS-0.2) > 1e-6 {
		t.Errorf("video duration = %v want 0.2", stats.VideoDurationS)
	}
	if len(progress) != 2 || progress[0] != 1 || progress[1] != 2 {
		t.Errorf("progress = %v want [1 2]", progress)
	}
	data, err := os.ReadFile(p.OutPath)
	if err != nil {
		t.Fatal(err)
	}
	if len(data) < 6 || string(data[:6]) != "GIF89a" {
		t.Errorf("not a GIF89a: %q", data[:min(len(data), 6)])
	}
	if !bytes.Contains(data, []byte("NETSCAPE2.0")) {
		t.Error("default loop (nil) should write the Netscape loop block")
	}
	if stats.FileBytes != uint64(len(data)) {
		t.Errorf("file bytes = %d want %d", stats.FileBytes, len(data))
	}
	if stats.WallS < 0 || stats.FPS < 0 {
		t.Errorf("wall/fps = %v/%v", stats.WallS, stats.FPS)
	}
	decoded, err := gif.DecodeAll(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if len(decoded.Image) != 2 || decoded.Image[0].Bounds().Dx() != w || decoded.Image[0].Bounds().Dy() != h {
		t.Errorf("decoded frames = %d bounds=%v", len(decoded.Image), decoded.Image[0].Bounds())
	}
	if decoded.LoopCount != 0 {
		t.Errorf("loop count = %d want 0 (infinite)", decoded.LoopCount)
	}
	// First frame palette should be red-dominant.
	r, g, b, _ := decoded.Image[0].At(0, 0).RGBA()
	if !(r>>8 > 200 && g>>8 < 50 && b>>8 < 50) {
		t.Errorf("first pixel = %d,%d,%d want red", r>>8, g>>8, b>>8)
	}
}

func TestExportGifStillStretchMergesDelayAndLoopOnce(t *testing.T) {
	const w, h = 4, 3
	red := solidRGBA(w, h, color.NRGBA{R: 255, A: 255})
	comp := &gifFakeCompositor{width: w, height: h, frames: [][]byte{red, red, red}}
	one := uint16(1)
	p := &ExportGifParams{
		Clips:      []timelinewalk.ClipSource{{Screen: "s.mp4", SourceStartSec: 0, SourceEndSec: 0.3}},
		OutPath:    filepath.Join(t.TempDir(), "still.gif"),
		Cfg:        &config.Cfg{},
		Params:     gifParams(w, h, 10, &one, false),
		Compositor: comp,
		Readback:   comp.Readback,
		OpenDecoder: func(path string) (timelinewalk.ExportDecoder, error) {
			return newGifDecoder(10, 0.6, 10), nil
		},
	}
	stats, err := ExportGif(p)
	if err != nil {
		t.Fatal(err)
	}
	if stats.Frames != 3 || math.Abs(stats.VideoDurationS-0.3) > 1e-6 {
		t.Errorf("frames/duration = %d/%v", stats.Frames, stats.VideoDurationS)
	}
	data, err := os.ReadFile(p.OutPath)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(data, []byte("NETSCAPE2.0")) {
		t.Error("loop_count=1 must carry no Netscape loop block")
	}
	decoded, err := gif.DecodeAll(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if len(decoded.Image) != 1 {
		t.Errorf("still stretch should merge into 1 image, got %d", len(decoded.Image))
	}
	if len(decoded.Delay) != 1 || decoded.Delay[0] != 30 {
		t.Errorf("merged delay = %v want [30]", decoded.Delay)
	}
}

func TestExportGifCancellationAndReadbackErrors(t *testing.T) {
	const w, h = 4, 3
	red := solidRGBA(w, h, color.NRGBA{R: 255, A: 255})
	green := solidRGBA(w, h, color.NRGBA{G: 255, A: 255})
	dir := t.TempDir()
	target := filepath.Join(dir, "out.gif")
	if err := os.WriteFile(target, []byte("original"), 0o644); err != nil {
		t.Fatal(err)
	}
	// Cancelled before rendering: no output opened, target preserved.
	comp, p := gifTestSetup(t, w, h, [][]byte{red, green})
	p.OutPath = target
	control := exportcontrol.New()
	control.Cancel()
	p.Control = control
	_, err := ExportGif(p)
	if !errors.Is(err, exportcontrol.ErrCancelled) {
		t.Errorf("pre-cancel err = %v", err)
	}
	if got, _ := os.ReadFile(target); string(got) != "original" {
		t.Errorf("target changed on pre-cancel: %q", got)
	}
	// Cancel during progress after first frame: second frame checks and aborts,
	// staging cleaned, target preserved.
	comp2, p2 := gifTestSetup(t, w, h, [][]byte{red, green})
	_ = comp2
	p2.OutPath = target
	control2 := exportcontrol.New()
	p2.Control = control2
	p2.Progress = func(n uint64) {
		if n == 1 {
			control2.Cancel()
		}
	}
	_, err = ExportGif(p2)
	if !errors.Is(err, exportcontrol.ErrCancelled) {
		t.Errorf("mid-cancel err = %v", err)
	}
	if got, _ := os.ReadFile(target); string(got) != "original" {
		t.Errorf("target changed on mid-cancel: %q", got)
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 || entries[0].Name() != "out.gif" {
		t.Errorf("staging left behind: %v", entries)
	}
	// Wrong readback dimensions produce an explicit error and no target.
	comp3, p3 := gifTestSetup(t, w, h, [][]byte{red})
	p3.OutPath = filepath.Join(t.TempDir(), "bad.gif")
	comp3.width = 2
	_, err = ExportGif(p3)
	if err == nil || !bytes.Contains([]byte(err.Error()), []byte("readback")) {
		t.Errorf("dimension mismatch err = %v", err)
	}
	if _, statErr := os.Stat(p3.OutPath); !os.IsNotExist(statErr) {
		t.Error("failed export must not publish target")
	}
	// Empty clips error.
	if _, err := ExportGif(&ExportGifParams{OutPath: filepath.Join(t.TempDir(), "x.gif")}); err == nil {
		t.Error("empty clips must error")
	}
	_ = comp
}
