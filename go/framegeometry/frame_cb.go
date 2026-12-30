package framegeometry

import (
	"math"

	"windowrec.local/compositor/regions"
)

func deviceGlassRGBA(dark bool) [4]float32 {
	const (
		modelAmbient = float32(0.36)
		modelDiffuse = float32(0.75)
	)
	// Keep the per-channel shader constants aligned with the Rust mirror.
	r, g, b := float32(0.031), float32(0.034), float32(0.040)
	if dark {
		r, g, b = 0.043, 0.047, 0.055
	}
	lit := modelAmbient + modelDiffuse*ModelLight[2]
	return [4]float32{r * lit, g * lit, b * lit, 1}
}

// FrameTilt is the frame plane: none under a block-layout mask, else the screen plane.
func (g *FrameGeometry) FrameTilt(renderPx [2]float32) *regions.TiltedQuad {
	if g.ScreenMask != nil {
		return nil
	}
	return g.ScreenTiltIn(renderPx)
}

// FrameCenterPx is the output-px centre of FrameBox.
func (g *FrameGeometry) FrameCenterPx(renderPx [2]float32) [2]float32 {
	b := g.FrameBox()
	return [2]float32{
		(b[0] + b[2]*0.5) * renderPx[0],
		(b[1] + b[3]*0.5) * renderPx[1],
	}
}

func (g *FrameGeometry) windowFrameCorners(margins [4]float32, renderPx [2]float32) ([4][2]float32, float32, float32) {
	ml, mt, mr, mb := margins[0], margins[1], margins[2], margins[3]
	quadPtr := g.FrameTilt(renderPx)
	var quad regions.TiltedQuad
	if quadPtr != nil {
		quad = *quadPtr
	} else {
		b := g.FrameBox()
		hw := b[2] * renderPx[0] * 0.5
		hh := b[3] * renderPx[1] * 0.5
		quad = regions.TiltedQuad{
			Corners: [4][2]float32{{-hw, -hh}, {hw, -hh}, {hw, hh}, {-hw, hh}},
			Scale:   1,
		}
	}
	corner := func(fx, fy float32) [2]float32 {
		x, y := quad.PointPx(fx, fy)
		return [2]float32{x, y}
	}
	corners := [4][2]float32{
		corner(-ml, -mt),
		corner(1+mr, -mt),
		corner(1+mr, 1+mb),
		corner(-ml, 1+mb),
	}
	return corners, quad.Scale, quad.WarpFlag()
}

// WindowFrameCB builds the frame layer that draws under the screen (mode 14 chrome,
// or mode 1 device glass when a block-layout mask is present).
func (g *FrameGeometry) WindowFrameCB(renderPx [2]float32) (LayerCB, bool) {
	frame := g.WindowFrame
	if frame == nil {
		return LayerCB{}, false
	}
	rw, rh := renderPx[0], renderPx[1]
	if frame.Kind.IsDevice() {
		if g.ScreenMask == nil {
			return LayerCB{}, false
		}
		mask := g.ScreenMask
		return LayerCB{
			Dst:      mask.Rect,
			QuadPx:   [2]float32{mask.Rect[2] * rw, mask.Rect[3] * rh},
			RadiusPx: mask.RadiusPx,
			Mode:     1,
			Color:    deviceGlassRGBA(frame.Dark),
		}, true
	}
	corners, scale, warp := g.windowFrameCorners(frame.Margins, renderPx)
	center := g.FrameCenterPx(renderPx)
	minX, maxX := float32(math.MaxFloat32), float32(-math.MaxFloat32)
	minY, maxY := float32(math.MaxFloat32), float32(-math.MaxFloat32)
	for _, c := range corners {
		minX = minF(minX, c[0])
		maxX = maxF(maxX, c[0])
		minY = minF(minY, c[1])
		maxY = maxF(maxY, c[1])
	}
	bbox := [2]float32{maxF(maxX-minX, 1), maxF(maxY-minY, 1)}
	local := func(c [2]float32) [2]float32 { return [2]float32{c[0] - minX, c[1] - minY} }
	tl, tr, br, bl := local(corners[0]), local(corners[1]), local(corners[2]), local(corners[3])
	ml, mt, mr, mb := frame.Margins[0], frame.Margins[1], frame.Margins[2], frame.Margins[3]
	b := g.FrameBox()
	sW, sH := b[2]*rw, b[3]*rh
	planePx := [2]float32{sW * (1 + ml + mr) * scale, sH * (1 + mt + mb) * scale}
	barPx := mt * sH * scale
	linePx := ml * sW * scale
	fill := [4]float32{0.925, 0.925, 0.935, 1}
	line := [4]float32{0, 0, 0, 0.16}
	if frame.Dark {
		fill = [4]float32{0.165, 0.165, 0.180, 1}
		line = [4]float32{1, 1, 1, 0.14}
	}
	return LayerCB{
		Dst:      [4]float32{(center[0] + minX) / rw, (center[1] + minY) / rh, bbox[0] / rw, bbox[1] / rh},
		Src:      [4]float32{warp, 0, 0, 0},
		QuadPx:   bbox,
		RadiusPx: frame.Radius[0] * scale,
		Mode:     14,
		Color:    fill,
		Fx:       [4]float32{tl[0], tl[1], tr[0], tr[1]},
		SrcPrev:  [4]float32{br[0], br[1], bl[0], bl[1]},
		DstPrev:  [4]float32{planePx[0], planePx[1], barPx, linePx},
		Mb:       line,
	}, true
}

// ScreenTrailCB builds the mode-18 framed-screen trail layer.
func (g *FrameGeometry) ScreenTrailCB(renderPx [2]float32, dof bool) LayerCB {
	sPx := [2]float32{g.SDst[2] * renderPx[0], g.SDst[3] * renderPx[1]}
	flat := LayerCB{
		Dst:      [4]float32{0, 0, 1, 1},
		Src:      g.ScreenSrc(g.Cut),
		QuadPx:   sPx,
		RadiusPx: g.SRadius,
		Mode:     18,
		Fx:       g.SDst,
		DstPrev:  g.SDstPrev,
		Mb:       [4]float32{g.MbTaps, g.MbAmount, 0, 0},
	}
	quadPtr := g.ScreenTiltIn(renderPx)
	trail := g.TiltTrail(renderPx)
	if quadPtr == nil || trail == nil {
		return flat
	}
	quad := *quadPtr
	c := g.ScreenCenterPx(renderPx)
	out := func(p [2]float32) [2]float32 {
		return [2]float32{(c[0] + p[0]) / renderPx[0], (c[1] + p[1]) / renderPx[1]}
	}
	tl, tr, br, bl := out(quad.Corners[0]), out(quad.Corners[1]), out(quad.Corners[2]), out(quad.Corners[3])
	ptl, ptr, pbr, pbl := out(trail.Corners[0]), out(trail.Corners[1]), out(trail.Corners[2]), out(trail.Corners[3])
	plane := TiltedScreenCB(quad, sPx, c, g.Cut, g.FocusPlane, 0, 0, dof, renderPx, nil, nil)
	res := flat
	res.QuadPx = [2]float32{sPx[0] * quad.Scale, sPx[1] * quad.Scale}
	res.RadiusPx = g.SRadius * quad.Scale
	res.Color = [4]float32{plane.Color[0], plane.Color[1], 0, 0}
	res.Fx = [4]float32{tl[0], tl[1], tr[0], tr[1]}
	res.SrcPrev = [4]float32{br[0], br[1], bl[0], bl[1]}
	res.TrailA = [4]float32{ptl[0], ptl[1], ptr[0], ptr[1]}
	res.TrailB = [4]float32{pbr[0], pbr[1], pbl[0], pbl[1]}
	res.Mb = [4]float32{g.MbTaps, g.MbAmount, 1, quad.WarpFlag()}
	res.TrailMb = plane.Mb
	return res
}

// ShadowCasterKind names what carries the screen's drop shadow.
type ShadowCasterKind int

const (
	ShadowCasterScreen ShadowCasterKind = iota
	ShadowCasterFrame
	ShadowCasterDevice
)
