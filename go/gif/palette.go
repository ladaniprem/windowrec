package gif

import (
	"math"
	"sort"
)

type colorCount struct {
	c     [3]byte
	count uint32
}

type sortedPalette struct {
	r   [PaletteColors]float32
	g   [PaletteColors]float32
	b   [PaletteColors]float32
	idx [PaletteColors]uint8
}

// BuildPalette returns 255 median-cut colours plus the repeated transparent entry.
func BuildPalette(rgba []byte) []byte {
	colours := (PaletteColors - 1) * 3
	palette := make([]byte, PaletteColors*3)
	buildPaletteMedianCut(rgba, PaletteColors-1, palette[:colours])
	copy(palette[colours:colours+3], palette[:3])
	return palette
}

// BuildPaletteMedianCut fills outPalette with numColors median-cut entries.
func BuildPaletteMedianCut(rgba []byte, numColors int, outPalette []byte) {
	buildPaletteMedianCut(rgba, numColors, outPalette)
}

func buildPaletteMedianCut(rgba []byte, numColors int, outPalette []byte) {
	if numColors <= 0 {
		return
	}
	hist := make(map[[3]byte]uint32)
	for i := 0; i+3 < len(rgba); i += 4 {
		c := [3]byte{rgba[i], rgba[i+1], rgba[i+2]}
		hist[c]++
	}
	if len(hist) == 0 {
		for i := range outPalette {
			outPalette[i] = 0
		}
		return
	}
	entries := make([]colorCount, 0, len(hist))
	for c, n := range hist {
		entries = append(entries, colorCount{c: c, count: n})
	}
	sort.Slice(entries, func(i, j int) bool {
		for k := 0; k < 3; k++ {
			if entries[i].c[k] != entries[j].c[k] {
				return entries[i].c[k] < entries[j].c[k]
			}
		}
		return entries[i].count < entries[j].count
	})
	buckets := [][]colorCount{entries}
	for len(buckets) < numColors {
		bestIdx := 0
		bestRange := uint32(0)
		for i, b := range buckets {
			if len(b) < 2 {
				continue
			}
			m := maxU32(channelRange(b, 0), maxU32(channelRange(b, 1), channelRange(b, 2)))
			if m > bestRange {
				bestRange = m
				bestIdx = i
			}
		}
		if bestRange == 0 {
			break
		}
		b := buckets[bestIdx]
		r, g, bl := channelRange(b, 0), channelRange(b, 1), channelRange(b, 2)
		axis := 2
		if r >= g && r >= bl {
			axis = 0
		} else if g >= bl {
			axis = 1
		}
		buckets = append(buckets[:bestIdx], buckets[bestIdx+1:]...)
		var total uint64
		for _, e := range b {
			total += uint64(e.count)
		}
		half := total / 2
		// stable sort by chosen channel
		sort.SliceStable(b, func(i, j int) bool { return b[i].c[axis] < b[j].c[axis] })
		var acc uint64
		split := len(b)
		for i, e := range b {
			acc += uint64(e.count)
			if acc >= half {
				split = i + 1
				break
			}
		}
		if split == 0 {
			split = 1
		} else if split >= len(b) {
			split = len(b) - 1
		}
		left := b[:split]
		right := append([]colorCount{}, b[split:]...)
		if len(right) == 0 {
			right = append([]colorCount{}, b[len(b)-1:]...)
			left = b[:len(b)-1]
		}
		buckets = append(buckets, left, right)
	}
	for i := 0; i*3+2 < len(outPalette); i++ {
		var avg [3]byte
		if i < len(buckets) && len(buckets[i]) > 0 {
			avg = bucketAverage(buckets[i])
		} else if len(buckets) > 0 && len(buckets[0]) > 0 {
			avg = bucketAverage(buckets[0])
		}
		outPalette[i*3] = avg[0]
		outPalette[i*3+1] = avg[1]
		outPalette[i*3+2] = avg[2]
	}
}

func channelRange(b []colorCount, ch int) uint32 {
	if len(b) == 0 {
		return 0
	}
	minV, maxV := b[0].c[ch], b[0].c[ch]
	for _, e := range b[1:] {
		if e.c[ch] < minV {
			minV = e.c[ch]
		}
		if e.c[ch] > maxV {
			maxV = e.c[ch]
		}
	}
	return uint32(maxV - minV)
}

func bucketAverage(b []colorCount) [3]byte {
	var rSum, gSum, bSum, n uint64
	for _, e := range b {
		rSum += uint64(e.c[0]) * uint64(e.count)
		gSum += uint64(e.c[1]) * uint64(e.count)
		bSum += uint64(e.c[2]) * uint64(e.count)
		n += uint64(e.count)
	}
	if n == 0 {
		return [3]byte{}
	}
	return [3]byte{byte(rSum / n), byte(gSum / n), byte(bSum / n)}
}

func newSortedPalette(paletteRGB []byte) sortedPalette {
	order := make([]int, PaletteColors)
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(i, j int) bool {
		return paletteRGB[order[i]*3] < paletteRGB[order[j]*3]
	})
	var p sortedPalette
	for s, k := range order {
		p.r[s] = float32(paletteRGB[k*3])
		p.g[s] = float32(paletteRGB[k*3+1])
		p.b[s] = float32(paletteRGB[k*3+2])
		p.idx[s] = uint8(k)
	}
	return p
}

func (p *sortedPalette) nearest(cr, cg, cb float32, hint int) (uint8, int) {
	dist := func(s int) float32 {
		dr := cr - p.r[s]
		dg := cg - p.g[s]
		db := cb - p.b[s]
		return dr*dr + dg*dg + db*db
	}
	best := hint
	bestDist := dist(hint)
	consider := func(s int) {
		d := dist(s)
		if d < bestDist || (d == bestDist && p.idx[s] < p.idx[best]) {
			bestDist = d
			best = s
		}
	}
	start := sort.Search(PaletteColors, func(i int) bool { return p.r[i] >= cr })
	for s := start; s < PaletteColors; s++ {
		dr := p.r[s] - cr
		if dr*dr > bestDist {
			break
		}
		consider(s)
	}
	for s := start - 1; s >= 0; s-- {
		dr := cr - p.r[s]
		if dr*dr > bestDist {
			break
		}
		consider(s)
	}
	return p.idx[best], best
}

// MapToIndices maps RGBA pixels to the nearest palette index exactly.
func MapToIndices(paletteRGB, rgba []byte, indices []byte) {
	pal := newSortedPalette(paletteRGB)
	hint := 0
	for i := range indices {
		base := i * 4
		idx, pos := pal.nearest(float32(rgba[base]), float32(rgba[base+1]), float32(rgba[base+2]), hint)
		indices[i] = idx
		hint = pos
	}
}

// MapToIndicesDithered maps with fused Floyd-Steinberg error diffusion. When
// drawn is non-nil, false pixels are skipped and left for the caller.
func MapToIndicesDithered(paletteRGB, rgba []byte, width, height uint32, errCur, errNext []float32, indices []byte, drawn []bool) {
	w, h := int(width), int(height)
	for i := range errCur {
		errCur[i] = 0
	}
	for i := range errNext {
		errNext[i] = 0
	}
	pal := newSortedPalette(paletteRGB)
	hint := 0
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			if drawn != nil && (y*w+x >= len(drawn) || !drawn[y*w+x]) {
				continue
			}
			base := (y*w + x) * 4
			e := x * 3
			cr := clampByte(float32(rgba[base]) + errCur[e])
			cg := clampByte(float32(rgba[base+1]) + errCur[e+1])
			cb := clampByte(float32(rgba[base+2]) + errCur[e+2])
			idx, pos := pal.nearest(cr, cg, cb, hint)
			hint = pos
			bestIdx := int(idx)
			indices[y*w+x] = idx
			er := cr - float32(paletteRGB[bestIdx*3])
			eg := cg - float32(paletteRGB[bestIdx*3+1])
			eb := cb - float32(paletteRGB[bestIdx*3+2])
			spread := func(slot []float32, base int, f float32) {
				slot[base] += er * f
				slot[base+1] += eg * f
				slot[base+2] += eb * f
			}
			if x+1 < w {
				spread(errCur, e+3, 7.0/16.0)
				spread(errNext, e+3, 1.0/16.0)
			}
			if x > 0 {
				spread(errNext, e-3, 3.0/16.0)
			}
			spread(errNext, e, 5.0/16.0)
		}
		copy(errCur, errNext)
		for i := range errNext {
			errNext[i] = 0
		}
	}
}

func clampByte(v float32) float32 {
	if math.IsNaN(float64(v)) || v < 0 {
		return 0
	}
	if v > 255 {
		return 255
	}
	return v
}

func maxU32(a, b uint32) uint32 {
	if a > b {
		return a
	}
	return b
}
