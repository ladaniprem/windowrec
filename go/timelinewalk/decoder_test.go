package timelinewalk

import (
	"bytes"
	"image/jpeg"
	"math"
	"testing"
)

type fakeDecoder struct {
	frames  []float64
	idx     int
	has     bool
	unknown bool
}

func newFake(frames ...float64) *fakeDecoder {
	d := &fakeDecoder{frames: frames}
	if len(frames) > 0 {
		d.idx, d.has = 0, true
	}
	return d
}

func (d *fakeDecoder) CurFrame() bool { return d.has }
func (d *fakeDecoder) CurTimeSec() float64 {
	if !d.has {
		return 0
	}
	return d.frames[d.idx]
}
func (d *fakeDecoder) PeekNextTimeSec() (NextFrameTime, error) {
	if d.unknown {
		return Unknown(), nil
	}
	next := d.idx + 1
	if !d.has || next >= len(d.frames) {
		return Eof(), nil
	}
	return At(d.frames[next]), nil
}
func (d *fakeDecoder) CommitPeek() (bool, error) {
	next := d.idx + 1
	if !d.has || next >= len(d.frames) {
		return false, nil
	}
	d.idx = next
	d.has = true
	return true, nil
}
func (d *fakeDecoder) SeekTo(from float64) (bool, error) {
	for i, f := range d.frames {
		if f >= from {
			d.idx, d.has = i, true
			return true, nil
		}
	}
	return false, nil
}
func (d *fakeDecoder) SeekToOrLast(target float64) (bool, error) {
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

func TestAdvanceDecoderToHoldSemantics(t *testing.T) {
	d := newFake(0, 0.4, 0.6)
	ok, err := AdvanceDecoderTo(d, 0.4, 0)
	if !ok || err != nil || d.CurTimeSec() != 0.4 {
		t.Errorf("target .4: ok=%v err=%v cur=%v", ok, err, d.CurTimeSec())
	}
	ok, err = AdvanceDecoderTo(d, 0.5, 0)
	if !ok || err != nil || d.CurTimeSec() != 0.4 {
		t.Errorf("target .5 holds: ok=%v err=%v cur=%v", ok, err, d.CurTimeSec())
	}
	ok, err = AdvanceDecoderTo(d, 0.6, 0)
	if !ok || err != nil || d.CurTimeSec() != 0.6 {
		t.Errorf("target .6 commits last: ok=%v err=%v cur=%v", ok, err, d.CurTimeSec())
	}

	// Sparse source holds across the gap, commits exactly at the next pts.
	sparse := newFake(0, 10)
	if ok, _ := AdvanceDecoderTo(sparse, 1, 0); !ok || sparse.CurTimeSec() != 0 {
		t.Errorf("sparse hold at 1: cur=%v", sparse.CurTimeSec())
	}
	if ok, _ := AdvanceDecoderTo(sparse, 10, 0); !ok || sparse.CurTimeSec() != 10 {
		t.Errorf("sparse commit at 10: cur=%v", sparse.CurTimeSec())
	}

	// EOF holds last frame instead of ending the clip.
	eof := newFake(0, 0.5)
	if ok, _ := AdvanceDecoderTo(eof, 1000, 0); !ok || eof.CurTimeSec() != 0.5 {
		t.Errorf("EOF hold: ok=%v cur=%v", ok, eof.CurTimeSec())
	}
	// Empty decoder returns false.
	if ok, _ := AdvanceDecoderTo(newFake(), 1, 0); ok {
		t.Error("empty decoder must return false")
	}
	// Unusable pts advances exactly one frame then stops.
	unk := newFake(0, 1, 2)
	unk.unknown = true
	if ok, _ := AdvanceDecoderTo(unk, 0, 0); !ok || unk.idx != 1 {
		t.Errorf("unknown pts advance: ok=%v idx=%d want idx 1", ok, unk.idx)
	}
}

func TestCatchUpBehavior(t *testing.T) {
	// Within catch-up window: no-op.
	d := newFake(0, 1, 2, 3, 4)
	d.idx = 2
	if err := CatchUp(d, 3, 0); err != nil || d.idx != 2 {
		t.Errorf("within window: idx=%d err=%v", d.idx, err)
	}
	// Far behind but next update is after target (still screen): keep held frame.
	sparse := newFake(0, 10)
	if err := CatchUp(sparse, 5, 0); err != nil || sparse.idx != 0 {
		t.Errorf("still screen: idx=%d err=%v", sparse.idx, err)
	}
	// Far behind with a due frame: commit it, then within 2s window stop.
	due := newFake(0, 1, 2, 3, 4)
	if err := CatchUp(due, 3, 0); err != nil || due.idx != 1 {
		t.Errorf("due catch-up: idx=%d err=%v want 1", due.idx, err)
	}
	// EOF: nothing to catch up.
	eof := newFake(0, 1)
	eof.idx = 1
	if err := CatchUp(eof, 10, 0); err != nil || eof.idx != 1 {
		t.Errorf("EOF catch-up: idx=%d err=%v", eof.idx, err)
	}
}

func TestSeekClipStartVariants(t *testing.T) {
	// Clip after the only frame holds it when container covers it (unbounded tail).
	if ok, err := SeekClipStart(newFake(0), 5, math.Inf(1), math.Inf(1)); err != nil || !ok {
		t.Errorf("only frame unbounded hold: ok=%v err=%v", ok, err)
	}
	// Bounded tail refuses a distant last frame.
	if ok, err := SeekClipStart(newFake(0), 5, ClipStartTailToleranceSec, ClipStartTailToleranceSec); err != nil || ok {
		t.Errorf("bounded distant frame should be refused: ok=%v err=%v", ok, err)
	}
	// Distant future frame only resolved by the first frame.
	if ok, err := SeekClipStart(newFake(20), 15, 0.5, 10); err != nil || !ok {
		t.Errorf("late stream origin: ok=%v err=%v", ok, err)
	}

	// Interior gap: only frames 0 and 10, cut at 5. Look-behind recovers frame 0 and holds it.
	dec := newFake(0, 10)
	ok, err := SeekClipStart(dec, 5, 0.5, math.Inf(1))
	if err != nil || !ok {
		t.Fatalf("interior gap recover: ok=%v err=%v", ok, err)
	}
	if math.Abs(dec.CurTimeSec()-0) > 1e-9 {
		t.Errorf("gap recovered frame = %v want 0", dec.CurTimeSec())
	}
}

func TestRenderedFrameToJPEG(t *testing.T) {
	frame := func(w, h uint32) RenderedFrame {
		return RenderedFrame{Index: 3, Width: w, Height: h, RGBA: bytes.Repeat([]byte{200}, int(w*h*4))}
	}
	w, h, data, err := frame(64, 32).ToJPEG(16)
	if err != nil {
		t.Fatal(err)
	}
	if w != 16 || h != 8 {
		t.Errorf("jpeg dims = %dx%d want 16x8", w, h)
	}
	img, err := jpeg.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if img.Bounds().Dx() != 16 || img.Bounds().Dy() != 8 {
		t.Errorf("decoded dims = %dx%d", img.Bounds().Dx(), img.Bounds().Dy())
	}
	// Never upscaled when already narrower.
	w, h, _, err = frame(8, 4).ToJPEG(16)
	if err != nil || w != 8 || h != 4 {
		t.Errorf("small frame dims = %dx%d err=%v want 8x4", w, h, err)
	}
	// Incomplete readback buffer errors.
	short := RenderedFrame{Index: 0, Width: 8, Height: 4, RGBA: make([]byte, 10)}
	if _, _, _, err := short.ToJPEG(16); err == nil {
		t.Error("short rgba must error")
	}
}
