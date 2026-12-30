package gif

import (
	"bytes"
	"testing"
)

func greyRow(values ...byte) []byte {
	out := make([]byte, 0, len(values)*4)
	for _, v := range values {
		out = append(out, v, v, v, 255)
	}
	return out
}

func TestFrameEncoderDitherAndPartialChangeBalance(t *testing.T) {
	palette := make([]byte, PaletteColors*3)
	copy(palette[3:6], []byte{255, 255, 255})
	first := greyRow(128, 128, 128, 128)
	job := func(rgba []byte, rect Rect, draw []bool) FrameJob {
		return FrameJob{Index: 0, RGBA: rgba, Rect: rect, Draw: draw, PaletteRGB: palette}
	}
	shown := NewFrameEncoder(4, 1, true).Encode(job(first, FullRect(4, 1), nil))
	if shown.Image == nil {
		t.Fatal("no image")
	}
	if got := lzwDecompress(shown.Image.Lzw, 8); !bytes.Equal(got, []byte{1, 0, 1, 0}) {
		t.Errorf("first dithered row = %v want [1 0 1 0]", got)
	}
	// Pixels 1 and 3 move from 128 to 133: redrawing only them would leave 3 whites
	// beside the unchanged ones; the 8px dither tile redraws all 4 together.
	moved := greyRow(128, 133, 128, 133)
	canvas := append([]byte{}, first...)
	change := TakeChange(canvas, moved, 4, 1, DitherTile)
	if change == nil {
		t.Fatal("expected change")
	}
	redrawn := NewFrameEncoder(4, 1, true).Encode(job(moved, change.Rect, change.Draw))
	if redrawn.Image.Rect != FullRect(4, 1) {
		t.Errorf("redrawn rect = %+v", redrawn.Image.Rect)
	}
	whites := 0
	for _, idx := range lzwDecompress(redrawn.Image.Lzw, 8) {
		if idx == 1 {
			whites++
		}
	}
	if whites != 2 {
		t.Errorf("dithered patch whites = %d want 2", whites)
	}
	if !redrawn.Image.Transparent {
		t.Error("partial frame must be transparent")
	}
}

func TestFrameEncoderCropsRectAndUndrawnToTransparent(t *testing.T) {
	// 4x2 frame: left column 10, rest 200. Crop only columns 1..2, row 1, draw only col 1.
	const w, h = 4, 2
	rgba := make([]byte, w*h*4)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			v := byte(200)
			if x == 0 {
				v = 10
			}
			i := (y*w + x) * 4
			rgba[i], rgba[i+1], rgba[i+2], rgba[i+3] = v, v, v, 255
		}
	}
	palette := make([]byte, PaletteColors*3)
	palette[3] = 200 // entry 1 near 200
	job := FrameJob{
		Index:      7,
		RGBA:       rgba,
		Rect:       Rect{Left: 1, Top: 1, Width: 2, Height: 1},
		Draw:       []bool{true, false},
		PaletteRGB: palette,
	}
	enc := NewFrameEncoder(w, h, false)
	out := enc.Encode(job)
	if out.Index != 7 || out.Image == nil || out.Image.Rect != job.Rect || !out.Image.Transparent {
		t.Fatalf("encoded frame = %+v", out)
	}
	got := lzwDecompress(out.Image.Lzw, 8)
	if len(got) != 2 {
		t.Fatalf("indices len = %d want 2", len(got))
	}
	if got[1] != TransparentIndex {
		t.Errorf("undrawn pixel = %d want transparent %d", got[1], TransparentIndex)
	}
	if got[0] == TransparentIndex {
		t.Errorf("drawn pixel mapped to transparent")
	}
	// Full-frame opaque encode uses no transparency.
	full := enc.Encode(FrameJob{Index: 0, RGBA: rgba, Rect: FullRect(w, h), PaletteRGB: palette})
	if full.Image.Transparent || len(lzwDecompress(full.Image.Lzw, 8)) != w*h {
		t.Errorf("opaque frame marked transparent or wrong length")
	}
}
