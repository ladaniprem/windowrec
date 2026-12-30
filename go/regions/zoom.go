// Zoom timing and arrow geometry, ported from crates/compositor/src/regions.rs.
// Covers easing curves, zoom region strength, ZoomState shape, and annotation
// arrow segments in viewBox and local px.
package regions

import (
	"math"

	"windowrec.local/compositor/scene"
)

const (
	transitionWindowS       float32 = 1.01505
	fullscreenLeadOutWindow float32 = transitionWindowS * 1.5
	zoomTransitionBaseS     float32 = 0.6
	zoomTransitionPerLnS    float32 = 0.55
	// SpringOmegaT is the critical-spring easing's omega*T constant.
	SpringOmegaT         float32 = 7.0
	chainedZoomPanGapS   float32 = 1.5
	connectedZoomPanDurS float32 = 1.0
)

func clamp01(v float32) float32 { return clamp32(v, 0, 1) }

func sampleCubicBezier(a1, a2, t float32) float32 {
	o := 1.0 - t
	return 3.0*a1*o*o*t + 3.0*a2*o*t*t + t*t*t
}

func sampleCubicBezierDerivative(a1, a2, t float32) float32 {
	o := 1.0 - t
	return 3.0*a1*o*o + 6.0*(a2-a1)*o*t + 3.0*(1.0-a2)*t*t
}

// CubicBezier is the direct port of the TS cubicBezier: Newton-Raphson then
// bisection fallback.
func CubicBezier(x1, y1, x2, y2, t float32) float32 {
	targetX := clamp01(t)
	solvedT := targetX
	for i := 0; i < 8; i++ {
		curX := sampleCubicBezier(x1, x2, solvedT) - targetX
		curD := sampleCubicBezierDerivative(x1, x2, solvedT)
		if abs32(curX) < 1e-6 || abs32(curD) < 1e-6 {
			break
		}
		solvedT -= curX / curD
	}
	lower, upper := float32(0), float32(1)
	solvedT = clamp01(solvedT)
	for i := 0; i < 10; i++ {
		curX := sampleCubicBezier(x1, x2, solvedT)
		if abs32(curX-targetX) < 1e-6 {
			break
		}
		if curX < targetX {
			lower = solvedT
		} else {
			upper = solvedT
		}
		solvedT = (lower + upper) * 0.5
	}
	return sampleCubicBezier(y1, y2, solvedT)
}

// EaseOutScreenStudio is cubic-bezier(0.16, 1, 0.3, 1).
func EaseOutScreenStudio(t float32) float32 {
	return CubicBezier(0.16, 1.0, 0.3, 1.0, t)
}

func lerp32(a, b, t float32) float32 { return a + (b-a)*t }

// ScaleLerp interpolates scale in log space.
func ScaleLerp(a, b, t float32) float32 {
	a = max32(a, 1e-3)
	return a * powf(max32(b, 1e-3)/a, t)
}

// EaseSpring is a critical-spring rise with zero initial velocity, normalised
// to reach exactly 1 at the end of the window.
func EaseSpring(t float32) float32 {
	x := SpringOmegaT * clamp01(t)
	end := 1.0 - (1.0+SpringOmegaT)*expf(-SpringOmegaT)
	return (1.0 - (1.0+x)*expf(-x)) / end
}

// ZoomTransitionS is the on-screen transition duration towards scale.
func ZoomTransitionS(scale float32) float32 {
	return zoomTransitionBaseS + zoomTransitionPerLnS*lnf(max32(scale, 1.0))
}

// TransitionWindowSValue exposes the fullscreen/zoom transition lead window.
func TransitionWindowSValue() float32 { return transitionWindowS }

// FullscreenLeadOutWindowSValue exposes the Full Camera lead-out window.
func FullscreenLeadOutWindowSValue() float32 { return fullscreenLeadOutWindow }

// ZoomRegionStrength is the computeRegionStrength port: 0 outside, ease-in
// arriving exactly at startSec, full during the region, ease-out from endSec.
func ZoomRegionStrength(region scene.SceneZoomRegion, t float32, clock ScreenClock) float32 {
	start := float32(region.StartSec)
	end := float32(region.EndSec)
	if region.UnderTrim {
		if t >= start && t < end {
			return 1.0
		}
		return 0.0
	}
	start, end, t = clock.At(start), clock.At(end), clock.At(t)
	window := ZoomTransitionS(region.Scale)
	if t < start-window || t > end+window {
		return 0.0
	}
	if t < start {
		return EaseSpring((t - (start - window)) / window)
	}
	if t <= end {
		return 1.0
	}
	return 1.0 - EaseSpring((t-end)/window)
}

// ZoomState is the complete zoom state at time t: scale, focus and 3D tilt.
type ZoomState struct {
	Scale    float32
	Strength float32
	Focus    [2]float32
	Rotation [3]float32
	// How installed a 3D preset is (0..1): the gate of dynamic tilt.
	Tilt float32
	// Weight of the real orbit camera (0..1).
	Camera float32
	Aim    [2]float32
	Orbit  [2]float32
}

// IdentityZoom is the unzoomed state.
var IdentityZoom = ZoomState{
	Scale: 1.0,
	Focus: [2]float32{0.5, 0.5}, Aim: [2]float32{0.5, 0.5}, Orbit: [2]float32{0.5, 0.5},
}

// ArrowSegmentsViewbox returns the three arrow segments (shaft then two barbs)
// in viewBox units (0..100), verbatim from ArrowSvgs.tsx.
func ArrowSegmentsViewbox(direction string) [3][4]float32 {
	switch direction {
	case "up":
		return [3][4]float32{{50, 20, 50, 80}, {50, 20, 35, 35}, {50, 20, 65, 35}}
	case "down":
		return [3][4]float32{{50, 20, 50, 80}, {50, 80, 35, 65}, {50, 80, 65, 65}}
	case "left":
		return [3][4]float32{{80, 50, 20, 50}, {20, 50, 35, 35}, {20, 50, 35, 65}}
	case "up-right":
		return [3][4]float32{{25, 75, 75, 25}, {75, 25, 53.8, 25}, {75, 25, 75, 46.2}}
	case "up-left":
		return [3][4]float32{{75, 75, 25, 25}, {25, 25, 25, 46.2}, {25, 25, 46.2, 25}}
	case "down-right":
		return [3][4]float32{{25, 25, 75, 75}, {75, 75, 75, 53.8}, {75, 75, 53.8, 75}}
	case "down-left":
		return [3][4]float32{{75, 25, 25, 75}, {25, 75, 46.2, 75}, {25, 75, 25, 53.8}}
	default: // "right" and anything unrecognised
		return [3][4]float32{{20, 50, 80, 50}, {80, 50, 65, 35}, {80, 50, 65, 65}}
	}
}

// ArrowLocalGeometry maps viewBox segments to local quad px (uniform scale to
// the smaller side, centred) and returns the half stroke thickness.
func ArrowLocalGeometry(direction string, strokeWidthViewbox float32, quadPx [2]float32) ([3][4]float32, float32) {
	scale := min32(quadPx[0], quadPx[1]) / 100.0
	off := [2]float32{
		(quadPx[0] - 100.0*scale) * 0.5,
		(quadPx[1] - 100.0*scale) * 0.5,
	}
	segments := ArrowSegmentsViewbox(direction)
	var out [3][4]float32
	for i, v := range segments {
		out[i] = [4]float32{
			off[0] + v[0]*scale,
			off[1] + v[1]*scale,
			off[0] + v[2]*scale,
			off[1] + v[3]*scale,
		}
	}
	halfStroke := max32(strokeWidthViewbox, 0) * scale * 0.5
	return out, halfStroke
}

func expf(v float32) float32 { return float32(math.Exp(float64(v))) }
func lnf(v float32) float32  { return float32(math.Log(float64(v))) }
func powf(a, b float32) float32 {
	return float32(math.Pow(float64(a), float64(b)))
}
