package framegeometry

import (
	"math"

	"windowrec.local/compositor/regions"
	"windowrec.local/compositor/scene"
)

const (
	DevDeckLen          = 1.30
	DevDeckEyeClearance = 0.0178
	DevHingeMinRad      = 1.047198
	DevHingeMaxRad      = 2.356194
	DevDeckThick        = 0.0446
	DevDeckThickFront   = 0.0391
	DevDeckGap          = 0.0093
	DevNeckW            = 0.255
	DevNeckLen          = 0.177
	DevFootW            = 0.456
	DevFootH            = 0.0456
	DevStandZ           = 0.0219
	DevFootZ            = 0.195
	DevOverlapPx        = 1.25
	DevEyeMin           = 9.6
	DevNear             = 0.16
	DevNearBand         = 0.1
)

func boxCorners(lo, hi [3]float32) [8][3]float32 {
	var out [8][3]float32
	for i := 0; i < 8; i++ {
		x := lo[0]
		if i&1 != 0 {
			x = hi[0]
		}
		y := lo[1]
		if i&2 != 0 {
			y = hi[1]
		}
		z := lo[2]
		if i&4 != 0 {
			z = hi[2]
		}
		out[i] = [3]float32{x, y, z}
	}
	return out
}

// DeviceDeckAngle is the laptop deck angle from the screen plane, in radians.
func DeviceDeckAngle(half [2]float32, chin, thick float32) float32 {
	p := max2(2*minF(half[0], half[1])*regions.PerspectiveFactor, DevEyeMin)
	h := half[1] + chin
	ratio := (p + thick*0.5) / maxF(h-DevDeckEyeClearance, 1e-3)
	opening := float32(math.Atan(float64(ratio)))
	opening = clamp(opening, DevHingeMinRad, DevHingeMaxRad)
	return float32(math.Pi) - opening
}

// DeviceThickness is the device body thickness in frame units.
func DeviceThickness(kind scene.SceneFrame) float32 {
	switch kind {
	case scene.FrameLaptop, scene.FrameMonitor:
		return 0.0284
	case scene.FramePhone:
		return 0.05
	default:
		return 0
	}
}

// DeviceNearPlane is the near-plane height in front of the screen for a real camera.
func DeviceNearPlane(cameraDist float32, half [2]float32) float32 {
	rest := regions.PerspectiveFactor * 2 * minF(half[0], half[1])
	return DevNear * DevEyeMin * cameraDist / maxF(rest, 1e-4)
}

// DeviceKindID is the shader device id (1 laptop, 2 phone, 3 monitor).
func DeviceKindID(kind scene.SceneFrame) float32 {
	switch kind {
	case scene.FrameLaptop:
		return 1
	case scene.FramePhone:
		return 2
	case scene.FrameMonitor:
		return 3
	default:
		return 0
	}
}

// DeviceView is the camera that sees the screen plane from a ray-marched layer.
type DeviceView struct {
	Rot         [3]float32
	Perspective float32
	Offset      [2]float32
	Unit        float32
	Center      [2]float32
	Half        [2]float32
}

// BodyMargins converts frame fractions to model units.
func (v *DeviceView) BodyMargins(m [4]float32) [4]float32 {
	w, h := 2*v.Half[0], 2*v.Half[1]
	return [4]float32{m[0] * w, m[1] * h, m[2] * w, m[3] * h}
}

// BodyRect returns body centre and half-size in model units.
func (v *DeviceView) BodyRect(m [4]float32) ([2]float32, [2]float32) {
	b := v.BodyMargins(m)
	l, t, r, bt := b[0], b[1], b[2], b[3]
	return [2]float32{(r - l) * 0.5, (bt - t) * 0.5},
		[2]float32{v.Half[0] + (l+r)*0.5, v.Half[1] + (t+bt)*0.5}
}

// PlaneEye returns the lens eye in the plane frame (model units).
func (v *DeviceView) PlaneEye() [3]float32 {
	e := regions.RotatePointInv([3]float32{-v.Offset[0], -v.Offset[1], v.Perspective}, v.Rot)
	return [3]float32{e[0] / v.Unit, e[1] / v.Unit, e[2] / v.Unit}
}

// ModelEye returns the model's eye, clamped to the screen-centre line and at least DevEyeMin away.
func (v *DeviceView) ModelEye() [3]float32 {
	e := v.PlaneEye()
	e[1] = minF(e[1], 0)
	length := float32(math.Max(math.Sqrt(float64(e[0]*e[0]+e[1]*e[1]+e[2]*e[2])), 1e-3))
	scale := maxF(DevEyeMin/length, 1)
	return [3]float32{e[0] * scale, e[1] * scale, e[2] * scale}
}

// NearPlane returns the model near-plane height.
func (v *DeviceView) NearPlane() float32 {
	e := v.PlaneEye()
	axis := regions.RotatePointInv([3]float32{0, 0, -1}, v.Rot)
	return DeviceNearPlane(e[2]/maxF(-axis[2], 1e-3), v.Half)
}

// Project maps a model-space point to output px through the model eye and plane lens.
func (v *DeviceView) Project(p [3]float32) ([2]float32, bool) {
	eye := v.ModelEye()
	dz := eye[2] - p[2]
	if !(dz > 1e-4) {
		return [2]float32{}, false
	}
	k := eye[2] / dz
	qx := eye[0] + (p[0]-eye[0])*k
	qy := eye[1] + (p[1]-eye[1])*k
	w := regions.RotatePoint([3]float32{qx * v.Unit, qy * v.Unit, 0}, v.Rot)
	d := v.Perspective - w[2]
	if !(d > 1e-3) {
		return [2]float32{}, false
	}
	f := v.Perspective / d
	return [2]float32{
		v.Center[0] + (w[0]+v.Offset[0])*f,
		v.Center[1] + (w[1]+v.Offset[1])*f,
	}, true
}

// ModelPoints returns the aligned boxes that contain the model (body + deck/stand).
func (v *DeviceView) ModelPoints(kind scene.SceneFrame, c, h [2]float32, t, deckAngle float32) [][3]float32 {
	base := boxCorners([3]float32{c[0] - h[0], c[1] - h[1], -t}, [3]float32{c[0] + h[0], c[1] + h[1], 0})
	pts := make([][3]float32, 0, 24)
	pts = append(pts, base[:]...)
	switch kind {
	case scene.FrameLaptop:
		hinge := [3]float32{0, c[1] + h[1], -t * 0.5}
		ca, sa := float32(math.Cos(float64(deckAngle))), float32(math.Sin(float64(deckAngle)))
		deck := boxCorners(
			[3]float32{-h[0], DevDeckGap, -DevDeckThick},
			[3]float32{h[0], DevDeckGap + DevDeckLen, 0},
		)
		for _, q := range deck {
			pts = append(pts, [3]float32{
				hinge[0] + q[0],
				hinge[1] + q[1]*ca - q[2]*sa,
				hinge[2] + q[1]*sa + q[2]*ca,
			})
		}
	case scene.FrameMonitor:
		y0 := c[1] + h[1]
		z0 := -t * 0.5
		neck := boxCorners(
			[3]float32{-DevNeckW, y0 - 0.01, z0 - DevStandZ},
			[3]float32{DevNeckW, y0 + DevNeckLen, z0},
		)
		pts = append(pts, neck[:]...)
		foot := boxCorners(
			[3]float32{-DevFootW, y0 + DevNeckLen - 0.01, z0 - DevFootZ},
			[3]float32{DevFootW, y0 + DevNeckLen + DevFootH, z0},
		)
		pts = append(pts, foot[:]...)
	}
	return pts
}

// Footprint returns the padded output-px bbox containing the whole model.
func (v *DeviceView) Footprint(kind scene.SceneFrame, c, h [2]float32, t, deckAngle float32) ([4]float32, bool) {
	b := [4]float32{float32(math.MaxFloat32), float32(math.MaxFloat32), float32(-math.MaxFloat32), float32(-math.MaxFloat32)}
	for _, p := range v.ModelPoints(kind, c, h, t, deckAngle) {
		q, ok := v.Project(p)
		if !ok {
			return [4]float32{}, false
		}
		b[0] = minF(b[0], q[0])
		b[1] = minF(b[1], q[1])
		b[2] = maxF(b[2], q[0])
		b[3] = maxF(b[3], q[1])
	}
	const padPx float32 = 2
	return [4]float32{b[0] - padPx, b[1] - padPx, b[2] + padPx, b[3] + padPx}, true
}

// FrameUnitPx uses FrameBox for the frame unit computation.
func (g *FrameGeometry) FrameUnitPx(renderPx [2]float32) float32 {
	b := g.FrameBox()
	return FrameUnitPx([2]float32{b[2] * renderPx[0], b[3] * renderPx[1]}, renderPx)
}

// DeviceViewFor builds the ray-march camera for the current frame, or nil if degenerate.
func (g *FrameGeometry) DeviceViewFor(renderPx [2]float32) (*DeviceView, bool) {
	rw, rh := renderPx[0], renderPx[1]
	b := g.FrameBox()
	sW, sH := b[2]*rw, b[3]*rh
	if !(sW > 1) || !(sH > 1) {
		return nil, false
	}
	quad := g.FrameTilt(renderPx)
	perspective := minF(sW, sH) * regions.PerspectiveFactor
	var rot [3]float32
	var offset [2]float32
	scale := float32(1)
	if quad != nil {
		if quad.Perspective > 1 {
			perspective = quad.Perspective
		}
		rot = quad.Rot
		offset = quad.Offset
		scale = quad.Scale
	}
	u := g.FrameUnitPx(renderPx)
	unit := u * scale
	if !(unit > 1) {
		return nil, false
	}
	return &DeviceView{
		Rot:         rot,
		Perspective: perspective,
		Offset:      offset,
		Unit:        unit,
		Center:      g.FrameCenterPx(renderPx),
		Half:        [2]float32{0.5 * sW / u, 0.5 * sH / u},
	}, true
}

// DeviceFrameCB builds the modelled device layer (mode 17), drawn after the screen.
func (g *FrameGeometry) DeviceFrameCB(renderPx [2]float32) (LayerCB, bool) {
	frame := g.WindowFrame
	if frame == nil || !frame.Kind.IsDevice() {
		return LayerCB{}, false
	}
	rw, rh := renderPx[0], renderPx[1]
	view, ok := g.DeviceViewFor(renderPx)
	if !ok {
		return LayerCB{}, false
	}
	bodyC, bodyH := view.BodyRect(frame.Margins)
	thick := DeviceThickness(frame.Kind)
	bm := view.BodyMargins(frame.Margins)
	bl, bt, br, bb := bm[0], bm[1], bm[2], bm[3]
	deckAngle := DeviceDeckAngle(view.Half, bb, thick)
	u := g.FrameUnitPx(renderPx)
	apertureRadius := g.FrameScreenRadius() / u
	overlap := DevOverlapPx / maxF(view.Unit, 1)
	inner := maxF(apertureRadius-overlap, 0)
	var top, bottom float32
	if shell, ok := DeviceShellRadius(frame.Kind); ok {
		top, bottom = shell[0], shell[1]
	} else {
		top = ConcentricRadius(inner, bl+overlap, bt+overlap)
		bottom = ConcentricRadius(inner, bl+overlap, bb+overlap)
	}
	fp, ok := view.Footprint(frame.Kind, bodyC, bodyH, thick, deckAngle)
	if !ok {
		return LayerCB{}, false
	}
	x0, y0 := float32(math.Floor(float64(fp[0]))), float32(math.Floor(float64(fp[1])))
	x1, y1 := float32(math.Ceil(float64(fp[2]))), float32(math.Ceil(float64(fp[3])))
	bw := maxF(x1-x0, 1)
	bh := maxF(y1-y0, 1)
	var r [3]float32
	for i := 0; i < 3; i++ {
		r[i] = float32(float64(view.Rot[i]) * math.Pi / 180)
	}
	dark := float32(0)
	if frame.Dark {
		dark = 1
	}
	return LayerCB{
		Dst:      [4]float32{x0 / rw, y0 / rh, bw / rw, bh / rh},
		Src:      [4]float32{x0 - view.Center[0], y0 - view.Center[1], view.Perspective, view.Unit},
		QuadPx:   [2]float32{bw, bh},
		RadiusPx: top,
		Mode:     17,
		Color:    [4]float32{DeviceKindID(frame.Kind), dark, bottom, 1},
		Fx:       [4]float32{r[0], r[1], r[2], thick},
		SrcPrev:  [4]float32{bl, bt, br, bb},
		Mb:       [4]float32{view.Half[0], view.Half[1], view.Offset[0], view.Offset[1]},
		DstPrev:  [4]float32{deckAngle, apertureRadius, overlap, 0},
	}, true
}

// DeviceShadowCB builds the device shadow layer (mode 17 shadow variant).
func (g *FrameGeometry) DeviceShadowCB(renderPx [2]float32, spread float32, offset [2]float32, opacity float32) (LayerCB, bool) {
	cb, ok := g.DeviceFrameCB(renderPx)
	if !ok {
		return LayerCB{}, false
	}
	rw, rh := renderPx[0], renderPx[1]
	spread = maxF(spread, 0.5)
	dx, dy := cb.Dst[0]*rw, cb.Dst[1]*rh
	x0 := float32(math.Floor(float64(dx - spread + offset[0])))
	y0 := float32(math.Floor(float64(dy - spread + offset[1])))
	x1 := float32(math.Ceil(float64(dx + cb.QuadPx[0] + spread + offset[0])))
	y1 := float32(math.Ceil(float64(dy + cb.QuadPx[1] + spread + offset[1])))
	bw, bh := x1-x0, y1-y0
	cb.Dst = [4]float32{x0 / rw, y0 / rh, bw / rw, bh / rh}
	cb.QuadPx = [2]float32{bw, bh}
	cb.Src[0] += x0 - offset[0] - dx
	cb.Src[1] += y0 - offset[1] - dy
	cb.Color[3] = opacity
	cb.DstPrev[3] = spread
	return cb, true
}

// ShadowCaster is what carries the screen's drop shadow and with which silhouette.
type ShadowCaster struct {
	IsTilted bool
	Dst      [4]float32
	SizePx   [2]float32
	Radius   float32
	Corners  [4][2]float32
	CenterPx [2]float32
	Mask     *ScreenMask
}

// ShadowCasterFor chooses the shadow bearer for this frame.
func (g *FrameGeometry) ShadowCasterFor(renderPx [2]float32) ShadowCaster {
	if frame := g.WindowFrame; frame != nil {
		if g.FrameTilt(renderPx) == nil {
			ml, mt, mr, mb := frame.Margins[0], frame.Margins[1], frame.Margins[2], frame.Margins[3]
			d := g.FrameBox()
			dst := [4]float32{
				d[0] - ml*d[2],
				d[1] - mt*d[3],
				d[2] * (1 + ml + mr),
				d[3] * (1 + mt + mb),
			}
			return ShadowCaster{
				Dst:    dst,
				SizePx: [2]float32{dst[2] * renderPx[0], dst[3] * renderPx[1]},
				Radius: frame.Radius[0],
			}
		}
		corners, scale, _ := g.windowFrameCorners(frame.Margins, renderPx)
		return ShadowCaster{
			IsTilted: true,
			Corners:  corners,
			CenterPx: g.FrameCenterPx(renderPx),
			Radius:   frame.Radius[0] * scale,
		}
	}
	quad := g.ScreenTiltIn(renderPx)
	if g.ScreenMask != nil && quad == nil {
		mask := g.ScreenMask
		return ShadowCaster{
			Dst:    mask.Rect,
			SizePx: [2]float32{mask.Rect[2] * renderPx[0], mask.Rect[3] * renderPx[1]},
			Radius: mask.RadiusPx,
		}
	}
	if quad == nil {
		return ShadowCaster{
			Dst:    g.SDst,
			SizePx: [2]float32{g.SDst[2] * renderPx[0], g.SDst[3] * renderPx[1]},
			Radius: g.SRadius,
		}
	}
	return ShadowCaster{
		IsTilted: true,
		Corners:  quad.Corners,
		CenterPx: g.ScreenCenterPx(renderPx),
		Radius:   g.SRadius * quad.Scale,
		Mask:     g.ScreenMask,
	}
}
