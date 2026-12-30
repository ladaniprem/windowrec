// Package camera ports crates/compositor/src/camera.rs: the real 3D orbit
// camera for the `orbit` preset.
//
// The screen does not move. The eye orbits it on a sphere: azimuth follows the
// horizontal position of a point on screen (right = see the screen from the
// right), elevation its vertical position around a small rest elevation. The
// eye always looks at its aim point (world up fixed), so roll is zero by
// construction. World frame: screen px in its box (zoom included), origin at
// the screen centre, x right, y down, z toward the eye; screen is z = 0.
package camera

import (
	"math"

	"windowrec.local/compositor/cursor"
	"windowrec.local/compositor/regions"
)

// Distance is the eye-to-target distance in min(w, h) of the box at zoom 1.
const Distance float32 = regions.PerspectiveFactor

// AzimuthDeg at the right edge (+) or left (−) of the image.
const AzimuthDeg float32 = 22.0

// ElevationDeg: rest, then swing with the pointer at top (+) or bottom (−).
var ElevationDeg = [2]float32{4.0, 12.0}

const (
	dolly            float32 = 0.5
	fullViewZoom     float32 = 2.0
	press            float32 = 0.04
	fitMargin        float32 = 0.995
	followOmega      float32 = 5.0
	followLookaheadS float32 = 0.25
	followStepS      float32 = 1.0 / 60.0
	followTaps               = 120
)

// Press is the eye's recoil factor at click contact.
const Press float32 = 0.04

// CameraPose is what the camera receives from one frame.
type CameraPose struct {
	// Weight of the camera (0..1): strength of the zoom region. At 0, the camera
	// looks at the screen head-on and projection is identity.
	Weight float32
	// Aim point on screen (0..1 from top-left), already weighted.
	Aim [2]float32
	// Smoothed pointer on screen (0..1), already weighted: places the eye on orbit.
	Orbit [2]float32
	// Current zoom (>= 1): eye approaches zoom^dolly, focal does the rest.
	Zoom float32
	// Click impact (sum of taps, -1 at contact), already gated: eye backs off by
	// Press at contact. 0 without impact.
	Press float32
}

// Rest is the resting camera, pointer centred: a region without a track.
var Rest = CameraPose{Weight: 1.0, Aim: [2]float32{0.5, 0.5}, Orbit: [2]float32{0.5, 0.5}, Zoom: 1.0, Press: 0.0}

// View is a placed camera: eye, orientation and focal in the world frame.
type View struct {
	Eye   [3]float32
	Yaw   float32
	Pitch float32
	Focal float32
}

// CameraFrame is what the camera receives per frame.
type CameraFrame struct {
	Track  *cursor.CursorTrack
	Crop   [4]float32
	Window [2]float32
}

// NoneFrame has no track and a whole-frame crop.
var NoneFrame = CameraFrame{Crop: [4]float32{0, 0, 1, 1}, Window: [2]float32{float32(math.Inf(-1)), float32(math.Inf(1))}}

// Follow is what the framer returns for a frame, as fractions of the cropped
// screen: aim point and smoothed pointer.
type Follow struct {
	Aim   [2]float32
	Orbit [2]float32
}

// FollowCentre is the centred follow state.
var FollowCentre = Follow{Aim: [2]float32{0.5, 0.5}, Orbit: [2]float32{0.5, 0.5}}

func dot(a, b [3]float32) float32    { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }
func sub(a, b [3]float32) [3]float32 { return [3]float32{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }

func forward(yaw, pitch float32) [3]float32 {
	return [3]float32{sin32(yaw) * cos32(pitch), -sin32(pitch), -cos32(yaw) * cos32(pitch)}
}

func orbitAngles(orbit [2]float32, w float32) [2]float32 {
	rest, swing := ElevationDeg[0], ElevationDeg[1]
	return [2]float32{
		rad32(AzimuthDeg * (2.0*orbit[0] - 1.0)),
		rad32(rest*w + swing*(1.0-2.0*orbit[1])),
	}
}

func orbitView(target [2]float32, dist float32, angles [2]float32, focal float32) View {
	az, el := angles[0], angles[1]
	eye := [3]float32{
		target[0] + dist*sin32(az)*cos32(el),
		target[1] - dist*sin32(el),
		dist * cos32(az) * cos32(el),
	}
	return View{Eye: eye, Yaw: -az, Pitch: -el, Focal: focal}
}

func unitBbox(unit [2]float32, angles [2]float32, target [2]float32) [4]float32 {
	v := orbitView(target, Distance, angles, Distance)
	b := [4]float32{math.MaxFloat32, -math.MaxFloat32, math.MaxFloat32, -math.MaxFloat32}
	for _, c := range corners(unit[0], unit[1]) {
		px, py, ok := v.Project([3]float32{c[0], c[1], 0})
		if !ok {
			px, py = c[0], c[1]
		}
		b[0] = min32(b[0], px)
		b[1] = max32(b[1], px)
		b[2] = min32(b[2], py)
		b[3] = max32(b[3], py)
	}
	return b
}

func centring(unit [2]float32, angles [2]float32) [2]float32 {
	l := [2]float32{0, 0}
	for i := 0; i < 4; i++ {
		b := unitBbox(unit, angles, l)
		l = [2]float32{l[0] + 0.5*(b[0]+b[1]), l[1] + 0.5*(b[2]+b[3])}
	}
	return l
}

func envelopeFit(unit [2]float32, w float32) float32 {
	fit := float32(1.0)
	for _, ox := range []float32{0, 0.5, 1} {
		for _, oy := range []float32{0, 0.5, 1} {
			orbit := [2]float32{0.5 + (ox-0.5)*w, 0.5 + (oy-0.5)*w}
			angles := orbitAngles(orbit, w)
			b := unitBbox(unit, angles, centring(unit, angles))
			mx := max32(abs32(b[0]), abs32(b[1]))
			my := max32(abs32(b[2]), abs32(b[3]))
			fit = min32(fit, 0.5*unit[0]/mx)
			fit = min32(fit, 0.5*unit[1]/my)
		}
	}
	if fit < 1.0 {
		return fit * fitMargin
	}
	return 1.0
}

func frameWindow(aim, half, u [2]float32, dist float32, angles [2]float32, fit float32) [2]float32 {
	edge := [2]float32{half[0] * fit, half[1] * fit}
	target := aim
	for i := 0; i < 4; i++ {
		v := orbitView(target, dist, angles, dist*fit)
		cs := corners(2.0*half[0], 2.0*half[1])
		var proj [4][2]float32
		for k, c := range cs {
			px, py, ok := v.Project([3]float32{aim[0] + c[0], aim[1] + c[1], 0})
			if !ok {
				px, py = c[0], c[1]
			}
			proj[k] = [2]float32{px, py}
		}
		tl, tr, br, bl := proj[0], proj[1], proj[2], proj[3]
		left, right := min32(tl[0], bl[0]), max32(tr[0], br[0])
		top, bottom := min32(tl[1], tr[1]), max32(bl[1], br[1])
		err := [2]float32{
			(left + edge[0]) + ((right-edge[0])-(left+edge[0]))*u[0],
			(top + edge[1]) + ((bottom-edge[1])-(top+edge[1]))*u[1],
		}
		target = [2]float32{target[0] + err[0]/fit, target[1] + err[1]/fit}
	}
	return target
}

// NewView returns the camera filming a screen box of boxPx px (zoom included)
// under pose.
func NewView(boxPx [2]float32, pose CameraPose) View {
	w := clamp32(pose.Weight, 0, 1)
	bw, bh := boxPx[0], boxPx[1]
	m := max32(min32(bw, bh), 1e-3)
	zoom := max32(pose.Zoom, 1.0)
	unit := [2]float32{bw / m, bh / m}
	fade := clamp32((zoom-1.0)/(fullViewZoom-1.0), 0, 1)
	fit := envelopeFit(unit, w)
	fit = fit + (1.0-fit)*fade
	angles := orbitAngles(pose.Orbit, w)
	dist := Distance * m * pow32(zoom, -dolly)
	aim := [2]float32{(pose.Aim[0] - 0.5) * bw, (pose.Aim[1] - 0.5) * bh}
	r := reach(zoom)
	u := [2]float32{0.5, 0.5}
	for i := 0; i < 2; i++ {
		if r > 1e-4 {
			u[i] = clamp32((pose.Aim[i]-(0.5-r))/(2*r), 0, 1)
		}
	}
	target := frameWindow(aim, [2]float32{0.5 * bw / zoom, 0.5 * bh / zoom}, u, dist, angles, fit)
	return orbitView(target, dist*(1.0-press*pose.Press*w), angles, dist*fit)
}

func (v View) basis() (r, u, f [3]float32) {
	sy, cy := sin32(v.Yaw), cos32(v.Yaw)
	sp, cp := sin32(v.Pitch), cos32(v.Pitch)
	r = [3]float32{cy, 0, sy}
	u = [3]float32{sy * sp, cp, -cy * sp}
	f = forward(v.Yaw, v.Pitch)
	return
}

// Project projects a world point to px relative to the principal point; ok is
// false behind the camera.
func (v View) Project(p [3]float32) (float32, float32, bool) {
	r, u, f := v.basis()
	q := sub(p, v.Eye)
	z := dot(f, q)
	if z <= 1e-3 {
		return 0, 0, false
	}
	return v.Focal * dot(r, q) / z, v.Focal * dot(u, q) / z, true
}

// AnglesDeg returns the eye's azimuth and elevation in degrees.
func (v View) AnglesDeg() [2]float32 {
	return [2]float32{deg32(-v.Yaw), deg32(-v.Pitch)}
}

// Quad returns the screen boxPx as this camera sees it, in TiltedQuad terms.
func (v View) Quad(boxPx [2]float32) regions.TiltedQuad {
	_, _, f := v.basis()
	project := func(p [3]float32) [2]float32 {
		px, py, ok := v.Project(p)
		if !ok {
			return [2]float32{p[0], p[1]}
		}
		return [2]float32{px, py}
	}
	cs := corners(boxPx[0], boxPx[1])
	var quadCorners [4][2]float32
	for i, c := range cs {
		quadCorners[i] = project([3]float32{c[0], c[1], 0})
	}
	rot := [3]float32{deg32(v.Pitch), deg32(v.Yaw), 0}
	return regions.TiltedQuad{
		Corners:     quadCorners,
		Scale:       v.Focal / -dot(f, v.Eye),
		DepthK:      regions.DepthCoefficients(rot),
		Rot:         rot,
		Perspective: v.Focal,
		Offset:      project([3]float32{0, 0, 0}),
		Projective:  true,
		Lamp:        true,
	}
}

func corners(bw, bh float32) [4][2]float32 {
	hw, hh := bw*0.5, bh*0.5
	return [4][2]float32{{-hw, -hh}, {hw, -hh}, {hw, hh}, {-hw, hh}}
}

func reach(zoom float32) float32 {
	return max32(0.5-0.5/max32(zoom, 1.0), 0.0)
}

// Fixed returns the orbit in manual focus mode: eye on that point's orbit, aim
// the same point clamped to the zoom's reach. Without a track nothing moves.
func Fixed(point [2]float32, zoom float32) Follow {
	r := reach(zoom)
	orbit := [2]float32{clamp32(point[0], 0, 1), clamp32(point[1], 0, 1)}
	aim := [2]float32{
		clamp32(orbit[0], 0.5-r, 0.5+r),
		clamp32(orbit[1], 0.5-r, 0.5+r),
	}
	return Follow{Aim: aim, Orbit: orbit}
}

// FollowAt returns the auto-focus aim and orbit at t for a zoom region of zoom.
// Without a track: the centre, camera at rest.
func FollowAt(frame *CameraFrame, t, zoom float32) Follow {
	if frame == nil || frame.Track == nil {
		return FollowCentre
	}
	x0, y0, x1, y1 := frame.Crop[0], frame.Crop[1], frame.Crop[2], frame.Crop[3]
	sizeX, sizeY := max32(x1-x0, 1e-6), max32(y1-y0, 1e-6)
	r := reach(zoom)
	var aim, orbit [2]float32
	var total float32
	for k := 1; k <= followTaps; k++ {
		tau := float32(k) * followStepS
		weight := tau * exp32(-followOmega*tau)
		at := clamp32(t+followLookaheadS-tau, frame.Window[0], frame.Window[1])
		px, py, ok := frame.Track.At(at)
		if !ok {
			return FollowCentre
		}
		p := [2]float32{
			clamp32((px-x0)/sizeX, 0, 1),
			clamp32((py-y0)/sizeY, 0, 1),
		}
		for i := 0; i < 2; i++ {
			orbit[i] += weight * p[i]
			aim[i] += weight * clamp32(p[i], 0.5-r, 0.5+r)
		}
		total += weight
	}
	return Follow{
		Aim:   [2]float32{aim[0] / total, aim[1] / total},
		Orbit: [2]float32{orbit[0] / total, orbit[1] / total},
	}
}

func rad32(deg float32) float32 { return float32(float64(deg) * math.Pi / 180) }
func deg32(rad float32) float32 { return float32(float64(rad) * 180 / math.Pi) }
func sin32(v float32) float32   { return float32(math.Sin(float64(v))) }
func cos32(v float32) float32   { return float32(math.Cos(float64(v))) }
func exp32(v float32) float32   { return float32(math.Exp(float64(v))) }
func pow32(a, b float32) float32 {
	return float32(math.Pow(float64(a), float64(b)))
}

func abs32(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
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
