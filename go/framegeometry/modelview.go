package framegeometry

import (
	"math"

	"windowrec.local/compositor/regions"
)

// ModelView is the camera and pose of a modelled cursor placed at a tilted placement.
type ModelView struct {
	Rot         [3]float32
	Perspective float32
	Offset      [2]float32
	Unit        float32
	Tip         [3]float32
	Anchor      [2]float32
	Center      [2]float32
	Half        [2]float32
	Pose        CursorPose
	Shape       SpriteShape
}

// NewModelView builds the view; ok=false for an upright placement or a degenerate camera.
func NewModelView(placement CursorPlacement, sizePx float32, pose CursorPose, shape SpriteShape) (*ModelView, bool) {
	if !placement.Tilted {
		return nil, false
	}
	quad := placement.Quad
	s := quad.Scale
	half := [2]float32{placement.ScreenPx[0] * s * 0.5, placement.ScreenPx[1] * s * 0.5}
	perspective := quad.Perspective
	unit := sizePx * s
	eye := regions.RotatePointInv([3]float32{-quad.Offset[0], -quad.Offset[1], perspective}, quad.Rot)
	if !(unit > 0) || !(eye[2] > 1e-3) {
		return nil, false
	}
	ground := [3]float32{
		(placement.PlanePt[0] - 0.5) * 2 * half[0],
		(placement.PlanePt[1] - 0.5) * 2 * half[1],
		0,
	}
	height := unit * (pose.Clearance + shape.ContactLift(pose.Pitch))
	k := height / eye[2]
	tip := [3]float32{
		ground[0] + (eye[0]-ground[0])*k,
		ground[1] + (eye[1]-ground[1])*k,
		height,
	}
	v := &ModelView{
		Rot:         quad.Rot,
		Perspective: perspective,
		Offset:      quad.Offset,
		Unit:        unit,
		Tip:         tip,
		Center:      placement.CenterPx,
		Half:        half,
		Pose:        pose,
		Shape:       shape,
	}
	exact, ok := v.Project(ground)
	if !ok {
		return nil, false
	}
	bx, by := quad.PointPx(placement.PlanePt[0], placement.PlanePt[1])
	v.Anchor = [2]float32{placement.CenterPx[0] + bx - exact[0], placement.CenterPx[1] + by - exact[1]}
	return v, true
}

// ModelToPlane maps a model-space point to plane space: pitch, yaw, scale, hotspot.
func (v *ModelView) ModelToPlane(q [3]float32) [3]float32 {
	cp, sp := float32(math.Cos(float64(v.Pose.Pitch))), float32(math.Sin(float64(v.Pose.Pitch)))
	cy, sy := float32(math.Cos(float64(v.Pose.Yaw))), float32(math.Sin(float64(v.Pose.Yaw)))
	x, y, z := q[0], q[1]*cp-q[2]*sp, q[1]*sp+q[2]*cp
	x, y = x*cy-y*sy, x*sy+y*cy
	return [3]float32{v.Tip[0] + v.Unit*x, v.Tip[1] + v.Unit*y, v.Tip[2] + v.Unit*z}
}

// Project maps a plane-space point to output px via exact perspective plus the anchor.
func (v *ModelView) Project(p [3]float32) ([2]float32, bool) {
	w := regions.RotatePoint(p, v.Rot)
	d := v.Perspective - w[2]
	if !(d > 1e-3) {
		return [2]float32{}, false
	}
	f := v.Perspective / d
	x, y := w[0]+v.Offset[0], w[1]+v.Offset[1]
	return [2]float32{v.Center[0] + v.Anchor[0] + x*f, v.Center[1] + v.Anchor[1] + y*f}, true
}

// Light returns the light direction in plane space.
func (v *ModelView) Light() [3]float32 {
	return regions.RotatePointInv(ModelLight, v.Rot)
}

// Footprint returns the conservative output-px bbox containing the model and its shadow.
func (v *ModelView) Footprint() ([4]float32, bool) {
	lo, hi := v.Shape.ModelBox()
	light := v.Light()
	lz := float32(math.Max(float64(light[2]), 0.2))
	var corners [8][3]float32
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
		corners[i] = v.ModelToPlane([3]float32{x, y, z})
	}
	top := float32(0)
	for _, p := range corners {
		if p[2] > top {
			top = p[2]
		}
	}
	top /= v.Unit
	penumbra := float32(math.Min(float64((top+ModelShadowPad)/lz/ModelSoftness), float64(ModelShadowPad)))
	reach := (penumbra/lz + ModelContactRadius) * v.Unit
	b := [4]float32{float32(math.MaxFloat32), float32(math.MaxFloat32), float32(-math.MaxFloat32), float32(-math.MaxFloat32)}
	add := func(p [2]float32) {
		b[0] = float32(math.Min(float64(b[0]), float64(p[0])))
		b[1] = float32(math.Min(float64(b[1]), float64(p[1])))
		b[2] = float32(math.Max(float64(b[2]), float64(p[0])))
		b[3] = float32(math.Max(float64(b[3]), float64(p[1])))
	}
	offsets := [4][2]float32{{-reach, -reach}, {reach, -reach}, {reach, reach}, {-reach, reach}}
	for _, p := range corners {
		pp, ok := v.Project(p)
		if !ok {
			return [4]float32{}, false
		}
		add(pp)
		h := float32(math.Max(float64(p[2]), 0)) / lz
		g := [2]float32{p[0] - light[0]*h, p[1] - light[1]*h}
		for _, off := range offsets {
			gp, ok := v.Project([3]float32{g[0] + off[0], g[1] + off[1], 0})
			if !ok {
				return [4]float32{}, false
			}
			add(gp)
		}
	}
	const padPx float32 = 2
	return [4]float32{b[0] - padPx, b[1] - padPx, b[2] + padPx, b[3] + padPx}, true
}

// CursorModelCB builds the modelled cursor LayerCB (mode 15).
func CursorModelCB(placement CursorPlacement, sizePx float32, pose CursorPose, shape SpriteShape, alpha float32, clip [4]float32) (LayerCB, bool) {
	view, ok := NewModelView(placement, sizePx, pose, shape)
	if !ok {
		return LayerCB{}, false
	}
	if !placement.Tilted {
		return LayerCB{}, false
	}
	rw, rh := placement.RenderPx[0], placement.RenderPx[1]
	fp, ok := view.Footprint()
	if !ok {
		return LayerCB{}, false
	}
	x0, y0 := float32(math.Floor(float64(fp[0]))), float32(math.Floor(float64(fp[1])))
	x1, y1 := float32(math.Ceil(float64(fp[2]))), float32(math.Ceil(float64(fp[3])))
	bw := float32(math.Max(float64(x1-x0), 1))
	bh := float32(math.Max(float64(y1-y0), 1))
	var r [3]float32
	for i := 0; i < 3; i++ {
		r[i] = float32(float64(view.Rot[i]) * math.Pi / 180)
	}
	origin := shape.Origin()
	return LayerCB{
		Dst:      [4]float32{x0 / rw, y0 / rh, bw / rw, bh / rh},
		Src:      [4]float32{x0 - view.Center[0] - view.Anchor[0], y0 - view.Center[1] - view.Anchor[1], view.Perspective, view.Unit},
		QuadPx:   [2]float32{bw, bh},
		Mode:     15,
		Color:    [4]float32{origin[0], origin[1], 1, alpha},
		Fx:       [4]float32{r[0], r[1], r[2], pose.Pitch},
		SrcPrev:  [4]float32{view.Tip[0], view.Tip[1], view.Tip[2], pose.Yaw},
		DstPrev:  clip,
		Mb:       [4]float32{view.Half[0], view.Half[1], view.Offset[0], view.Offset[1]},
		RadiusPx: shape.Size[0] / shape.Size[1],
		TrailA:   [4]float32{float32(shape.Sculpt), shape.Thick, shape.MaxHeight, 0},
	}, true
}
