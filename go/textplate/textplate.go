// Package textplate ports crates/compositor/src/text_plate.rs: the box model
// of the background plate behind a text/caption block, shared by both text
// rasterizers (Direct2D on Windows, CoreText on macOS).
//
// Everything is expressed in em, never pixels: fontPx is already scaled to the
// output by the caller, so an em margin stays right at 720p and at 4K. The
// values mirror the app's reference DOM box model: padding 0.1em 0.2em and a
// 4px radius at the default 48px caption size.
package textplate

import "math"

const (
	padXEm   float32 = 0.2
	padYEm   float32 = 0.1
	radiusEm float32 = 4.0 / 48.0
)

// Padding returns the plate's internal horizontal and vertical padding in
// output pixels.
func Padding(fontPx float32) (padX, padY float32) {
	f := max32(fontPx, 1.0)
	return f * padXEm, f * padYEm
}

// Radius returns the plate corner radius in output pixels, clamped to half of
// the shorter side so neither rasterizer degenerates the rounded rect.
func Radius(fontPx, plateW, plateH float32) float32 {
	r := max32(fontPx, 1.0) * radiusEm
	r = min32(r, plateW*0.5)
	r = min32(r, plateH*0.5)
	return max32(r, 0.0)
}

// LayoutWidth returns the width offered to text lines inside a box of boxW,
// inset by the plate padding like the reference DOM container.
func LayoutWidth(boxW, fontPx float32) float32 {
	padX, _ := Padding(fontPx)
	return max32(boxW-padX*2.0, 1.0)
}

func max32(a, b float32) float32 { return float32(math.Max(float64(a), float64(b))) }
func min32(a, b float32) float32 { return float32(math.Min(float64(a), float64(b))) }
