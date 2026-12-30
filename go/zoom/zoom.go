// Package zoom ports the zoom-state and camera-fullscreen timing of
// crates/compositor/src/regpkg.rs. It lives outside package regions because it
// needs cursor and camera, while camera needs regions (Go forbids import cycles).
package zoom

import (
	"math"
	"sort"

	"windowrec.local/compositor/camera"
	"windowrec.local/compositor/cursor"
	regpkg "windowrec.local/compositor/regions"
	"windowrec.local/compositor/scene"
)

type cameraKind int

const (
	flat cameraKind = iota
	fixed
	orbit
)

// Chaining constants from regpkg.rs (CHAINED_ZOOM_PAN_GAP_S /
// CONNECTED_ZOOM_PAN_DURATION_S).
const (
	chainedZoomPanGapS   float32 = 1.5
	connectedZoomPanDurS float32 = 1.0
)

type cameraSpec struct {
	kind cameraKind
	rot  [3]float32
}

func cameraFor(rotation *string) cameraSpec {
	if rotation != nil && *rotation == "orbit" {
		return cameraSpec{kind: orbit}
	}
	r := regpkg.Rotation3DFor(rotation)
	if regpkg.IsIdentityRotation(r) {
		return cameraSpec{kind: flat}
	}
	return cameraSpec{kind: fixed, rot: r}
}

func fixedRotation(reg scene.SceneZoomRegion) [3]float32 {
	c := cameraFor(reg.Rotation)
	if c.kind == fixed {
		return c.rot
	}
	return [3]float32{}
}

func fixedFlag(reg scene.SceneZoomRegion) float32 {
	if cameraFor(reg.Rotation).kind == fixed {
		return 1.0
	}
	return 0.0
}

func orbitFlag(reg scene.SceneZoomRegion) float32 {
	if cameraFor(reg.Rotation).kind == orbit {
		return 1.0
	}
	return 0.0
}

func orbitAt(reg scene.SceneZoomRegion, t float32, frame *camera.CameraFrame) camera.Follow {
	c := cameraFor(reg.Rotation)
	if c.kind == orbit {
		if reg.FocusMode != nil && *reg.FocusMode == "auto" {
			return camera.FollowAt(frame, t, reg.Scale)
		}
		return camera.Fixed([2]float32{reg.FocusX, reg.FocusY}, reg.Scale)
	}
	return camera.FollowCentre
}

func weighted(p [2]float32, cam float32) [2]float32 {
	return [2]float32{0.5 + (p[0]-0.5)*cam, 0.5 + (p[1]-0.5)*cam}
}

func easeConnectedPan(t float32) float32 {
	return regpkg.CubicBezier(0.1, 0.0, 0.2, 1.0, t)
}

func lerp(a, b, t float32) float32 { return a + (b-a)*t }
func clamp01(v float32) float32    { return min32(max32(v, 0), 1) }
func lerpRotation3D(a, b [3]float32, t float32) [3]float32 {
	return [3]float32{lerp(a[0], b[0], t), lerp(a[1], b[1], t), lerp(a[2], b[2], t)}
}
func scaleLerp(a, b, t float32) float32 { return regpkg.ScaleLerp(a, b, t) }

// ResolveFocus returns the effective focus of a region at t: its fixed
// position, unless focus mode is "auto" (follows cursor telemetry).
func ResolveFocus(reg scene.SceneZoomRegion, t float32, track *cursor.CursorTrack, crop [4]float32, clock regpkg.ScreenClock) [2]float32 {
	if cameraFor(reg.Rotation).kind == orbit {
		return [2]float32{0.5, 0.5}
	}
	if reg.FocusMode != nil && *reg.FocusMode == "auto" && track != nil {
		window := regpkg.ZoomTransitionS(reg.Scale)
		t0 := clock.SourceAt(clock.At(float32(reg.StartSec)) - window)
		tEnd := float32(reg.EndSec)
		if !reg.UnderTrim {
			tEnd = clock.SourceAt(clock.At(float32(reg.EndSec)) + window)
		}
		if cx, cy, ok := track.FollowInView(t0, t, tEnd, reg.Scale, crop); ok {
			return [2]float32{cx, cy}
		}
	}
	return [2]float32{reg.FocusX, reg.FocusY}
}

type pair struct {
	cur, next  int
	start, end float32
}

// connectedPairs returns adjacent region pairs close enough to chain.
func connectedPairs(regions []scene.SceneZoomRegion, clock regpkg.ScreenClock) []pair {
	var order []int
	for i := range regions {
		if !regions[i].UnderTrim {
			order = append(order, i)
		}
	}
	sort.SliceStable(order, func(a, b int) bool {
		return regions[order[a]].StartSec < regions[order[b]].StartSec
	})
	var pairs []pair
	for i := 0; i+1 < len(order); i++ {
		ci, ni := order[i], order[i+1]
		transitionStart := clock.At(float32(regions[ci].EndSec))
		gap := clock.At(float32(regions[ni].StartSec)) - transitionStart
		if gap <= chainedZoomPanGapS {
			pairs = append(pairs, pair{ci, ni, transitionStart, transitionStart + connectedZoomPanDurS})
		}
	}
	return pairs
}

// ZoomContinuesSince reports whether the same uninterrupted zoom is still
// running after since (source time).
func ZoomContinuesSince(regions []scene.SceneZoomRegion, since, t float32, clock regpkg.ScreenClock) bool {
	if len(regions) == 0 || t < since {
		return false
	}
	since, t = clock.At(since), clock.At(t)
	var spans [][2]float32
	for _, r := range regions {
		window := float32(0)
		if !r.UnderTrim {
			window = regpkg.ZoomTransitionS(r.Scale)
		}
		spans = append(spans, [2]float32{
			clock.At(float32(r.StartSec)) - window,
			clock.At(float32(r.EndSec)) + window,
		})
	}
	for _, p := range connectedPairs(regions, clock) {
		end := max32(p.end, clock.At(float32(regions[p.next].StartSec)))
		spans = append(spans, [2]float32{p.start, end})
	}
	sort.SliceStable(spans, func(a, b int) bool { return spans[a][0] < spans[b][0] })
	haveCovered := false
	var coveredTo float32
	for _, sp := range spans {
		start, end := sp[0], sp[1]
		if haveCovered && start > coveredTo {
			return false
		}
		if haveCovered {
			coveredTo = max32(coveredTo, end)
		} else if start < since && since < end {
			coveredTo = end
			haveCovered = true
		} else {
			continue
		}
		if haveCovered && t < coveredTo {
			return true
		}
	}
	return false
}

// ZoomStateAt is ZoomStateIn with no speed regions and no orbit track.
func ZoomStateAt(regions []scene.SceneZoomRegion, t float32, track *cursor.CursorTrack) regpkg.ZoomState {
	return ZoomStateIn(regions, t, track, &camera.NoneFrame, regpkg.ScreenClock{})
}

// ZoomStateIn returns the full zoom state at t (source seconds of the active clip).
func ZoomStateIn(regions []scene.SceneZoomRegion, t float32, track *cursor.CursorTrack, frame *camera.CameraFrame, clock regpkg.ScreenClock) regpkg.ZoomState {
	if len(regions) == 0 {
		return regpkg.IdentityZoom
	}
	pairs := connectedPairs(regions, clock)
	screenT := clock.At(t)

	// 1) chained transition: eased pan from current region to the next.
	for _, p := range pairs {
		if screenT < p.start || screenT > p.end {
			continue
		}
		progress := easeConnectedPan(clamp01((screenT - p.start) / max32(p.end-p.start, 1e-3)))
		cur, next := regions[p.cur], regions[p.next]
		curFocus := ResolveFocus(cur, t, track, frame.Crop, clock)
		nextFocus := ResolveFocus(next, t, track, frame.Crop, clock)
		curCam, nextCam := cameraFor(cur.Rotation), cameraFor(next.Rotation)
		crossing := float32(1.0)
		if curCam.kind != nextCam.kind {
			crossing = 1.0 - 4.0*progress*(1.0-progress)
		}
		split := (curCam.kind == orbit && nextCam.kind == fixed) || (curCam.kind == fixed && nextCam.kind == orbit)
		var rotation [3]float32
		var cam float32
		if split {
			out := max32(1.0-2.0*progress, 0.0)
			into := max32(2.0*progress-1.0, 0.0)
			r := fixedRotation(cur)
			for i := range r {
				r[i] *= out
			}
			if r == ([3]float32{}) {
				r = fixedRotation(next)
				for i := range r {
					r[i] *= into
				}
			}
			rotation = r
			cam = orbitFlag(cur)*out + orbitFlag(next)*into
		} else {
			rotation = lerpRotation3D(fixedRotation(cur), fixedRotation(next), progress)
			cam = lerp(orbitFlag(cur), orbitFlag(next), progress)
		}
		a, b := orbitAt(cur, t, frame), orbitAt(next, t, frame)
		mix := func(p, q [2]float32) [2]float32 {
			return [2]float32{lerp(p[0], q[0], progress), lerp(p[1], q[1], progress)}
		}
		return regpkg.ZoomState{
			Scale:    scaleLerp(cur.Scale, next.Scale, progress),
			Strength: 1.0,
			Focus:    [2]float32{lerp(curFocus[0], nextFocus[0], progress), lerp(curFocus[1], nextFocus[1], progress)},
			Rotation: rotation,
			Tilt:     lerp(fixedFlag(cur), fixedFlag(next), progress) * crossing,
			Camera:   cam,
			Aim:      weighted(mix(a.Aim, b.Aim), cam),
			Orbit:    weighted(mix(a.Orbit, b.Orbit), cam),
		}
	}

	// 2) chained hold: between transition end and the next region's official start.
	for _, p := range pairs {
		next := regions[p.next]
		if screenT > p.end && t < float32(next.StartSec) {
			cam := orbitFlag(next)
			seen := orbitAt(next, t, frame)
			return regpkg.ZoomState{
				Scale:    next.Scale,
				Strength: 1.0,
				Focus:    ResolveFocus(next, t, track, frame.Crop, clock),
				Rotation: fixedRotation(next),
				Tilt:     fixedFlag(next),
				Camera:   cam,
				Aim:      weighted(seen.Aim, cam),
				Orbit:    weighted(seen.Orbit, cam),
			}
		}
	}

	// 3) dominant independent region (ties -> the later one).
	best := -1
	var bestStrength float32
	for i, r := range regions {
		outgoingPastEnd := false
		incomingBeforeTransitionEnd := false
		for _, p := range pairs {
			if p.cur == i && t > float32(regions[i].EndSec) {
				outgoingPastEnd = true
			}
			if p.next == i && screenT < p.end {
				incomingBeforeTransitionEnd = true
			}
		}
		if outgoingPastEnd || incomingBeforeTransitionEnd {
			continue
		}
		s := regpkg.ZoomRegionStrength(r, t, clock)
		if s <= 0 {
			continue
		}
		better := best < 0 || s > bestStrength || (s == bestStrength && r.StartSec > regions[best].StartSec)
		if better {
			best, bestStrength = i, s
		}
	}
	if best < 0 {
		return regpkg.IdentityZoom
	}
	r := regions[best]
	focus := ResolveFocus(r, t, track, frame.Crop, clock)
	scale := scaleLerp(1.0, r.Scale, bestStrength)
	ease := func(f float32) float32 {
		return f - (f-0.5)*(1.0-bestStrength)/max32(scale, 1e-3)
	}
	cam := orbitFlag(r) * bestStrength
	seen := orbitAt(r, t, frame)
	return regpkg.ZoomState{
		Scale:    scale,
		Strength: bestStrength,
		Focus:    [2]float32{ease(focus[0]), ease(focus[1])},
		Rotation: lerpRotation3D([3]float32{}, fixedRotation(r), bestStrength),
		Tilt:     fixedFlag(r) * bestStrength,
		Camera:   cam,
		Aim:      weighted(seen.Aim, cam),
		Orbit:    weighted(seen.Orbit, cam),
	}
}

// CameraFullscreenProgressAt returns the Full Camera progress (0..1) at t.
func CameraFullscreenProgressAt(regs []scene.SceneCameraFullscreenRegion, t float32, clock regpkg.ScreenClock) float32 {
	return regpkg.EaseOutScreenStudio(fullscreenPhaseAt(regs, t, clock))
}

// CameraFullscreenShapeAt returns how much of the PiP bubble remains at t.
func CameraFullscreenShapeAt(regs []scene.SceneCameraFullscreenRegion, t float32, clock regpkg.ScreenClock) float32 {
	return 1.0 - smoothstep(0.5, 1.0, fullscreenPhaseAt(regs, t, clock))
}

func fullscreenRegionPhase(r scene.SceneCameraFullscreenRegion, t float32, clock regpkg.ScreenClock) float32 {
	start, end := float32(r.StartSec), float32(r.EndSec)
	beforeStart := t <= start
	if r.ContinuesBefore {
		beforeStart = t < start
	}
	afterEnd := t >= end
	if r.ContinuesAfter {
		afterEnd = t > end
	}
	if beforeStart || afterEnd {
		return 0
	}
	start, end, t = clock.At(start), clock.At(end), clock.At(t)
	span := end - start
	half := span * 0.5
	var leadIn, leadOut float32
	switch {
	case !r.ContinuesBefore && !r.ContinuesAfter:
		leadIn = min32(regpkg.TransitionWindowSValue(), half)
		leadOut = min32(regpkg.FullscreenLeadOutWindowSValue(), half)
	case !r.ContinuesBefore && r.ContinuesAfter:
		leadIn = min32(regpkg.TransitionWindowSValue(), span)
		leadOut = 0
	case r.ContinuesBefore && !r.ContinuesAfter:
		leadIn = 0
		leadOut = min32(regpkg.FullscreenLeadOutWindowSValue(), span)
	default:
		leadIn, leadOut = 0, 0
	}
	leadInEnd := start + leadIn
	leadOutStart := end - leadOut
	if t < leadInEnd {
		if leadIn > 0 {
			return (t - start) / leadIn
		}
		return 1
	}
	if t <= leadOutStart {
		return 1
	}
	if leadOut > 0 {
		return (end - t) / leadOut
	}
	return 0
}

func fullscreenPhaseAt(regs []scene.SceneCameraFullscreenRegion, t float32, clock regpkg.ScreenClock) float32 {
	strongest := float32(0)
	for _, r := range regs {
		if s := fullscreenRegionPhase(r, t, clock); s > strongest {
			strongest = s
		}
	}
	return strongest
}

// ZoomCursorAlpha returns cursor opacity (0..1) induced by hideCursor zoom regpkg.
func ZoomCursorAlpha(regs []scene.SceneZoomRegion, t float32, clock regpkg.ScreenClock) float32 {
	if len(regs) == 0 {
		return 1
	}
	anyHide := false
	for _, r := range regs {
		anyHide = anyHide || r.HideCursor
	}
	if !anyHide {
		return 1
	}
	pairs := connectedPairs(regs, clock)
	screenT := clock.At(t)
	for _, p := range pairs {
		if screenT < p.start || screenT > p.end {
			continue
		}
		progress := easeConnectedPan(clamp01((screenT - p.start) / max32(p.end-p.start, 1e-3)))
		curAlpha := float32(1)
		if regs[p.cur].HideCursor {
			curAlpha = 0
		}
		nextAlpha := float32(1)
		if regs[p.next].HideCursor {
			nextAlpha = 0
		}
		return clamp01(lerp(curAlpha, nextAlpha, progress))
	}
	for _, p := range pairs {
		next := regs[p.next]
		if screenT > p.end && t < float32(next.StartSec) {
			if next.HideCursor {
				return 0
			}
			return 1
		}
	}
	best := -1
	var bestStrength float32
	for i, r := range regs {
		outgoingPastEnd := false
		incomingBeforeTransitionEnd := false
		for _, p := range pairs {
			if p.cur == i && t > float32(regs[i].EndSec) {
				outgoingPastEnd = true
			}
			if p.next == i && screenT < p.end {
				incomingBeforeTransitionEnd = true
			}
		}
		if outgoingPastEnd || incomingBeforeTransitionEnd {
			continue
		}
		s := regpkg.ZoomRegionStrength(r, t, clock)
		if s <= 0 {
			continue
		}
		better := best < 0 || s > bestStrength || (s == bestStrength && r.StartSec > regs[best].StartSec)
		if better {
			best, bestStrength = i, s
		}
	}
	if best < 0 {
		return 1
	}
	if regs[best].HideCursor {
		return clamp01(1.0 - bestStrength)
	}
	return 1
}

func smoothstep(e0, e1, x float32) float32 {
	u := clamp01((x - e0) / (e1 - e0))
	return u * u * (3 - 2*u)
}

func min32(a, b float32) float32 {
	if a < b {
		return a
	}
	return b
}
func max32(a, b float32) float32 {
	if a > b {
		return a
	}
	return b
}

var _ = math.Pi
