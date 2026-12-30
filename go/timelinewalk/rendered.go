package timelinewalk

import (
	"bytes"
	"fmt"
	"image"
	"image/jpeg"
	"math"
)

// RenderedFrame is one output frame read back by render_frames.
type RenderedFrame struct {
	Index  uint64
	Width  uint32
	Height uint32
	RGBA   []byte
}

// ToJPEG encodes the frame as quality-85 JPEG, downscaled only when wider than maxWidth.
func (f RenderedFrame) ToJPEG(maxWidth uint32) (uint32, uint32, []byte, error) {
	w, h := int(f.Width), int(f.Height)
	if len(f.RGBA) != w*h*4 {
		return 0, 0, nil, fmt.Errorf("frame %d: the readback does not hold %dx%d pixels", f.Index, f.Width, f.Height)
	}
	img := &image.NRGBA{Pix: f.RGBA, Stride: w * 4, Rect: image.Rect(0, 0, w, h)}
	var out image.Image = img
	if maxWidth > 0 && f.Width > maxWidth {
		nw := int(maxWidth)
		nh := int(math.Max(float64(uint64(f.Height)*uint64(maxWidth)/uint64(f.Width)), 1))
		out = resizeImageRGBA(img, nw, nh)
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, out, &jpeg.Options{Quality: 85}); err != nil {
		return 0, 0, nil, err
	}
	b := out.Bounds()
	return uint32(b.Dx()), uint32(b.Dy()), buf.Bytes(), nil
}

func resizeImageRGBA(src *image.NRGBA, dw, dh int) *image.NRGBA {
	sw, sh := src.Bounds().Dx(), src.Bounds().Dy()
	dst := image.NewNRGBA(image.Rect(0, 0, dw, dh))
	// Bilinear sample (triangle-family resize; enough for thumbnail fidelity).
	for y := 0; y < dh; y++ {
		sy := (float64(y)+0.5)*float64(sh)/float64(dh) - 0.5
		y0 := int(math.Floor(sy))
		fy := sy - float64(y0)
		for x := 0; x < dw; x++ {
			sx := (float64(x)+0.5)*float64(sw)/float64(dw) - 0.5
			x0 := int(math.Floor(sx))
			fx := sx - float64(x0)
			sample := func(c int) uint8 {
				pix := func(px, py int) float64 {
					if px < 0 {
						px = 0
					}
					if px >= sw {
						px = sw - 1
					}
					if py < 0 {
						py = 0
					}
					if py >= sh {
						py = sh - 1
					}
					return float64(src.Pix[py*src.Stride+px*4+c])
				}
				v := pix(x0, y0)*(1-fx)*(1-fy) + pix(x0+1, y0)*fx*(1-fy) +
					pix(x0, y0+1)*(1-fx)*fy + pix(x0+1, y0+1)*fx*fy
				return uint8(math.Round(v))
			}
			di := y*dst.Stride + x*4
			for c := 0; c < 4; c++ {
				dst.Pix[di+c] = sample(c)
			}
		}
	}
	return dst
}
