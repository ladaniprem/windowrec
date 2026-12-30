package framegeometry

import (
	"math"

	"windowrec.local/compositor/scene"
)

// PrivacyMaskPadPx is the margin added around a privacy mask at rest.
const PrivacyMaskPadPx float32 = 1.0

// PrivacyMask is a privacy blur placement ready for mode 10.
type PrivacyMask struct {
	Dst        [4]float32
	QuadPx     [2]float32
	Warp       *[4][2]float32 // nil = upright rect
	Projective bool
	Strength   float32
	OvalOk     bool
}

func uprightPrivacyMask(dst [4]float32, renderPx [2]float32, strength float32) PrivacyMask {
	return PrivacyMask{
		Dst:      dst,
		QuadPx:   [2]float32{dst[2] * renderPx[0], dst[3] * renderPx[1]},
		Strength: strength,
		OvalOk:   true,
	}
}

// WarpFields returns the mode-10 warp fields (dst_prev, src_prev, mb).
func (m PrivacyMask) WarpFields() ([4]float32, [4]float32, [4]float32) {
	if m.Warp == nil {
		return [4]float32{}, [4]float32{}, [4]float32{}
	}
	tl, tr, br, bl := m.Warp[0], m.Warp[1], m.Warp[2], m.Warp[3]
	proj := float32(0)
	if m.Projective {
		proj = 1
	}
	return [4]float32{tl[0], tl[1], tr[0], tr[1]},
		[4]float32{br[0], br[1], bl[0], bl[1]},
		[4]float32{0, 0, 1, proj}
}

func unionRect(a, b [4]float32) [4]float32 {
	x0 := minF(a[0], b[0])
	y0 := minF(a[1], b[1])
	x1 := maxF(a[0]+a[2], b[0]+b[2])
	y1 := maxF(a[1]+a[3], b[1]+b[3])
	return [4]float32{x0, y0, x1 - x0, y1 - y0}
}

func padRect(r [4]float32, renderPx [2]float32, padPx float32) [4]float32 {
	px, py := padPx/renderPx[0], padPx/renderPx[1]
	return [4]float32{r[0] - px, r[1] - py, r[2] + 2*px, r[3] + 2*py}
}

// PrivacyMaskFor computes the privacy mask for an annotation: the mask follows the
// zoomed/tilted screen content so hidden material cannot show past its edge.
func (g *FrameGeometry) PrivacyMaskFor(annotation scene.SceneAnnotation, renderPx [2]float32) (PrivacyMask, bool) {
	rw, rh := renderPx[0], renderPx[1]
	x, y, w, h := annotation.X, annotation.Y, annotation.W, annotation.H
	if w <= 0 || h <= 0 || rw <= 0 || rh <= 0 {
		return PrivacyMask{}, false
	}
	if annotation.InFrameSpace() {
		dst := AnnotationDstIn([4]float32{0, 0, 1, 1}, x, y, w, h)
		dst = padRect(dst, renderPx, PrivacyMaskPadPx)
		return uprightPrivacyMask(dst, renderPx, 1), true
	}
	upright := AnnotationDstIn(g.SDst, x, y, w, h)
	zoomK := float32(1)
	if g.SAnn[3] > 0 {
		zoomK = maxF(g.SDst[3]/g.SAnn[3], 1)
	}
	if !g.Tilted() {
		trail := g.MbTaps >= 2 && g.MbAmount > 0.001 && g.SDstPrev != g.SDst
		rect := upright
		if trail {
			rect = unionRect(upright, AnnotationDstIn(g.SDstPrev, x, y, w, h))
		}
		dst := padRect(rect, renderPx, PrivacyMaskPadPx*zoomK)
		clipped := false
		if g.ScreenMask != nil {
			c, ok := g.ScreenMask.Clip(dst)
			if !ok {
				return PrivacyMask{}, false
			}
			clipped = c != dst
			dst = c
		}
		mask := uprightPrivacyMask(dst, renderPx, zoomK)
		mask.OvalOk = !trail && !clipped
		return mask, true
	}
	// Tilted screen: same quad and centre as the screen draw and cursor plan.
	sPx := [2]float32{g.SDst[2] * rw, g.SDst[3] * rh}
	quadPtr := g.ScreenTilt(sPx)
	if quadPtr == nil {
		return PrivacyMask{}, false
	}
	quad := *quadPtr
	centre := [2]float32{
		(g.SDst[0] + g.SDst[2]*0.5) * rw,
		(g.SDst[1] + g.SDst[3]*0.5) * rh,
	}
	scale := g.ContentScale()
	zoomK = zoomK * scale[1]
	contentPx := [2]float32{sPx[0] * scale[0], sPx[1] * scale[1]}
	mx := PrivacyMaskPadPx * zoomK / maxF(contentPx[0], 1)
	my := PrivacyMaskPadPx * zoomK / maxF(contentPx[1], 1)
	p0 := g.ContentToPlane([2]float32{x - mx, y - my})
	p1 := g.ContentToPlane([2]float32{x + w + mx, y + h + my})
	x0, y0, x1, y1 := p0[0], p0[1], p1[0], p1[1]
	if g.FillTilt {
		x0 = maxF(x0, 0)
		y0 = maxF(y0, 0)
		x1 = minF(x1, 1)
		y1 = minF(y1, 1)
	}
	if x1 <= x0 || y1 <= y0 {
		return PrivacyMask{}, false
	}
	at := func(fx, fy float32) [2]float32 {
		px, py := quad.PointPx(fx, fy)
		return [2]float32{centre[0] + px, centre[1] + py}
	}
	pts := [4][2]float32{at(x0, y0), at(x1, y0), at(x1, y1), at(x0, y1)}
	ew := (x1 - x0) * sPx[0]
	eh := (y1 - y0) * sPx[1]
	length := func(a, b [2]float32) float32 {
		return float32(math.Hypot(float64(b[0]-a[0]), float64(b[1]-a[1])))
	}
	tiltK := maxF(maxF(length(pts[0], pts[1])/ew, length(pts[3], pts[2])/ew),
		maxF(length(pts[0], pts[3])/eh, length(pts[1], pts[2])/eh))
	strength := maxF(zoomK*tiltK, 1)

	var trail *TiltTrail
	if t := g.TiltTrail(renderPx); t != nil && t.Corners != quad.Corners {
		trail = t
	}
	if trail != nil {
		before := quad
		before.Corners = trail.Corners
		then := func(fx, fy float32) [2]float32 {
			px, py := before.PointPx(fx, fy)
			return [2]float32{centre[0] + px, centre[1] + py}
		}
		prev := [4][2]float32{then(x0, y0), then(x1, y0), then(x1, y1), then(x0, y1)}
		reach := float32(0)
		for i := 0; i < 4; i++ {
			reach = maxF(reach, length(prev[i], pts[i]))
		}
		pts = GrowQuad(pts, reach+0.5)
	}
	minX, minY := float32(math.MaxFloat32), float32(math.MaxFloat32)
	maxX, maxY := float32(-math.MaxFloat32), float32(-math.MaxFloat32)
	for _, p := range pts {
		minX = minF(minX, p[0])
		minY = minF(minY, p[1])
		maxX = maxF(maxX, p[0])
		maxY = maxF(maxY, p[1])
	}
	quadPx := [2]float32{maxF(maxX-minX, 1), maxF(maxY-minY, 1)}
	var local [4][2]float32
	for i, p := range pts {
		local[i] = [2]float32{p[0] - minX, p[1] - minY}
	}
	dst := [4]float32{minX / rw, minY / rh, quadPx[0] / rw, quadPx[1] / rh}
	if g.ScreenMask != nil {
		c, ok := g.ScreenMask.Clip(dst)
		if !ok {
			return PrivacyMask{}, false
		}
		shift := [2]float32{(c[0] - dst[0]) * rw, (c[1] - dst[1]) * rh}
		for i := range local {
			local[i] = [2]float32{local[i][0] - shift[0], local[i][1] - shift[1]}
		}
		quadPx = [2]float32{c[2] * rw, c[3] * rh}
		dst = c
	}
	return PrivacyMask{
		Dst:        dst,
		QuadPx:     quadPx,
		Warp:       &local,
		Projective: quad.Projective,
		Strength:   strength,
		OvalOk:     trail == nil,
	}, true
}
