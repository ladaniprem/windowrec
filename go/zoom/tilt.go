package zoom

import (
	"math"

	"windowrec.local/compositor/cursor"
	"windowrec.local/compositor/regions"
)

const (
	parallaxGateStart        float32 = 0.85
	parallaxDegPerSpeed      float32 = 5.0
	parallaxVelocityHalfWinS float32 = 0.1
	clickImpactWindowS       float32 = 0.26
	clickImpactDeg           float32 = 1.9
)

// DynamicTilt returns the dynamic part of tilt at time t, in degrees X/Y/Z, to
// add to the base rotation. track nil (no sidecar) gives a zero rotation;
// cut is the visible cut in the cursor's normalised frame [x0,y0,x1,y1];
// strength is how installed the tilt is (0..1); impact is click impact already
// gated by its own doors.
func DynamicTilt(t float32, track *cursor.CursorTrack, cut [4]float32, strength float32, impact [3]float32) [3]float32 {
	gate := regions.TiltGate(strength)
	if gate <= 0 {
		return [3]float32{}
	}
	h := parallaxVelocityHalfWinS
	var parallax [3]float32
	if track != nil {
		ax, ay, oka := track.FollowAt(t - h)
		bx, by, okb := track.FollowAt(t + h)
		if oka && okb {
			cw := max32(cut[2]-cut[0], 1e-3)
			ch := max32(cut[3]-cut[1], 1e-3)
			vx := (bx - ax) / (2.0 * h * cw)
			vy := (by - ay) / (2.0 * h * ch)
			soft := func(v, budget float32) float32 {
				return budget * float32(math.Tanh(float64(parallaxDegPerSpeed*v/budget)))
			}
			b := regions.DynamicTiltBudget
			parallax = [3]float32{soft(-vy, b[0]), soft(vx, b[1]), 0}
		}
	}
	sum := [3]float32{
		parallax[0] + impact[0],
		parallax[1] + impact[1],
		parallax[2] + impact[2],
	}
	sum = regions.ClampDynamicTilt(sum)
	return [3]float32{sum[0] * gate, sum[1] * gate, sum[2] * gate}
}

// ClickImpact returns the click impact at t in degrees X/Y/Z, without its
// gates. window is the active clip's source window [start,end); aim maps a
// cursor position to the visible cut (0..1 per axis), ok=false outside it.
func ClickImpact(
	t float32,
	track *cursor.CursorTrack,
	window [2]float32,
	aim func(x, y float32) ([2]float32, bool),
) [3]float32 {
	var sum [2]float32
	for _, tc := range track.ClicksBetween(t-clickImpactWindowS, t) {
		if tc < window[0] || tc >= window[1] {
			continue
		}
		px, py, ok := track.At(tc)
		if !ok {
			continue
		}
		aimed, ok := aim(px, py)
		if !ok {
			continue
		}
		dx := clamp32(2*aimed[0]-1, -1, 1)
		dy := clamp32(2*aimed[1]-1, -1, 1)
		k := regions.Tap((t - tc) / clickImpactWindowS)
		sum[0] += k * dy
		sum[1] -= k * dx
	}
	return [3]float32{
		clickImpactDeg * clamp32(sum[0], -1, 1),
		clickImpactDeg * clamp32(sum[1], -1, 1),
		0,
	}
}

// ClickPress returns the click recoil at t: sum of the same taps as
// ClickImpact, clamped to [-1, 1], -1 at contact.
func ClickPress(
	t float32,
	track *cursor.CursorTrack,
	window [2]float32,
	aim func(x, y float32) ([2]float32, bool),
) float32 {
	var sum float32
	for _, tc := range track.ClicksBetween(t-clickImpactWindowS, t) {
		if tc < window[0] || tc >= window[1] {
			continue
		}
		px, py, ok := track.At(tc)
		if !ok {
			continue
		}
		if _, ok := aim(px, py); !ok {
			continue
		}
		sum += regions.Tap((t - tc) / clickImpactWindowS)
	}
	return clamp32(sum, -1, 1)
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
