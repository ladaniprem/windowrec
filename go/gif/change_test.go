package gif

import (
	"math"
	"testing"
)

func rampRGBA(width, height uint32) []byte {
	out := make([]byte, 0, width*height*4)
	for i := uint32(0); i < width*height; i++ {
		out = append(out, byte(i*9), 0, 0, 255)
	}
	return out
}

func TestNetscapeRepeats(t *testing.T) {
	if v, ok := NetscapeRepeats(nil); !ok || v != 0 {
		t.Errorf("nil repeats = %v ok=%v", v, ok)
	}
	zero, one, three := uint16(0), uint16(1), uint16(3)
	if v, ok := NetscapeRepeats(&zero); !ok || v != 0 {
		t.Errorf("0 plays = %v ok=%v", v, ok)
	}
	if _, ok := NetscapeRepeats(&one); ok {
		t.Error("once must carry no loop block")
	}
	if v, ok := NetscapeRepeats(&three); !ok || v != 2 {
		t.Errorf("3 plays = %v ok=%v want 2", v, ok)
	}
}

func TestFrameDelaysSumToDuration(t *testing.T) {
	for _, fps := range []uint32{15, 30, 12, 20, 25, 24, 60} {
		for _, n := range []uint64{1, 2, 3, 7, 100, 508, 10000} {
			var sum uint64
			for i := uint64(0); i < n; i++ {
				d := FrameDelayCS(i, fps)
				if d < 1 {
					t.Fatalf("fps %d: zero delay", fps)
				}
				sum += uint64(d)
			}
			expected := int64(math.Round(float64(n) * 100 / float64(fps)))
			diff := int64(sum) - expected
			if diff < 0 {
				diff = -diff
			}
			if diff > 1 {
				t.Errorf("fps %d n %d: sum %d vs %d", fps, n, sum, expected)
			}
		}
	}
	var sum uint16
	for i := uint64(0); i < 3; i++ {
		sum += FrameDelayCS(i, 15)
	}
	if sum != 20 {
		t.Errorf("15fps 3 frames delay sum = %d want 20", sum)
	}
}

func TestTakeChangeToleranceBoxAndCanvasUpdate(t *testing.T) {
	const w, h uint32 = 6, 4
	px := func(x, y uint32) int { return int((y*w + x) * 4) }
	first := rampRGBA(w, h)
	canvas := append([]byte{}, first...)
	if ch := TakeChange(canvas, first, w, h, 1); ch != nil {
		t.Fatalf("identical frame = %+v", ch)
	}
	// Codec noise within tolerance: nothing to redraw.
	frame := append([]byte{}, first...)
	frame[px(2, 2)+1] = UnchangedTolerance
	if ch := TakeChange(canvas, frame, w, h, 1); ch != nil {
		t.Fatalf("within tolerance changed: %+v", ch)
	}
	// Two pixels moved for real.
	frame[px(4, 1)+2] = 200
	frame[px(1, 3)] = 200
	ch := TakeChange(canvas, frame, w, h, 1)
	if ch == nil {
		t.Fatal("expected change")
	}
	wantRect := Rect{Left: 1, Top: 1, Width: 4, Height: 3}
	if ch.Rect != wantRect {
		t.Errorf("rect = %+v want %+v", ch.Rect, wantRect)
	}
	drawn := 0
	for _, d := range ch.Draw {
		if d {
			drawn++
		}
	}
	if drawn != 2 || ch.Moved != 2 {
		t.Errorf("draw flags = %d moved=%d want 2", drawn, ch.Moved)
	}
	if !ch.Draw[3] || !ch.Draw[8] {
		t.Errorf("draw flags at moved pixels should be set: %v", ch.Draw)
	}
	for i := 0; i < 4; i++ {
		if canvas[px(4, 1)+i] != frame[px(4, 1)+i] {
			t.Errorf("canvas not updated at moved pixel")
			break
		}
	}
	if ch2 := TakeChange(canvas, frame, w, h, 1); ch2 != nil {
		t.Errorf("redrawn frame still reports %+v", ch2)
	}
}

func TestTakeChangeSlowDriftUsesCanvasNotPreviousFrame(t *testing.T) {
	const w, h uint32 = 2, 1
	canvas := []byte{100, 100, 100, 255, 0, 0, 0, 255}
	step := func(v byte) []byte { return []byte{v, 100, 100, 255, 0, 0, 0, 255} }
	if ch := TakeChange(canvas, step(103), w, h, 1); ch != nil {
		t.Fatalf("within tolerance should be unchanged: %+v", ch)
	}
	ch := TakeChange(canvas, step(106), w, h, 1)
	if ch == nil {
		t.Fatal("drifted past tolerance must redraw")
	}
	if ch.Rect != (Rect{Left: 0, Top: 0, Width: 1, Height: 1}) {
		t.Errorf("drift rect = %+v", ch.Rect)
	}
	if canvas[0] != 106 {
		t.Errorf("canvas[0] = %d want 106", canvas[0])
	}
}

func TestTakeChangeTilesRedrawWholeBlocks(t *testing.T) {
	const w, h uint32 = 20, 12
	canvas := make([]byte, w*h*4)
	frame := make([]byte, w*h*4)
	// Move one pixel at (9, 9) with tile 8: block spans x 8..15, y 8..15 (clamped to 12).
	frame[(9*w+9)*4] = 255
	ch := TakeChange(canvas, frame, w, h, DitherTile)
	if ch == nil {
		t.Fatal("expected tile change")
	}
	if ch.Rect != (Rect{Left: 8, Top: 8, Width: 8, Height: 4}) {
		t.Errorf("tile rect = %+v", ch.Rect)
	}
	if ch.Moved != 1 {
		t.Errorf("moved count = %d want 1 (moved pixels, not tile area)", ch.Moved)
	}
	drawn := 0
	for _, d := range ch.Draw {
		if d {
			drawn++
		}
	}
	if drawn != 8*4 {
		t.Errorf("tile draw count = %d want 32", drawn)
	}
	// Canvas only takes the undrawn pixel? All pixels in tile are redrawn and copied.
	if canvas[(9*w+9)*4] != 255 {
		t.Error("canvas must update drawn tile")
	}
}

func TestDefaultGifExportParams(t *testing.T) {
	p := DefaultGifExportParams()
	if p.Width == nil || *p.Width != 854 || p.Height == nil || *p.Height != 480 || p.FPS == nil || *p.FPS != 12 {
		t.Errorf("default dims = %+v", p)
	}
	if p.LoopCount != nil || !p.Dither {
		t.Errorf("default loop/dither = %+v", p)
	}
}
