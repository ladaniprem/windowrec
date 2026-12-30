package gif

import (
	"bytes"
	"math"
	"testing"
)

func TestMedianCutTwoColoursDeterministicAndUniform(t *testing.T) {
	rgba := make([]byte, 0, 100*4)
	for i := 0; i < 100; i++ {
		if i%2 == 0 {
			rgba = append(rgba, 255, 0, 0, 255)
		} else {
			rgba = append(rgba, 0, 0, 255, 255)
		}
	}
	pal := make([]byte, 256*3)
	BuildPaletteMedianCut(rgba, 256, pal)
	hasRed, hasBlue := false, false
	for i := 0; i+2 < len(pal); i += 3 {
		if pal[i] > 200 && pal[i+1] < 50 && pal[i+2] < 50 {
			hasRed = true
		}
		if pal[i+2] > 200 && pal[i] < 50 && pal[i+1] < 50 {
			hasBlue = true
		}
	}
	if !hasRed || !hasBlue {
		t.Errorf("median cut dropped red/blue: red=%v blue=%v", hasRed, hasBlue)
	}

	// Determinism under shared channel values.
	seed := uint32(0x2545F491)
	var noisy []byte
	for i := 0; i < 5000; i++ {
		seed = seed*1664525 + 1013904223
		level := func(shift uint) byte { return byte(((seed >> shift) % 11) * 25) }
		noisy = append(noisy, level(8), level(14), level(20), 255)
	}
	first := make([]byte, 256*3)
	BuildPaletteMedianCut(noisy, 256, first)
	for run := 0; run < 8; run++ {
		again := make([]byte, 256*3)
		BuildPaletteMedianCut(noisy, 256, again)
		if !bytes.Equal(again, first) {
			t.Fatal("median cut is not deterministic")
		}
	}

	// Uniform image terminates with near-gray entries.
	uniform := bytes.Repeat([]byte{128}, 4*100)
	up := make([]byte, 256*3)
	BuildPaletteMedianCut(uniform, 256, up)
	for i := 0; i+2 < len(up); i += 3 {
		for k := 0; k < 3; k++ {
			if int(up[i+k])-128 >= 4 || int(up[i+k])-128 <= -4 {
				t.Fatalf("uniform palette entry %d = %d", k, up[i+k])
			}
		}
	}

	// BuildPalette duplicates entry 0 at the transparent slot.
	full := BuildPalette(rgba)
	if !bytes.Equal(full[(PaletteColors-1)*3:], full[:3]) {
		t.Errorf("transparent entry = % x want % x", full[(PaletteColors-1)*3:], full[:3])
	}
	if len(full) != PaletteColors*3 {
		t.Errorf("palette len = %d", len(full))
	}
}

func TestMapToIndicesCoversAndMatchesFullScan(t *testing.T) {
	palette := make([]byte, 0, PaletteColors*3)
	for i := 0; i < PaletteColors; i++ {
		b := byte(i)
		palette = append(palette, b*3, b*5, b*7)
	}
	rgba := make([]byte, 0, 1000*4)
	for i := 0; i < 1000; i++ {
		b := byte(i)
		rgba = append(rgba, b, b*2, b*3, 255)
	}
	indices := make([]byte, 1000)
	MapToIndices(palette, rgba, indices)
	if len(indices) != 1000 {
		t.Fatalf("len = %d", len(indices))
	}
	for _, idx := range indices {
		if int(idx) >= PaletteColors {
			t.Fatal("index out of range")
		}
	}

	// Random palette with shared reds/duplicates: pruned search == full scan.
	seed := uint32(0x9E3779B9)
	next := func() byte {
		seed = seed*1664525 + 1013904223
		return byte(seed >> 24)
	}
	pal := make([]byte, 0, PaletteColors*3)
	for i := 0; i < PaletteColors; i++ {
		if i%5 == 0 {
			pal = append(pal, byte(i)&0xF0, 128, 64)
		} else {
			pal = append(pal, next(), next(), next())
		}
	}
	const w, h = 97, 61
	img := make([]byte, 0, w*h*4)
	for i := 0; i < w*h; i++ {
		img = append(img, next(), next(), next(), 255)
	}
	plain := make([]byte, w*h)
	MapToIndices(pal, img, plain)
	fullScan := func(c [3]float32) uint8 {
		bestDist := float32(math.Inf(1))
		best := 0
		for k := 0; k < PaletteColors; k++ {
			dr := c[0] - float32(pal[k*3])
			dg := c[1] - float32(pal[k*3+1])
			db := c[2] - float32(pal[k*3+2])
			d := dr*dr + dg*dg + db*db
			if d < bestDist {
				bestDist = d
				best = k
			}
		}
		return uint8(best)
	}
	for i := 0; i < w*h; i++ {
		c := [3]float32{float32(img[i*4]), float32(img[i*4+1]), float32(img[i*4+2])}
		if got := fullScan(c); plain[i] != got {
			t.Fatalf("pixel %d: got %d want %d", i, plain[i], got)
		}
	}
	// Dithered path replayed with a full scan, identical indices.
	cur, nxt := make([]float32, w*3), make([]float32, w*3)
	dithered := make([]byte, w*h)
	MapToIndicesDithered(pal, img, w, h, cur, nxt, dithered, nil)
	// Recompute manually using full scan.
	rc, rn := make([]float32, w*3), make([]float32, w*3)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			base, e := (y*w+x)*4, x*3
			var c [3]float32
			for j := 0; j < 3; j++ {
				v := float32(img[base+j]) + rc[e+j]
				if v < 0 {
					v = 0
				}
				if v > 255 {
					v = 255
				}
				c[j] = v
			}
			k := fullScan(c)
			if dithered[y*w+x] != k {
				t.Fatalf("dithered pixel (%d,%d) = %d want %d", x, y, dithered[y*w+x], k)
			}
			for j := 0; j < 3; j++ {
				err := c[j] - float32(pal[int(k)*3+j])
				if x+1 < w {
					rc[e+3+j] += err * (7.0 / 16.0)
					rn[e+3+j] += err * (1.0 / 16.0)
				}
				if x > 0 {
					rn[e-3+j] += err * (3.0 / 16.0)
				}
				rn[e+j] += err * (5.0 / 16.0)
			}
		}
		copy(rc, rn)
		for i := range rn {
			rn[i] = 0
		}
	}
}

func TestDitherOneByOneAndGradientBanding(t *testing.T) {
	// 1x1 must not panic and maps into range.
	indices := make([]byte, 1)
	MapToIndicesDithered(make([]byte, PaletteColors*3), []byte{100, 150, 200, 255}, 1, 1,
		make([]float32, 3), make([]float32, 3), indices, nil)
	if int(indices[0]) >= PaletteColors {
		t.Errorf("1x1 index = %d", indices[0])
	}

	// Ramp vs 16 grays: plain bands, dither stays on the ramp.
	const w, h = 512, 8
	ramp := func(x int) byte { return byte(64 + x/4) }
	rgba := make([]byte, 0, w*h*4)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			v := ramp(x)
			rgba = append(rgba, v, v, v, 255)
		}
	}
	palette := make([]byte, 0, PaletteColors*3)
	for i := 0; i < PaletteColors; i++ {
		v := byte((i % 16) * 17)
		palette = append(palette, v, v, v)
	}
	plain := make([]byte, w*h)
	MapToIndices(palette, rgba, plain)
	dithered := make([]byte, w*h)
	MapToIndicesDithered(palette, rgba, w, h, make([]float32, w*3), make([]float32, w*3), dithered, nil)
	banding := func(indices []byte) float64 {
		const k = 16
		row := h / 2
		grey := func(x int) float64 { return float64(palette[int(indices[row*w+x])*3]) }
		var sumSq float64
		count := 0
		for x0 := 0; x0+k <= w; x0++ {
			var seen, truth float64
			for j := 0; j < k; j++ {
				seen += grey(x0 + j)
				truth += float64(ramp(x0 + j))
			}
			seen /= k
			truth /= k
			d := seen - truth
			sumSq += d * d
			count++
		}
		return math.Sqrt(sumSq / float64(count))
	}
	plainErr, ditherErr := banding(plain), banding(dithered)
	if !(plainErr > 3.0) {
		t.Errorf("palette should band the ramp, got %.2f", plainErr)
	}
	if !(ditherErr < 1.5) {
		t.Errorf("dithering left the ramp banded: %.2f vs %.2f undithered", ditherErr, plainErr)
	}
}

func TestDitherSkipsUndrawnPixels(t *testing.T) {
	palette := make([]byte, PaletteColors*3)
	copy(palette[3:6], []byte{255, 255, 255})
	grey := make([]byte, 0, 8*4)
	for i := 0; i < 8; i++ {
		grey = append(grey, 128, 128, 128, 255)
	}
	drawn := make([]bool, 8)
	for i := 4; i < 8; i++ {
		drawn[i] = true
	}
	cur, next := make([]float32, 8*3), make([]float32, 8*3)
	indices := bytes.Repeat([]byte{7}, 8)
	MapToIndicesDithered(palette, grey, 8, 1, cur, next, indices, drawn)
	if string(indices[:4]) != string([]byte{7, 7, 7, 7}) {
		t.Errorf("undrawn pixels changed: %v", indices[:4])
	}
	alone := make([]byte, 4)
	curA, nextA := make([]float32, 4*3), make([]float32, 4*3)
	MapToIndicesDithered(palette, grey[16:], 4, 1, curA, nextA, alone, nil)
	if !bytes.Equal(indices[4:], alone) {
		t.Errorf("drawn pixels affected by undrawn neighbors: %v vs %v", indices[4:], alone)
	}
}
