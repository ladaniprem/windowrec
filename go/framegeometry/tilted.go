package framegeometry

import (
	"math"

	"windowrec.local/compositor/regions"
	"windowrec.local/compositor/scene"
)

// CameraLightGain is the lighting gain of the real camera ("lamp on the camera").
const CameraLightGain = 0.2

// TiltedScreenCB builds the tilted screen layer (mode 8).
func TiltedScreenCB(
	quad regions.TiltedQuad,
	sPx, centerPx [2]float32,
	src [4]float32,
	focusPlane [2]float32,
	radius, topLiftPx float32,
	dof bool,
	renderPx [2]float32,
	mask *ScreenMask,
	trail *TiltTrail,
) LayerCB {
	rw, rh := renderPx[0], renderPx[1]
	corners := quad.Corners
	planePx := [2]float32{sPx[0] * quad.Scale, sPx[1] * quad.Scale}
	minX, maxX := float32(math.MaxFloat32), float32(-math.MaxFloat32)
	minY, maxY := float32(math.MaxFloat32), float32(-math.MaxFloat32)
	for _, c := range corners {
		minX = minF(minX, c[0])
		maxX = maxF(maxX, c[0])
		minY = minF(minY, c[1])
		maxY = maxF(maxY, c[1])
	}
	bboxW := maxF(maxX-minX, 1)
	bboxH := maxF(maxY-minY, 1)
	local := func(c [2]float32) [2]float32 { return [2]float32{c[0] - minX, c[1] - minY} }
	tl := local(corners[0])
	tr := local(corners[1])
	br := local(corners[2])
	bl := local(corners[3])
	light := [4]float32{}
	if quad.Lamp {
		eye := regions.RotatePointInv([3]float32{-quad.Offset[0], -quad.Offset[1], quad.Perspective}, quad.Rot)
		e2 := eye[0]*eye[0] + eye[1]*eye[1] + eye[2]*eye[2]
		k := 2 * CameraLightGain / maxF(e2, 1e-6)
		light = [4]float32{k * planePx[0] * eye[0], k * planePx[1] * eye[1], 0, 0}
	}
	topLiftFlag := float32(0)
	if topLiftPx > 0 {
		topLiftFlag = 1
	}
	cb := LayerCB{
		Dst:      [4]float32{(centerPx[0] + minX) / rw, (centerPx[1] + minY) / rh, bboxW / rw, bboxH / rh},
		Src:      src,
		QuadPx:   [2]float32{bboxW, bboxH},
		RadiusPx: radius * quad.Scale,
		Mode:     8,
		Color:    [4]float32{light[0], light[1], topLiftPx * quad.Scale, light[3]},
		Fx:       [4]float32{tl[0], tl[1], tr[0], tr[1]},
		SrcPrev:  [4]float32{br[0], br[1], bl[0], bl[1]},
		DstPrev:  [4]float32{planePx[0], planePx[1], topLiftFlag, quad.WarpFlag()},
		Mb:       quad.DepthMb(sPx, focusPlane, dof),
	}
	if trail != nil {
		a := local(trail.Corners[0])
		b := local(trail.Corners[1])
		c := local(trail.Corners[2])
		d := local(trail.Corners[3])
		cb.TrailA = [4]float32{a[0], a[1], b[0], b[1]}
		cb.TrailB = [4]float32{c[0], c[1], d[0], d[1]}
		cb.TrailMb = [4]float32{trail.Mb[0], trail.Mb[1], 0, 0}
	}
	if mask != nil {
		ReframeWarped(&cb, mask.Rect, renderPx)
		if mask.SquareTop {
			cb.Color[3] = -mask.RadiusPx
		} else {
			cb.Color[3] = mask.RadiusPx
		}
	}
	return cb
}

// ScreenTopLiftPx is how far the window frame's inner outline rises above the screen top.
func (g *FrameGeometry) ScreenTopLiftPx(renderPx [2]float32) float32 {
	if g.WindowFrame == nil {
		return 0
	}
	if g.ScreenMask != nil && g.Tilted() {
		return 0
	}
	f := g.WindowFrame
	if f.Kind != scene.FrameWindow {
		return 0
	}
	b := g.FrameBox()
	sW, sH := b[2]*renderPx[0], b[3]*renderPx[1]
	return maxF(f.Margins[1]*sH-f.Margins[0]*sW, 0)
}

// QuadShadowCB builds a drop-shadow layer (mode 12) for a projected quad.
func QuadShadowCB(corners [4][2]float32, radius, spread, opacity float32, renderPx [2]float32) LayerCB {
	minX, maxX := float32(math.MaxFloat32), float32(-math.MaxFloat32)
	minY, maxY := float32(math.MaxFloat32), float32(-math.MaxFloat32)
	for _, c := range corners {
		minX = minF(minX, c[0])
		maxX = maxF(maxX, c[0])
		minY = minF(minY, c[1])
		maxY = maxF(maxY, c[1])
	}
	boxW := (maxX - minX) + 2*spread
	boxH := (maxY - minY) + 2*spread
	local := func(c [2]float32) [2]float32 {
		return [2]float32{c[0] - minX + spread, c[1] - minY + spread}
	}
	tl := local(corners[0])
	tr := local(corners[1])
	br := local(corners[2])
	bl := local(corners[3])
	return LayerCB{
		Dst:      [4]float32{(minX - spread) / renderPx[0], (minY - spread) / renderPx[1], boxW / renderPx[0], boxH / renderPx[1]},
		QuadPx:   [2]float32{boxW, boxH},
		RadiusPx: radius,
		Mode:     12,
		Color:    [4]float32{0, 0, 0, opacity},
		Fx:       [4]float32{tl[0], tl[1], tr[0], tr[1]},
		SrcPrev:  [4]float32{br[0], br[1], bl[0], bl[1]},
		Mb:       [4]float32{0, spread, 1, 0},
	}
}

// QuadShadowMaxRadius is the largest inset radius mode 12 accepts on the quad.
func QuadShadowMaxRadius(c [4][2]float32) float32 {
	distToLine := func(p, a, b [2]float32) float32 {
		ex, ey := b[0]-a[0], b[1]-a[1]
		num := float32(math.Abs(float64((p[0]-a[0])*ey - (p[1]-a[1])*ex)))
		return num / float32(math.Max(math.Hypot(float64(ex), float64(ey)), 1e-6))
	}
	mid := func(a, b [2]float32) [2]float32 { return [2]float32{(a[0] + b[0]) * 0.5, (a[1] + b[1]) * 0.5} }
	halfMin := float32(math.MaxFloat32)
	for k := 0; k < 4; k++ {
		a, b := c[k], c[(k+1)%4]
		o0, o1 := c[(k+2)%4], c[(k+3)%4]
		d := distToLine(mid(o0, o1), a, b) * 0.5
		halfMin = minF(halfMin, d)
	}
	return 0.8 * halfMin
}

// EaseInOutCubic is the cubic ease in/out.
func EaseInOutCubic(x float32) float32 {
	x = clamp(x, 0, 1)
	if x < 0.5 {
		return 4 * x * x * x
	}
	t := -2*x + 2
	return 1 - t*t*t/2
}

// Lerp interpolates a scalar; Lerp4 interpolates a vec4.
func Lerp(a, b, t float32) float32 { return a + (b-a)*t }
func Lerp4(a, b [4]float32, t float32) [4]float32 {
	return [4]float32{
		a[0] + (b[0]-a[0])*t,
		a[1] + (b[1]-a[1])*t,
		a[2] + (b[2]-a[2])*t,
		a[3] + (b[3]-a[3])*t,
	}
}
