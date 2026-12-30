// Package cursorsdf ports crates/compositor/src/cursor_sdf.rs: signed distance
// field of a cursor sprite for the modelled cursor (mode 15).
//
// The field is derived once at load time from the PNG alpha:
//  1. antialiased alpha is upsampled x SDF_UPSAMPLE (bilinear, sprite edge
//     extended like the mode-7 sampler, transparent beyond) and thresholded at 0.5;
//  2. exact Euclidean distance transform (Felzenszwalb & Huttenlocher, columns
//     then rows), to the inside and to the outside;
//  3. signed distance between texel centres, minus half a texel, in model
//     units (the sprite's longest side is 1);
//  4. blur of radius SDF_SMOOTH fine texels (two box passes).
//
// The texture (R16F, same rect as the sprite) stores the distances as-is.
package cursorsdf

import (
	"bufio"
	"encoding/base64"
	"errors"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"math"
	"os"
	"strings"

	"windowrec.local/compositor/framegeometry"
)

// Upsample is the alpha upsampling factor before thresholding: the silhouette
// lands within a quarter texel.
const Upsample = 4

// smooth is the field blur radius (two box passes), in fine texels.
const smooth = 2

// CursorSdf is a sprite's field, ready to upload.
type CursorSdf struct {
	// Texture size: sprite size x Upsample.
	Width  uint32
	Height uint32
	// Signed distances (model units, negative inside), row by row, texels
	// centred like the sprite's: the texture covers exactly its rect.
	Texels []float32
	// Shape with a zero hotspot: the caller sets the scene's hotspot.
	Shape framegeometry.SpriteShape
}

// Load decodes path (a file path or data URI, like the sprites) and derives
// the field.
func Load(path string) (CursorSdf, error) {
	var reader io.Reader
	if bytes, ok := decodeDataURI(path); ok {
		reader = strings.NewReader(string(bytes))
	} else {
		f, err := os.Open(path)
		if err != nil {
			return CursorSdf{}, err
		}
		defer f.Close()
		reader = f
	}
	img, _, err := image.Decode(bufio.NewReader(reader))
	if err != nil {
		return CursorSdf{}, errors.New("sprite " + path + " : " + err.Error())
	}
	b := img.Bounds()
	w, h := uint32(b.Dx()), uint32(b.Dy())
	rgba := make([]byte, int(w)*int(h)*4)
	for y := 0; y < b.Dy(); y++ {
		for x := 0; x < b.Dx(); x++ {
			r, g, bl, a := img.At(b.Min.X+x, b.Min.Y+y).RGBA()
			i := (y*int(w) + x) * 4
			// RGBA() returns premultiplied 16-bit values; unpremultiply to straight alpha.
			if a == 0 {
				rgba[i], rgba[i+1], rgba[i+2], rgba[i+3] = 0, 0, 0, 0
			} else {
				rgba[i] = uint8(uint32(r) * 255 / a)
				rgba[i+1] = uint8(uint32(g) * 255 / a)
				rgba[i+2] = uint8(uint32(bl) * 255 / a)
				rgba[i+3] = uint8(a >> 8)
			}
		}
	}
	return FromRGBA(rgba, w, h), nil
}

func decodeDataURI(path string) ([]byte, bool) {
	if !strings.HasPrefix(path, "data:") {
		return nil, false
	}
	comma := strings.IndexByte(path, ',')
	if comma < 0 {
		return nil, false
	}
	meta := path[:comma]
	payload := path[comma+1:]
	if !strings.Contains(meta, ";base64") {
		return nil, false
	}
	if bytes, err := base64.StdEncoding.DecodeString(payload); err == nil {
		return bytes, true
	}
	return nil, false
}

// FromRGBA builds the field from w x h RGBA8 texels with straight alpha.
func FromRGBA(rgba []byte, inW, inH uint32) CursorSdf {
	const k = Upsample
	const pad = 2
	w, h := int(maxU32(inW, 1)), int(maxU32(inH, 1))
	alpha := func(x, y int) float32 {
		clamp := func(v, hi int) int {
			if v < 0 {
				return 0
			}
			if v > hi {
				return hi
			}
			return v
		}
		x, y = clamp(x, w-1), clamp(y, h-1)
		return float32(rgba[(y*w+x)*4+3]) / 255.0
	}
	fw, fh := w*k, h*k
	gw, gh := fw+2*pad, fh+2*pad
	inside := make([]bool, gw*gh)
	for fy := 0; fy < fh; fy++ {
		sy := (float32(fy)+0.5)/float32(k) - 0.5
		y0f := float32(math.Floor(float64(sy)))
		ty := sy - y0f
		y0 := int(y0f)
		for fx := 0; fx < fw; fx++ {
			sx := (float32(fx)+0.5)/float32(k) - 0.5
			x0f := float32(math.Floor(float64(sx)))
			tx := sx - x0f
			x0 := int(x0f)
			top := alpha(x0, y0)*(1-tx) + alpha(x0+1, y0)*tx
			bottom := alpha(x0, y0+1)*(1-tx) + alpha(x0+1, y0+1)*tx
			inside[(fy+pad)*gw+fx+pad] = top*(1-ty)+bottom*ty >= 0.5
		}
	}
	toInside := squaredEDT(inside, gw, gh)
	outside := make([]bool, len(inside))
	for i, v := range inside {
		outside[i] = !v
	}
	toOutside := squaredEDT(outside, gw, gh)

	scale := 1.0 / float32(k*maxInt(w, h))
	texels := make([]float32, 0, fw*fh)
	topRow := fh
	for fy := 0; fy < fh; fy++ {
		for fx := 0; fx < fw; fx++ {
			g := (fy+pad)*gw + fx + pad
			var d float64
			if inside[g] {
				if fy < topRow {
					topRow = fy
				}
				d = 0.5 - math.Sqrt(toOutside[g])
			} else {
				// No inside texel (empty sprite): far from everything, but not infinite.
				d = math.Min(math.Sqrt(toInside[g]), float64(gw+gh)) - 0.5
			}
			texels = append(texels, float32(d)*scale)
		}
	}
	for i := 0; i < 2; i++ {
		boxBlur(texels, fw, fh, smooth)
	}
	long := float32(maxInt(w, h))
	return CursorSdf{
		Width:  uint32(fw),
		Height: uint32(fh),
		Texels: texels,
		Shape: framegeometry.SpriteShape{
			Size:      [2]float32{float32(w) / long, float32(h) / long},
			Hotspot:   [2]float32{0, 0},
			Top:       float32(topRow) / float32(fh),
			MaxHeight: 0,
			Thick:     framegeometry.MODEL_THICK,
			Sculpt:    0,
		},
	}
}

// F16Bytes returns the texels as little-endian half-floats, for an R16F texture.
func (s CursorSdf) F16Bytes() []byte {
	out := make([]byte, 0, len(s.Texels)*2)
	for _, d := range s.Texels {
		b := f16Bits(d)
		out = append(out, byte(b), byte(b>>8))
	}
	return out
}

// Sample reads the field at uv (0..1 over the sprite rect), filtered like the
// shaders' sampler: bilinear, edge extended.
func (s CursorSdf) Sample(uv [2]float32) float32 {
	w, h := int(s.Width), int(s.Height)
	at := func(x, y int) float32 {
		if x < 0 {
			x = 0
		} else if x > w-1 {
			x = w - 1
		}
		if y < 0 {
			y = 0
		} else if y > h-1 {
			y = h - 1
		}
		return s.Texels[y*w+x]
	}
	sx := uv[0]*float32(w) - 0.5
	sy := uv[1]*float32(h) - 0.5
	x0f, y0f := float32(math.Floor(float64(sx))), float32(math.Floor(float64(sy)))
	tx, ty := sx-x0f, sy-y0f
	x0, y0 := int(x0f), int(y0f)
	top := at(x0, y0)*(1-tx) + at(x0+1, y0)*tx
	bottom := at(x0, y0+1)*(1-tx) + at(x0+1, y0+1)*tx
	return top*(1-ty) + bottom*ty
}

// f16Bits truncates f32 v to IEEE 754 half precision. Distances have no NaN or
// infinity; below 2^-15 they become zero, which has no effect at this scale.
func f16Bits(v float32) uint16 {
	b := math.Float32bits(v)
	sign := uint16((b >> 16) & 0x8000)
	e := int((b>>23)&0xff) - 127 + 15
	if e <= 0 {
		return sign
	}
	if e >= 31 {
		return sign | 0x7c00
	}
	return sign | (uint16(e) << 10) | uint16((b>>13)&0x3ff)
}

// boxBlur is a separable box blur of radius r, edge extended.
func boxBlur(v []float32, w, h, r int) {
	line := make([]float32, maxInt(w, h))
	n := float32(2*r + 1)
	pass := func(length int, get func(int) float32) {
		for i := 0; i < length; i++ {
			var sum float32
			for k := 0; k < 2*r+1; k++ {
				idx := i + k - r
				if idx < 0 {
					idx = 0
				} else if idx > length-1 {
					idx = length - 1
				}
				sum += get(idx)
			}
			line[i] = sum / n
		}
	}
	for y := 0; y < h; y++ {
		row := y * w
		pass(w, func(x int) float32 { return v[row+x] })
		copy(v[row:row+w], line[:w])
	}
	for x := 0; x < w; x++ {
		pass(h, func(y int) float32 { return v[y*w+x] })
		for y := 0; y < h; y++ {
			v[y*w+x] = line[y]
		}
	}
}

// squaredEDT is the squared distance of each texel to the nearest seed texel
// (centre to centre), infinite when there is none.
func squaredEDT(seed []bool, w, h int) []float64 {
	grid := make([]float64, len(seed))
	for i, s := range seed {
		if s {
			grid[i] = 0
		} else {
			grid[i] = math.Inf(1)
		}
	}
	n := maxInt(w, h)
	f, d := make([]float64, n), make([]float64, n)
	v, z := make([]int, n), make([]float64, n)
	for x := 0; x < w; x++ {
		for y := 0; y < h; y++ {
			f[y] = grid[y*w+x]
		}
		edt1D(f[:h], d[:h], v, z)
		for y := 0; y < h; y++ {
			grid[y*w+x] = d[y]
		}
	}
	for y := 0; y < h; y++ {
		row := grid[y*w : (y+1)*w]
		copy(f[:w], row)
		edt1D(f[:w], d[:w], v, z)
		copy(row, d[:w])
	}
	return grid
}

// edt1D is the lower envelope of parabolas (q - p)^2 + f[p] (infinite f[p] do
// not participate): d[q] is its minimum at q. v holds the envelope vertices,
// z[i] the abscissa from which parabola v[i] dominates.
func edt1D(f, d []float64, v []int, z []float64) {
	k := -1
	for q := 0; q < len(f); q++ {
		if math.IsInf(f[q], 0) {
			continue
		}
		if k < 0 {
			v[0] = q
			z[0] = math.Inf(-1)
			k = 0
			continue
		}
		top := k
		fq := f[q] + float64(q*q)
		for {
			p := v[top]
			s := (fq - f[p] - float64(p*p)) / float64(2*(q-p))
			// z[0] is -inf: the first vertex is never popped.
			if s <= z[top] {
				top--
				continue
			}
			top++
			v[top] = q
			z[top] = s
			break
		}
		k = top
	}
	if k < 0 {
		for i := range d {
			d[i] = math.Inf(1)
		}
		return
	}
	j := 0
	for q := range d {
		for j < k && z[j+1] < float64(q) {
			j++
		}
		p := v[j]
		d[q] = math.Pow(float64(q-p), 2) + f[p]
	}
}

func maxU32(a, b uint32) uint32 {
	if a > b {
		return a
	}
	return b
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
