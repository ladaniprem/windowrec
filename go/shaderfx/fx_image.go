package shaderfx

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	_ "image/jpeg"
	_ "image/png"
	"math"
	"os"
)

// FxImage is a decoded effect image ready for an RGBA8 texture: premultiplied
// alpha and longest side capped at MAX_IMAGE_SIDE.
type FxImage struct {
	Width  uint32
	Height uint32
	RGBA   []byte
}

// LoadFxImage loads an effect image (PNG or JPEG, recognized by content),
// applies EXIF orientation, premultiplies alpha, then triangle-downscales the
// longest side to MaxImageSide.
func LoadFxImage(path string) (FxImage, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return FxImage{}, fmt.Errorf("effect image %s: %w", path, err)
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return FxImage{}, fmt.Errorf("effect image %s: %w", path, err)
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	// Convert to straight-alpha RGBA first (same staging as image::to_rgba8).
	rgba := make([]byte, w*h*4)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			c := color.NRGBAModel.Convert(img.At(b.Min.X+x, b.Min.Y+y)).(color.NRGBA)
			i := (y*w + x) * 4
			rgba[i], rgba[i+1], rgba[i+2], rgba[i+3] = c.R, c.G, c.B, c.A
		}
	}
	orientation := 1
	if o, ok := jpegExifOrientation(data); ok {
		orientation = o
	}
	if orientation != 1 {
		rgba, w, h = applyOrientation(rgba, w, h, orientation)
	}
	// Premultiply before any downscale so transparent pixels do not bleed.
	for i := 0; i+3 < len(rgba); i += 4 {
		a := uint32(rgba[i+3])
		for c := 0; c < 3; c++ {
			rgba[i+c] = byte((uint32(rgba[i+c])*a + 127) / 255)
		}
	}
	longest := w
	if h > longest {
		longest = h
	}
	if longest > MaxImageSide {
		sw := int(math.Max(float64(w)*MaxImageSide/float64(longest), 1))
		sh := int(math.Max(float64(h)*MaxImageSide/float64(longest), 1))
		rgba = resizeTriangle(rgba, w, h, sw, sh)
		w, h = sw, sh
	}
	return FxImage{Width: uint32(w), Height: uint32(h), RGBA: rgba}, nil
}

// applyOrientation rotates/mirrors straight RGBA according to EXIF orientation.
func applyOrientation(src []byte, w, h, orientation int) ([]byte, int, int) {
	if orientation < 2 || orientation > 8 {
		return src, w, h
	}
	dw, dh := w, h
	swapped := orientation >= 5
	if swapped {
		dw, dh = h, w
	}
	dst := make([]byte, len(src))
	at := func(x, y int) int { return (y*w + x) * 4 }
	set := func(x, y int, si int) {
		di := (y*dw + x) * 4
		copy(dst[di:di+4], src[si:si+4])
	}
	for y := 0; y < dh; y++ {
		for x := 0; x < dw; x++ {
			var sx, sy int
			switch orientation {
			case 2:
				sx, sy = w-1-x, y
			case 3:
				sx, sy = w-1-x, h-1-y
			case 4:
				sx, sy = x, h-1-y
			case 5:
				sx, sy = y, x
			case 6:
				sx, sy = y, h-1-x
			case 7:
				sx, sy = w-1-y, h-1-x
			case 8:
				sx, sy = w-1-y, x
			default:
				sx, sy = x, y
			}
			set(x, y, at(sx, sy))
		}
	}
	return dst, dw, dh
}

// jpegExifOrientation extracts the IFD0 Orientation tag from a JPEG APP1 block.
func jpegExifOrientation(data []byte) (int, bool) {
	if len(data) < 4 || data[0] != 0xFF || data[1] != 0xD8 {
		return 0, false
	}
	i := 2
	for i+4 <= len(data) {
		if data[i] != 0xFF {
			return 0, false
		}
		marker := data[i+1]
		if marker == 0xD9 || marker == 0xDA {
			return 0, false
		}
		length := int(binary.BigEndian.Uint16(data[i+2 : i+4]))
		if length < 2 || i+2+length > len(data) {
			return 0, false
		}
		if marker == 0xE1 && length >= 8 {
			seg := data[i+4 : i+2+length]
			if bytes.HasPrefix(seg, []byte("Exif\x00\x00")) {
				return parseExifOrientation(seg[6:])
			}
		}
		i += 2 + length
	}
	return 0, false
}

func parseExifOrientation(tiff []byte) (int, bool) {
	if len(tiff) < 8 {
		return 0, false
	}
	var bo binary.ByteOrder
	switch string(tiff[0:2]) {
	case "II":
		bo = binary.LittleEndian
	case "MM":
		bo = binary.BigEndian
	default:
		return 0, false
	}
	if bo.Uint16(tiff[2:4]) != 42 {
		return 0, false
	}
	ifd := int(bo.Uint32(tiff[4:8]))
	if ifd < 0 || ifd+2 > len(tiff) {
		return 0, false
	}
	n := int(bo.Uint16(tiff[ifd : ifd+2]))
	for e := 0; e < n; e++ {
		off := ifd + 2 + e*12
		if off+12 > len(tiff) {
			return 0, false
		}
		tag := bo.Uint16(tiff[off : off+2])
		if tag == 0x0112 {
			typ := bo.Uint16(tiff[off+2 : off+4])
			if typ != 3 {
				return 0, false
			}
			val := int(bo.Uint16(tiff[off+8 : off+10]))
			if val >= 1 && val <= 8 {
				return val, true
			}
			return 0, false
		}
	}
	return 0, false
}

// resizeTriangle is a separable triangle-filter resampler matching image::FilterType::Triangle.
func resizeTriangle(src []byte, sw, sh, dw, dh int) []byte {
	tmp := resampleH(src, sw, sh, dw)
	return resampleV(tmp, dw, sh, dh)
}

func resampleH(src []byte, sw, sh, dw int) []byte {
	out := make([]byte, dw*sh*4)
	scale := float64(sw) / float64(dw)
	if scale < 1 {
		scale = 1
	}
	center := func(i int) float64 { return (float64(i)+0.5)*float64(sw)/float64(dw) - 0.5 }
	for y := 0; y < sh; y++ {
		for x := 0; x < dw; x++ {
			c := center(x)
			lo := int(math.Floor(c - scale))
			hi := int(math.Ceil(c + scale))
			var wsum, r, g, b, a float64
			for sx := lo; sx <= hi; sx++ {
				if sx < 0 || sx >= sw {
					continue
				}
				t := math.Abs(float64(sx)-c) / scale
				if t >= 1 {
					continue
				}
				wt := 1 - t
				si := (y*sw + sx) * 4
				di := (y*dw + x) * 4
				_ = di
				wsum += wt
				r += float64(src[si]) * wt
				g += float64(src[si+1]) * wt
				b += float64(src[si+2]) * wt
				a += float64(src[si+3]) * wt
			}
			di := (y*dw + x) * 4
			if wsum > 0 {
				out[di] = clampByte(r / wsum)
				out[di+1] = clampByte(g / wsum)
				out[di+2] = clampByte(b / wsum)
				out[di+3] = clampByte(a / wsum)
			}
		}
	}
	return out
}

func resampleV(src []byte, sw, sh, dh int) []byte {
	out := make([]byte, sw*dh*4)
	scale := float64(sh) / float64(dh)
	if scale < 1 {
		scale = 1
	}
	center := func(i int) float64 { return (float64(i)+0.5)*float64(sh)/float64(dh) - 0.5 }
	for y := 0; y < dh; y++ {
		c := center(y)
		lo := int(math.Floor(c - scale))
		hi := int(math.Ceil(c + scale))
		for x := 0; x < sw; x++ {
			var wsum, r, g, b, a float64
			for sy := lo; sy <= hi; sy++ {
				if sy < 0 || sy >= sh {
					continue
				}
				t := math.Abs(float64(sy)-c) / scale
				if t >= 1 {
					continue
				}
				wt := 1 - t
				si := (sy*sw + x) * 4
				wsum += wt
				r += float64(src[si]) * wt
				g += float64(src[si+1]) * wt
				b += float64(src[si+2]) * wt
				a += float64(src[si+3]) * wt
			}
			di := (y*sw + x) * 4
			if wsum > 0 {
				out[di] = clampByte(r / wsum)
				out[di+1] = clampByte(g / wsum)
				out[di+2] = clampByte(b / wsum)
				out[di+3] = clampByte(a / wsum)
			}
		}
	}
	return out
}

func clampByte(v float64) byte {
	if v < 0 {
		return 0
	}
	if v > 255 {
		return 255
	}
	return byte(math.Round(v))
}
