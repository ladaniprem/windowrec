// Package regions ports the geometry core of
// crates/compositor/src/regions.rs: 3D rotation helpers, depth coefficients,
// TiltedQuad (tilted screen corners, projective/bilinear mapping, depth and
// circle-of-confusion coefficients), and the click-impact envelope.
//
// Timeline/zoom-region blending from regions.rs is separate and lands in a
// later slice.
package regions

import "math"

// PerspectiveFactor is the vanishing-distance factor (TS
// ROTATION_3D_PERSPECTIVE_FACTOR): distance = factor x min(w, h).
const PerspectiveFactor float32 = 1.6

// DofCocPerDepth converts depth difference into circle of confusion.
const DofCocPerDepth float32 = 24.0

// DynamicTiltBudget is the max dynamic tilt amplitude per axis (degrees X/Y/Z).
var DynamicTiltBudget = [3]float32{1.9, 3.0, 0.0}

const (
	parallaxGateStart  float32 = 0.85
	clickImpactWindowS float32 = 0.26
	clickImpactDeg     float32 = 1.9
	tapNorm            float32 = 0.610
)

// ClickImpactWindowS is the time window (seconds) over which a click impact acts.
const ClickImpactWindowS = clickImpactWindowS

// TiltedQuad is a tilted screen: its four projected corners and the scale
// needed for them to fit.
type TiltedQuad struct {
	// Corners TL, TR, BR, BL in px relative to the centre of the original rect.
	Corners [4][2]float32
	// Containment factor: the plane measures rect size x Scale in its own frame.
	Scale float32
	// DepthK: depth of a plane point (px from centre) is Kx*x + Ky*y. Positive
	// = toward the camera. Zero when flat.
	DepthK [2]float32
	// Rot actually drawn (base + dynamic, or base only if full pose crosses
	// the vanishing plane), degrees X/Y/Z.
	Rot [3]float32
	// Perspective: camera-plane distance P in px.
	Perspective float32
	// Offset: where the plane centre lands on screen, relative to rect centre.
	Offset [2]float32
	// Projective: exact corner homography (true) vs bilinear warp (false).
	Projective bool
	// Lamp: lights the near side of the plane slightly more.
	Lamp bool
}

// IsIdentityRotation reports whether rot is (nearly) neutral.
func IsIdentityRotation(r [3]float32) bool {
	return math.Abs(float64(r[0])) < 0.01 && math.Abs(float64(r[1])) < 0.01 && math.Abs(float64(r[2])) < 0.01
}

// RotatePoint rotates p around the model frame: Z, then Y, then X (degrees).
func RotatePoint(p [3]float32, rot [3]float32) [3]float32 {
	a, b, g := rad32(rot[0]), rad32(rot[1]), rad32(rot[2])
	ca, sa := cos32(a), sin32(a)
	cb, sb := cos32(b), sin32(b)
	cg, sg := cos32(g), sin32(g)
	px, py, pz := p[0], p[1], p[2]
	// rotateZ
	px, py = px*cg-py*sg, px*sg+py*cg
	// rotateY
	px, pz = px*cb+pz*sb, -px*sb+pz*cb
	// rotateX
	py, pz = py*ca-pz*sa, py*sa+pz*ca
	return [3]float32{px, py, pz}
}

// RotatePointInv is the inverse of RotatePoint: camera frame back to plane
// frame (X, then Y, then Z, each transposed).
func RotatePointInv(p [3]float32, rot [3]float32) [3]float32 {
	a, b, g := rad32(rot[0]), rad32(rot[1]), rad32(rot[2])
	ca, sa := cos32(a), sin32(a)
	cb, sb := cos32(b), sin32(b)
	cg, sg := cos32(g), sin32(g)
	px, py, pz := p[0], p[1], p[2]
	py, pz = py*ca+pz*sa, -py*sa+pz*ca
	px, pz = px*cb-pz*sb, px*sb+pz*cb
	px, py = px*cg+py*sg, -px*sg+py*cg
	return [3]float32{px, py, pz}
}

// DepthCoefficients returns (Kx, Ky) such that the z of a plane point
// (x0, y0, 0) after RotatePoint equals Kx*x0 + Ky*y0.
func DepthCoefficients(rot [3]float32) [2]float32 {
	a, b, g := rad32(rot[0]), rad32(rot[1]), rad32(rot[2])
	ca, sa := cos32(a), sin32(a)
	sb := sin32(b)
	cg, sg := cos32(g), sin32(g)
	return [2]float32{sa*sg - sb*ca*cg, sa*cg + sb*ca*sg}
}

func rotateCorner(x0, y0 float32, rot [3]float32) [3]float32 {
	return RotatePoint([3]float32{x0, y0, 0}, rot)
}

func projectCorner(x0, y0 float32, rot [3]float32, perspective float32) (float32, float32, bool) {
	r := rotateCorner(x0, y0, rot)
	px, py, pz := r[0], r[1], r[2]
	if perspective > 0 {
		denom := perspective - pz
		if denom <= 0 {
			return 0, 0, false
		}
		f := perspective / denom
		px *= f
		py *= f
	}
	return px, py, true
}

func projectScaledCorners(width, height, scale float32, rot [3]float32, perspective float32) ([4][2]float32, bool) {
	hw := width * 0.5 * scale
	hh := height * 0.5 * scale
	src := [4][2]float32{{-hw, -hh}, {hw, -hh}, {hw, hh}, {-hw, hh}}
	var out [4][2]float32
	for i, p := range src {
		x, y, ok := projectCorner(p[0], p[1], rot, perspective)
		if !ok {
			return out, false
		}
		out[i] = [2]float32{x, y}
	}
	return out, true
}

func projectedExtents(corners [4][2]float32) (float32, float32) {
	var mx, my float32
	for _, c := range corners {
		mx = max32(mx, abs32(c[0]))
		my = max32(my, abs32(c[1]))
	}
	return mx, my
}

func containScale(width, height float32, rot [3]float32, perspective float32) (float32, [4][2]float32, bool) {
	halfW, halfH := width*0.5, height*0.5
	scale := float32(1.0)
	corners, ok := projectScaledCorners(width, height, scale, rot, perspective)
	if !ok {
		return 0, [4][2]float32{}, false
	}
	for i := 0; i < 8; i++ {
		maxX, maxY := projectedExtents(corners)
		if maxX <= 0 || maxY <= 0 {
			break
		}
		fit := min32(halfW/maxX, halfH/maxY)
		if fit >= 0.999 {
			break
		}
		scale *= fit
		if c, ok := projectScaledCorners(width, height, scale, rot, perspective); ok {
			corners = c
		} else {
			break
		}
	}
	return scale, corners, true
}

// RotatedQuadCornersPx returns the tilted quad for a width x height rect with
// base rotation rot and dynamic part rotDyn. Containment scale is computed on
// base alone; the dynamic part only re-projects corners at that frozen scale.
func RotatedQuadCornersPx(width, height float32, rot, rotDyn [3]float32) TiltedQuad {
	perspective := min32(width, height) * PerspectiveFactor
	halfW, halfH := width*0.5, height*0.5
	scale, corners, ok := containScale(width, height, rot, perspective)
	if !ok {
		// A corner behind the vanishing plane: return the unrotated quad.
		return TiltedQuad{
			Corners:     [4][2]float32{{-halfW, -halfH}, {halfW, -halfH}, {halfW, halfH}, {-halfW, halfH}},
			Scale:       1.0,
			DepthK:      [2]float32{0, 0},
			Rot:         [3]float32{0, 0, 0},
			Perspective: perspective,
		}
	}
	drawn := rot
	if rotDyn != ([3]float32{0, 0, 0}) {
		full := [3]float32{rot[0] + rotDyn[0], rot[1] + rotDyn[1], rot[2] + rotDyn[2]}
		if c, ok := projectScaledCorners(width, height, scale, full, perspective); ok {
			corners = c
			drawn = full
		}
	}
	return TiltedQuad{
		Corners:     corners,
		Scale:       scale,
		DepthK:      DepthCoefficients(drawn),
		Rot:         drawn,
		Perspective: perspective,
		Projective:  false,
		Lamp:        false,
	}
}

// Rotation3DFor maps a preset name to rotation degrees.
func Rotation3DFor(rotation *string) [3]float32 {
	if rotation == nil {
		return [3]float32{0, 0, 0}
	}
	switch *rotation {
	case "left", "iso":
		return [3]float32{-12, -18, -2}
	case "right":
		return [3]float32{-12, 18, 2}
	default:
		return [3]float32{0, 0, 0}
	}
}

// ClampDynamicTilt clamps a dynamic tilt part to the budget, axis by axis.
func ClampDynamicTilt(rot [3]float32) [3]float32 {
	b := DynamicTiltBudget
	return [3]float32{
		clamp32(rot[0], -b[0], b[0]),
		clamp32(rot[1], -b[1], b[1]),
		clamp32(rot[2], -b[2], b[2]),
	}
}

// TiltGate is 0 while a fixed angle is not yet installed, 1 once in place.
func TiltGate(strength float32) float32 {
	return smoothstep32(parallaxGateStart, 1.0, strength)
}

// Tap is the click-impact envelope for e = time since click / ClickImpactWindowS.
func Tap(e float32) float32 {
	if !(e >= 0 && e < 1) {
		return 0
	}
	o := 1.0 - e
	return -sin32(float32(2*math.Pi)*e) * o * o / tapNorm
}

// SquareToQuad maps (u, v) from the unit square through the homography sending
// it onto corners c (TL, TR, BR, BL). Computed in float64.
func SquareToQuad(c [4][2]float32, u, v float32) (float32, float32) {
	p := func(i int) (float64, float64) {
		return float64(c[i][0]) - float64(c[0][0]), float64(c[i][1]) - float64(c[0][1])
	}
	p1x, p1y := p(1)
	p2x, p2y := p(2)
	p3x, p3y := p(3)
	d1x, d1y := p1x-p2x, p1y-p2y
	d2x, d2y := p3x-p2x, p3y-p2y
	d3x, d3y := p2x-p1x-p3x, p2y-p1y-p3y
	den := d1x*d2y - d2x*d1y
	g := (d3x*d2y - d2x*d3y) / den
	h := (d1x*d3y - d3x*d1y) / den
	uf, vf := float64(u), float64(v)
	w := g*uf + h*vf + 1.0
	x := (p1x*(1+g)*uf + p3x*(1+h)*vf) / w
	y := (p1y*(1+g)*uf + p3y*(1+h)*vf) / w
	return float32(float64(c[0][0]) + x), float32(float64(c[0][1]) + y)
}

// PointPx maps plane point (fx, fy) (0..1 from top-left) to px relative to the
// centre of the original rect.
func (q TiltedQuad) PointPx(fx, fy float32) (float32, float32) {
	if q.Projective {
		return SquareToQuad(q.Corners, fx, fy)
	}
	tl, tr, br, bl := q.Corners[0], q.Corners[1], q.Corners[2], q.Corners[3]
	topX, topY := tl[0]+(tr[0]-tl[0])*fx, tl[1]+(tr[1]-tl[1])*fx
	botX, botY := bl[0]+(br[0]-bl[0])*fx, bl[1]+(br[1]-bl[1])*fx
	return topX + (botX-topX)*fy, topY + (botY-topY)*fy
}

// DepthMb returns the mode-8 draw parameters [gx, gy, z_focus, k].
func (q TiltedQuad) DepthMb(screenPx [2]float32, focusPlane [2]float32, dof bool) [4]float32 {
	gx := screenPx[0] * q.Scale * q.DepthK[0]
	gy := screenPx[1] * q.Scale * q.DepthK[1]
	zFocus := (focusPlane[0]-0.5)*gx + (focusPlane[1]-0.5)*gy
	var k float32
	if dof && q.Perspective > 0 {
		k = DofCocPerDepth / q.Perspective
	}
	return [4]float32{gx, gy, zFocus, k}
}

// WarpFlag is the shader's projective-warp flag (1) or bilinear (0).
func (q TiltedQuad) WarpFlag() float32 {
	if q.Projective {
		return 1
	}
	return 0
}

// HalfExtentsPx returns the half width/height of the projected corner bbox.
func (q TiltedQuad) HalfExtentsPx() (float32, float32) {
	return projectedExtents(q.Corners)
}

func rad32(deg float32) float32 { return float32(float64(deg) * math.Pi / 180) }
func deg32(rad float32) float32 { return float32(float64(rad) * 180 / math.Pi) }
func sin32(v float32) float32   { return float32(math.Sin(float64(v))) }
func cos32(v float32) float32   { return float32(math.Cos(float64(v))) }

func smoothstep32(e0, e1, x float32) float32 {
	u := clamp32((x-e0)/(e1-e0), 0, 1)
	return u * u * (3 - 2*u)
}

func clamp32(v, lo, hi float32) float32 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func max32(a, b float32) float32 {
	if a > b {
		return a
	}
	return b
}

func min32(a, b float32) float32 {
	if a < b {
		return a
	}
	return b
}

func abs32(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}
