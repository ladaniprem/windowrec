package textplate

import (
	"encoding/binary"
	"math"
	"unicode/utf16"

	"windowrec.local/compositor/textanim"
)

// TextSpec is everything a text rasterization depends on; equal specs give the
// same texture, and CacheKey covers exactly these fields.
type TextSpec struct {
	Content    string
	Color      [4]float32
	Background [4]float32
	FontSizePx float32
	FontFamily string
	Bold       bool
	Italic     bool
	Underline  bool
	Align      string
	Valign     string
	BoxPx      [2]uint32
}

// CacheKey is FNV-1a over the pixel-affecting spec fields (position and
// animation opacity do not participate).
func (s TextSpec) CacheKey() uint64 {
	var h uint64 = 0xcbf29ce484222325
	const prime uint64 = 0x100000001b3
	mix := func(b []byte) {
		for _, v := range b {
			h ^= uint64(v)
			h *= prime
		}
	}
	mixF32 := func(v float32) {
		var buf [4]byte
		binary.LittleEndian.PutUint32(buf[:], math.Float32bits(v))
		mix(buf[:])
	}
	mix([]byte(s.Content))
	mix([]byte(s.FontFamily))
	mixF32(s.FontSizePx)
	for _, c := range s.Color {
		mixF32(c)
	}
	for _, c := range s.Background {
		mixF32(c)
	}
	flags := []byte{}
	if s.Bold {
		flags = append(flags, 1)
	} else {
		flags = append(flags, 0)
	}
	if s.Italic {
		flags = append(flags, 1)
	} else {
		flags = append(flags, 0)
	}
	if s.Underline {
		flags = append(flags, 1)
	} else {
		flags = append(flags, 0)
	}
	mix(flags)
	mix([]byte(s.Align))
	mix([]byte(s.Valign))
	var u [8]byte
	binary.LittleEndian.PutUint32(u[0:4], s.BoxPx[0])
	binary.LittleEndian.PutUint32(u[4:8], s.BoxPx[1])
	mix(u[:])
	return h
}

// Wide returns a zero-terminated UTF-16 string for Win32 APIs.
func Wide(s string) []uint16 {
	out := utf16.Encode([]rune(s))
	return append(out, 0)
}

// PlateRect is the background plate [left, top, right, bottom] in box px from
// layout metrics, clamped to the box so its rounded corners are not clipped.
func PlateRect(metrics [4]float32, boxPx [2]float32, padX, padY float32) [4]float32 {
	mLeft, mTop, mWidth, mHeight := metrics[0], metrics[1], metrics[2], metrics[3]
	boxW, boxH := boxPx[0], boxPx[1]
	x0 := max32(mLeft, 0)
	y0 := max32(mTop, 0)
	x1 := min32(mLeft+mWidth+padX*2, boxW)
	y1 := min32(mTop+mHeight+padY*2, boxH)
	return [4]float32{x0, y0, x1, y1}
}

// HorizontalAlignment maps CSS alignment to the logical leading/trailing/center
// edge, reversing left/right for RTL content so physical alignment stays fixed.
func HorizontalAlignment(align, content string) (rtl bool, horizontal string) {
	rtl = textanim.IsRTLText(content)
	switch {
	case (align == "left" && !rtl) || (align == "right" && rtl):
		return rtl, "leading"
	case (align == "right" && !rtl) || (align == "left" && rtl):
		return rtl, "trailing"
	default:
		return rtl, "center"
	}
}
