package framegeometry

import "math"

// FootageQuadAt returns where the recording lands in the output image.
func (g *FrameGeometry) FootageQuadAt(renderPx [2]float32) FootageQuad {
	rw, rh := renderPx[0], renderPx[1]
	sPx := [2]float32{g.SDst[2] * rw, g.SDst[3] * rh}
	if quad := g.ScreenTilt(sPx); quad != nil && g.Tilted() && rw > 0 && rh > 0 {
		centre := g.ScreenCenterPx(renderPx)
		at := func(fx, fy float32) [2]float32 {
			f := g.ContentToPlane([2]float32{fx, fy})
			px, py := quad.PointPx(f[0], f[1])
			return [2]float32{(centre[0] + px) / rw, (centre[1] + py) / rh}
		}
		return FootageQuad{
			Corners: [4][2]float32{
				at(0, 0), at(1, 0), at(1, 1), at(0, 1),
			},
			Projective: quad.Projective,
		}
	}
	x, y, w, h := g.SDst[0], g.SDst[1], g.SDst[2], g.SDst[3]
	return FootageQuad{
		Corners: [4][2]float32{{x, y}, {x + w, y}, {x + w, y + h}, {x, y + h}},
	}
}

// FootageAspect is the recording's width/height in its own plane.
func (g *FrameGeometry) FootageAspect(renderPx [2]float32) float32 {
	scale := g.ContentScale()
	return g.SDst[2] * renderPx[0] * scale[0] /
		float32(math.Max(float64(g.SDst[3]*renderPx[1]*scale[1]), 1e-6))
}

// ContentToPlane maps a content_cut fraction into a drawn-plane (cut) fraction.
func (g *FrameGeometry) ContentToPlane(f [2]float32) [2]float32 {
	if g.ContentCut == g.Cut {
		return f
	}
	c, k := g.ContentCut, g.Cut
	mapAxis := func(f, a0, a1, b0, b1 float32) float32 {
		den := float32(math.Max(float64(b1-b0), 1e-6))
		return (a0 + f*(a1-a0) - b0) / den
	}
	return [2]float32{
		mapAxis(f[0], c[0], c[2], k[0], k[2]),
		mapAxis(f[1], c[1], c[3], k[1], k[3]),
	}
}

// ContentScale is how many times the content exceeds the drawn plane per axis.
func (g *FrameGeometry) ContentScale() [2]float32 {
	if g.ContentCut == g.Cut {
		return [2]float32{1, 1}
	}
	c, k := g.ContentCut, g.Cut
	return [2]float32{
		(c[2] - c[0]) / float32(math.Max(float64(k[2]-k[0]), 1e-6)),
		(c[3] - c[1]) / float32(math.Max(float64(k[3]-k[1]), 1e-6)),
	}
}

// GrowQuad expands a convex quad (TL, TR, BR, BL) outward by d px per side.
func GrowQuad(pts [4][2]float32, d float32) [4][2]float32 {
	var area float32
	for i := 0; i < 4; i++ {
		a, b := pts[i], pts[(i+1)%4]
		area += a[0]*b[1] - b[0]*a[1]
	}
	side := float32(1)
	if area < 0 {
		side = -1
	}
	normal := func(i int) [2]float32 {
		a, b := pts[i], pts[(i+1)%4]
		ex, ey := b[0]-a[0], b[1]-a[1]
		length := float32(math.Max(math.Hypot(float64(ex), float64(ey)), 1e-6))
		return [2]float32{side * ey / length, -side * ex / length}
	}
	var out [4][2]float32
	for i := 0; i < 4; i++ {
		na, nb := normal((i+3)%4), normal(i)
		k := d / float32(math.Max(float64(1+na[0]*nb[0]+na[1]*nb[1]), 0.2))
		out[i] = [2]float32{
			pts[i][0] + (na[0]+nb[0])*k,
			pts[i][1] + (na[1]+nb[1])*k,
		}
	}
	return out
}
