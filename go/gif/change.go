// Package gif ports the pure CPU parts of crates/compositor/src/gif_export.rs:
// frame-change diffing, palette quantization, index mapping/dithering, LZW and
// the GIF89a writer. The GPU frame pipeline stays in the native layer.
package gif

const (
	DefaultGifWidth  = 854
	DefaultGifHeight = 480
	DefaultGifFPS    = 12

	PaletteRequantizeEvery = 30
	PaletteColors          = 256
	TransparentIndex       = PaletteColors - 1
	UnchangedTolerance     = 4
	DitherTile             = 8
)

// Rect is the part of a frame a GIF image covers, in pixels.
type Rect struct {
	Left, Top, Width, Height uint32
}

// FullRect is the whole frame.
func FullRect(width, height uint32) Rect {
	return Rect{Width: width, Height: height}
}

// Moved reports whether an RGBA pixel moved past UnchangedTolerance on any colour channel.
func Moved(drawn, now []byte) bool {
	for c := 0; c < 3; c++ {
		d := int(drawn[c]) - int(now[c])
		if d < 0 {
			d = -d
		}
		if d > UnchangedTolerance {
			return true
		}
	}
	return false
}

// Change is what a frame redraws: the rect around moved pixels, per-pixel draw
// flags row by row, and how many pixels moved.
type Change struct {
	Rect  Rect
	Draw  []bool
	Moved int
}

// TakeChange diffs canvas against frame (both RGBA width×height) and returns the
// redraw plan, or nil when nothing moved. Redraw is by tile×tile blocks; canvas
// is updated with the drawn pixels.
func TakeChange(canvas, frame []byte, width, height uint32, tile int) *Change {
	w, h := int(width), int(height)
	px := func(i int) int { return i * 4 }
	tilesAcross := (w + tile - 1) / tile
	dirty := make([]bool, tilesAcross*((h+tile-1)/tile))
	tileOf := func(x, y int) int { return (y/tile)*tilesAcross + x/tile }
	left, top, right, bottom := w, h, 0, 0
	count := 0
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			i := y*w + x
			if Moved(canvas[px(i):px(i)+4], frame[px(i):px(i)+4]) {
				dirty[tileOf(x, y)] = true
				count++
				if l := x / tile * tile; l < left {
					left = l
				}
				if r := (x/tile + 1) * tile; r > right {
					right = r
				}
				if tp := y / tile * tile; tp < top {
					top = tp
				}
				if b := (y/tile + 1) * tile; b > bottom {
					bottom = b
				}
			}
		}
	}
	if count == 0 {
		return nil
	}
	if right > w {
		right = w
	}
	if bottom > h {
		bottom = h
	}
	draw := make([]bool, 0, (right-left)*(bottom-top))
	for y := top; y < bottom; y++ {
		for x := left; x < right; x++ {
			redraw := dirty[tileOf(x, y)]
			i := y*w + x
			if redraw {
				copy(canvas[px(i):px(i)+4], frame[px(i):px(i)+4])
			}
			draw = append(draw, redraw)
		}
	}
	return &Change{
		Rect: Rect{
			Left:   uint32(left),
			Top:    uint32(top),
			Width:  uint32(right - left),
			Height: uint32(bottom - top),
		},
		Draw:  draw,
		Moved: count,
	}
}

// FrameDelayCS is the centisecond delay for frame index at fps: the difference
// between rounded end and start times, never zero.
func FrameDelayCS(index uint64, fps uint32) uint16 {
	if fps < 1 {
		fps = 1
	}
	f := uint64(fps)
	rounded := func(n uint64) uint64 { return (n*200 + f) / (2 * f) }
	d := int64(rounded(index+1)) - int64(rounded(index))
	if d < 1 {
		d = 1
	}
	if d > 65535 {
		d = 65535
	}
	return uint16(d)
}

// NetscapeRepeats returns the Netscape 2.0 loop block count for loopCount plays,
// or ok=false for no block. nil/0 = forever, 1 = once (no block), n = n-1.
func NetscapeRepeats(loopCount *uint16) (uint16, bool) {
	if loopCount == nil || *loopCount == 0 {
		return 0, true
	}
	if *loopCount == 1 {
		return 0, false
	}
	return *loopCount - 1, true
}

// GifStats summarizes a GIF export.
type GifStats struct {
	Frames         uint64
	WallS          float64
	FPS            float64
	VideoDurationS float64
	FileBytes      uint64
}

// GifExportParams are the optional knobs for a GIF export.
type GifExportParams struct {
	Width     *uint32
	Height    *uint32
	FPS       *uint32
	LoopCount *uint16
	Dither    bool
}

// DefaultGifExportParams returns the default knobs (854x480, 12 fps, infinite, dither on).
func DefaultGifExportParams() GifExportParams {
	w, h, fps := uint32(DefaultGifWidth), uint32(DefaultGifHeight), uint32(DefaultGifFPS)
	return GifExportParams{Width: &w, Height: &h, FPS: &fps, LoopCount: nil, Dither: true}
}
