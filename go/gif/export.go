package gif

import (
	"bytes"
	"fmt"
	"os"
	"runtime"
	"sync"
	"time"

	"windowrec.local/compositor/config"
	"windowrec.local/compositor/exportcontrol"
	"windowrec.local/compositor/regions"
	"windowrec.local/compositor/scene"
	"windowrec.local/compositor/timelinewalk"
)

// ExportGifParams are the inputs for a multiclip GIF export.
type ExportGifParams struct {
	Clips       []timelinewalk.ClipSource
	OutPath     string
	Cfg         *config.Cfg
	Params      GifExportParams
	Compositor  timelinewalk.Compositor
	Readback    func() (uint32, uint32, []byte, error)
	OpenDecoder func(path string) (timelinewalk.ExportDecoder, error)
	Progress    func(uint64)
	Control     exportcontrol.ExportControl
	Scene       *scene.Scene
}

// ExportGif exports a multiclip timeline to a GIF (default infinite loop,
// cancelable, staged publication). It validates nothing beyond the frame sizes.
func ExportGif(p *ExportGifParams) (GifStats, error) {
	var zero GifStats
	if p == nil || len(p.Clips) == 0 {
		return zero, fmt.Errorf("export_gif: no clips to export")
	}
	control := p.Control
	if control.IsZero() {
		control = exportcontrol.New()
	}
	return exportcontrol.WithStagedOutput(p.OutPath, control, func(file *os.File, staged string) (GifStats, error) {
		return exportGifInner(p, staged, file, control)
	})
}

func exportGifInner(p *ExportGifParams, stagedPath string, file *os.File, control exportcontrol.ExportControl) (GifStats, error) {
	var zero GifStats
	if err := control.Check(); err != nil {
		return zero, err
	}
	width := uint32(DefaultGifWidth)
	height := uint32(DefaultGifHeight)
	fps := uint32(DefaultGifFPS)
	if p.Params.Width != nil {
		width = *p.Params.Width
	}
	if p.Params.Height != nil {
		height = *p.Params.Height
	}
	if p.Params.FPS != nil {
		fps = *p.Params.FPS
	}
	if fps < 1 {
		fps = 1
	}
	dither := p.Params.Dither
	if width == 0 || height == 0 {
		return zero, fmt.Errorf("gif: dimensions must be > 0")
	}

	t0 := time.Now()
	var totalDelayCS uint64
	paletteRGB := make([]byte, PaletteColors*3)
	paletteAt := uint64(0)
	var canvas []byte

	gw, err := NewGifWriter(file, uint16(width), uint16(height))
	if err != nil {
		return zero, err
	}
	if err := gw.WriteHeader(); err != nil {
		return zero, err
	}
	if repeats, ok := NetscapeRepeats(p.Params.LoopCount); ok {
		if err := gw.WriteNetscapeLoop(repeats); err != nil {
			return zero, err
		}
	}

	workers := runtime.NumCPU()
	if workers < 1 {
		workers = 1
	}
	jobCh := make(chan FrameJob, workers)
	doneCh := make(chan EncodedFrame, workers*4)
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			enc := NewFrameEncoder(width, height, dither)
			for job := range jobCh {
				doneCh <- enc.Encode(job)
			}
		}()
	}

	pending := make(map[uint64]EncodedFrame)
	var written uint64
	hold := &DelayHold{}
	inFlightMax := uint64(2 * workers)
	writeReady := func() error {
		for {
			f, ok := pending[written]
			if !ok {
				return nil
			}
			delete(pending, written)
			delayCS := FrameDelayCS(written, fps)
			totalDelayCS += uint64(delayCS)
			if old := hold.Push(f.Image, delayCS); old != nil {
				if err := gw.WriteFrame(old.Image, old.DelayCS); err != nil {
					return err
				}
			}
			written++
			if p.Progress != nil {
				p.Progress(written)
			}
		}
	}
	// WalkTimeline expects region segments; build callbacks directly.
	walkParams := &timelinewalk.WalkTimelineParams{
		Clips:       p.Clips,
		Cfg:         p.Cfg,
		OutFPS:      int32(fps),
		Scene:       p.Scene,
		OpenDecoder: p.OpenDecoder,
		Compositor:  p.Compositor,
		OnClipStart: func(int, float64, []regions.SpeedSegment) error {
			return control.Check()
		},
		OnClipEnd: func(int, float64, uint64, []regions.SpeedSegment) error {
			return control.Check()
		},
		OnFrame: func(frameIndex uint64) error {
			if err := control.Check(); err != nil {
				return err
			}
			rw, rh, rgba, err := p.Readback()
			if err != nil {
				return fmt.Errorf("export_gif: readback @ frame %d: %w", frameIndex, err)
			}
			if rw != width || rh != height || len(rgba) != int(width*height*4) {
				return fmt.Errorf("export_gif: readback @ frame %d returned %dx%d (%d bytes), want %dx%d", frameIndex, rw, rh, len(rgba), width, height)
			}
			tile := 1
			if dither {
				tile = DitherTile
			}
			var change *Change
			if canvas != nil {
				change = TakeChange(canvas, rgba, width, height, tile)
			}
			moved := 0
			var redrawRect *Rect
			var draw []bool
			if change != nil {
				moved = change.Moved
				r := change.Rect
				redrawRect = &r
				draw = change.Draw
			}
			if canvas == nil || frameIndex-paletteAt >= PaletteRequantizeEvery || moved*2 >= int(width*height) {
				paletteAt = frameIndex
				palette := BuildPalette(rgba)
				if canvas == nil || !bytes.Equal(palette, paletteRGB) {
					paletteRGB = palette
					if canvas != nil {
						copy(canvas, rgba)
					} else {
						canvas = append([]byte{}, rgba...)
					}
					r := FullRect(width, height)
					redrawRect = &r
					draw = nil
				}
			}
			for frameIndex-written >= inFlightMax {
				f, ok := <-doneCh
				if !ok {
					return fmt.Errorf("export_gif: encoder worker died")
				}
				pending[f.Index] = f
			}
			if redrawRect == nil {
				pending[frameIndex] = EncodedFrame{Index: frameIndex, Image: nil}
			} else {
				jobCh <- FrameJob{
					Index:      frameIndex,
					RGBA:       rgba,
					Rect:       *redrawRect,
					Draw:       draw,
					PaletteRGB: paletteRGB,
				}
			}
			for {
				select {
				case f, ok := <-doneCh:
					if !ok {
						return fmt.Errorf("export_gif: encoder worker died")
					}
					pending[f.Index] = f
				default:
					return writeReady()
				}
			}
		},
	}
	frames, walkErr := timelinewalk.WalkTimeline(walkParams)
	if walkErr != nil {
		// Stop workers before returning; drain buffered results so workers can exit.
		drained := make(chan struct{})
		go func() {
			for range doneCh {
			}
			close(drained)
		}()
		close(jobCh)
		wg.Wait()
		close(doneCh)
		<-drained
		return zero, walkErr
	}
	close(jobCh)
	wg.Wait()
	close(doneCh)
	for written < frames {
		if err := control.Check(); err != nil {
			return zero, err
		}
		f, ok := <-doneCh
		if !ok {
			return zero, fmt.Errorf("export_gif: encoder worker died")
		}
		pending[f.Index] = f
		if err := writeReady(); err != nil {
			return zero, err
		}
	}
	if err := writeReady(); err != nil {
		return zero, err
	}
	if last := hold.Finish(); last != nil {
		if err := gw.WriteFrame(last.Image, last.DelayCS); err != nil {
			return zero, err
		}
	}
	if err := control.Check(); err != nil {
		return zero, err
	}
	if err := gw.Finish(); err != nil {
		return zero, err
	}
	if err := file.Sync(); err != nil {
		return zero, err
	}
	wallS := time.Since(t0).Seconds()
	fpsActual := float64(0)
	if wallS > 0 {
		fpsActual = float64(frames) / wallS
	}
	fileBytes := uint64(0)
	if info, err := os.Stat(stagedPath); err == nil {
		fileBytes = uint64(info.Size())
	}
	return GifStats{
		Frames:         frames,
		WallS:          wallS,
		FPS:            fpsActual,
		VideoDurationS: float64(totalDelayCS) / 100,
		FileBytes:      fileBytes,
	}, nil
}
