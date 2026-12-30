// Package cursor ports crates/compositor/src/cursor.rs: the cursor track from a
// WindowRec .cursor.json sidecar. Provides interpolated position, click bounce
// and view/follow helpers consumed per fractional frame.
package cursor

import (
	"encoding/json"
	"math"
	"os"
	"sort"
	"sync"
)

const (
	autoFollowMinFactor    float32 = 0.1
	autoFollowMaxFactor    float32 = 0.25
	autoFollowRampDistance float32 = 0.15
	autoFollowReferenceMs  float32 = 1000.0 / 40.0
	followDeadZone         float32 = 0.5
	pinApproachS           float32 = 0.25
	pinHoldS               float32 = 0.1
	pinReleaseS            float32 = 0.25
	viewCacheLen                   = 32
)

// WholeFrame is the full picture as a crop [x0, y0, x1, y1].
var WholeFrame = [4]float32{0, 0, 1, 1}

// Sample is one (time seconds, cx, cy) track sample.
type Sample struct {
	T, X, Y float32
}

// Visibility is one visibility transition.
type Visibility struct {
	T       float32
	Visible bool
}

// TypeChange is one cursor-type transition.
type TypeChange struct {
	T    float32
	Type string
}

type viewKey struct {
	t0, tEnd, scale, crop uint32
	crop4                 [4]uint32
}

type viewCacheEntry struct {
	key    viewKey
	states []Sample
}

// CursorTrack is an immutable (except the view cache) cursor track.
type CursorTrack struct {
	samples       []Sample
	cameraSamples []Sample
	followSamples []Sample
	clicks        []float32
	clickPoints   [][2]float32
	visibility    []Visibility
	types         []TypeChange
	mu            sync.Mutex
	viewCache     []viewCacheEntry
}

func smoothstep01(x float32) float32 {
	u := clamp32(x, 0, 1)
	return u * u * (3 - 2*u)
}

// sampleAt linearly interpolates a sorted (t, x, y) list; clamps at ends.
func sampleAt(samples []Sample, t float32) (float32, float32, bool) {
	if len(samples) == 0 {
		return 0, 0, false
	}
	if t <= samples[0].T {
		s := samples[0]
		return s.X, s.Y, true
	}
	last := samples[len(samples)-1]
	if t >= last.T {
		return last.X, last.Y, true
	}
	i := sort.Search(len(samples), func(i int) bool { return samples[i].T > t })
	a, b := samples[i-1], samples[i]
	f := float32(0)
	if b.T > a.T {
		f = (t - a.T) / (b.T - a.T)
	}
	return a.X + (b.X-a.X)*f, a.Y + (b.Y-a.Y)*f, true
}

func smoothFollowSamples(samples []Sample) []Sample {
	out := make([]Sample, 0, len(samples))
	var havePrev bool
	var prev Sample
	for _, s := range samples {
		if !havePrev {
			out = append(out, s)
			prev = s
			havePrev = true
			continue
		}
		dtMs := (s.T - prev.T) * 1000
		if !(dtMs > 0) {
			out = append(out, Sample{T: s.T, X: prev.X, Y: prev.Y})
			prev = Sample{T: s.T, X: prev.X, Y: prev.Y}
			continue
		}
		nx, ny := followStep(prev.X, prev.Y, s.X, s.Y, dtMs)
		out = append(out, Sample{T: s.T, X: nx, Y: ny})
		prev = Sample{T: s.T, X: nx, Y: ny}
	}
	return out
}

func inCrop(crop [4]float32, x, y float32) (float32, float32) {
	return (x - crop[0]) / max32(crop[2]-crop[0], 1e-6),
		(y - crop[1]) / max32(crop[3]-crop[1], 1e-6)
}

func followStep(fromX, fromY, toX, toY, dtMs float32) (float32, float32) {
	dx, dy := toX-fromX, toY-fromY
	distance := float32(math.Sqrt(float64(dx*dx + dy*dy)))
	ramp := min32(distance/autoFollowRampDistance, 1.0)
	base := autoFollowMinFactor + (autoFollowMaxFactor-autoFollowMinFactor)*ramp
	factor := 1.0 - float32(math.Pow(float64(1.0-base), float64(dtMs/autoFollowReferenceMs)))
	return fromX + dx*factor, fromY + dy*factor
}

// New creates a track from samples, clicks and type transitions.
func New(samples []Sample, clicks []float32, types []TypeChange) *CursorTrack {
	return NewWithVisibility(samples, clicks, types, nil)
}

// NewWithVisibility creates a track including visibility transitions.
func NewWithVisibility(samples []Sample, clicks []float32, types []TypeChange, visibility []Visibility) *CursorTrack {
	sorted := append([]Sample{}, samples...)
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].T < sorted[j].T })
	clickPoints := make([][2]float32, len(clicks))
	for i, tc := range clicks {
		x, y, ok := sampleAt(sorted, tc)
		if !ok {
			x, y = 0, 0
		}
		clickPoints[i] = [2]float32{x, y}
	}
	follow := smoothFollowSamples(sorted)
	return &CursorTrack{
		samples:       sorted,
		cameraSamples: sorted,
		followSamples: follow,
		clicks:        append([]float32{}, clicks...),
		clickPoints:   clickPoints,
		visibility:    append([]Visibility{}, visibility...),
		types:         append([]TypeChange{}, types...),
	}
}

// Turned is the same track on a picture turned 180 degrees: positions mirrored,
// everything else unchanged.
func (c *CursorTrack) Turned() *CursorTrack {
	flip := func(v []Sample) []Sample {
		out := make([]Sample, len(v))
		for i, s := range v {
			out[i] = Sample{T: s.T, X: 1.0 - s.X, Y: 1.0 - s.Y}
		}
		return out
	}
	points := make([][2]float32, len(c.clickPoints))
	for i, p := range c.clickPoints {
		points[i] = [2]float32{1.0 - p[0], 1.0 - p[1]}
	}
	return &CursorTrack{
		samples:       flip(c.samples),
		cameraSamples: flip(c.cameraSamples),
		followSamples: flip(c.followSamples),
		clicks:        append([]float32{}, c.clicks...),
		clickPoints:   points,
		visibility:    append([]Visibility{}, c.visibility...),
		types:         append([]TypeChange{}, c.types...),
	}
}

// VisibleAt returns the recorded visibility at t; legacy tracks are visible.
func (c *CursorTrack) VisibleAt(t float32) bool {
	i := sort.Search(len(c.visibility), func(i int) bool { return c.visibility[i].T > t })
	if i == 0 {
		return true
	}
	return c.visibility[i-1].Visible
}

// TypeAt returns the cursor type at t (last transition at or before t).
func (c *CursorTrack) TypeAt(t float32) (string, bool) {
	i := sort.Search(len(c.types), func(i int) bool { return c.types[i].T > t })
	if i == 0 {
		return "", false
	}
	return c.types[i-1].Type, true
}

// SampleCount returns the number of raw samples.
func (c *CursorTrack) SampleCount() int { return len(c.samples) }

type rawSample struct {
	TimeMs          *float64 `json:"timeMs"`
	Cx              *float64 `json:"cx"`
	Cy              *float64 `json:"cy"`
	Visible         *bool    `json:"visible"`
	InteractionType string   `json:"interactionType"`
	CursorType      *string  `json:"cursorType"`
}

// Load loads the [offsetMs, offsetMs + durS*1000] window and rebases it to t=0.
func Load(path string, offsetMs, durS float64) (*CursorTrack, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var doc struct {
		Samples []rawSample `json:"samples"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		return nil, err
	}
	if doc.Samples == nil {
		return nil, os.ErrInvalid
	}
	visibilityAtOffset := true
	visibilitySampleTime := math.Inf(-1)
	for _, s := range doc.Samples {
		tm := -1.0
		if s.TimeMs != nil {
			tm = *s.TimeMs
		}
		if tm >= 0 && tm <= offsetMs && tm >= visibilitySampleTime {
			visibilitySampleTime = tm
			visibilityAtOffset = true
			if s.Visible != nil {
				visibilityAtOffset = *s.Visible
			}
		}
	}
	visibility := []Visibility{{T: 0, Visible: visibilityAtOffset}}
	end := offsetMs + durS*1000
	var samples []Sample
	var clicks []float32
	var types []TypeChange
	for _, s := range doc.Samples {
		tm := -1.0
		if s.TimeMs != nil {
			tm = *s.TimeMs
		}
		if tm < offsetMs || tm > end {
			continue
		}
		t := float32((tm - offsetMs) / 1000)
		cx, cy := 0.0, 0.0
		if s.Cx != nil {
			cx = *s.Cx
		}
		if s.Cy != nil {
			cy = *s.Cy
		}
		samples = append(samples, Sample{T: t, X: float32(cx), Y: float32(cy)})
		visible := true
		if s.Visible != nil {
			visible = *s.Visible
		}
		if len(visibility) == 0 || visibility[len(visibility)-1].Visible != visible {
			visibility = append(visibility, Visibility{T: t, Visible: visible})
		}
		if visible && s.InteractionType == "click" {
			clicks = append(clicks, t)
		}
		ct := "arrow"
		if s.CursorType != nil && *s.CursorType != "" {
			ct = *s.CursorType
		}
		if len(types) == 0 || types[len(types)-1].Type != ct {
			types = append(types, TypeChange{T: t, Type: ct})
		}
	}
	sort.SliceStable(samples, func(i, j int) bool { return samples[i].T < samples[j].T })
	sort.SliceStable(clicks, func(i, j int) bool { return clicks[i] < clicks[j] })
	sort.SliceStable(types, func(i, j int) bool { return types[i].T < types[j].T })
	sort.SliceStable(visibility, func(i, j int) bool { return visibility[i].T < visibility[j].T })
	return NewWithVisibility(samples, clicks, types, visibility), nil
}

// FollowAt returns the smoothed position at t (auto zoom tracking).
func (c *CursorTrack) FollowAt(t float32) (float32, float32, bool) {
	return sampleAt(c.followSamples, t)
}

// FollowInView returns the auto-zoom view centre at t, started from FollowAt(t0)
// and held inside a dead zone; pure function of (t0, t, t_end, scale, crop).
func (c *CursorTrack) FollowInView(t0, t, tEnd, scale float32, crop [4]float32) (float32, float32, bool) {
	if tEnd < t0 {
		tEnd = t0
	}
	t = clamp32(t, t0, tEnd)
	states, ok := c.viewStates(t0, tEnd, scale, crop)
	if !ok {
		return 0, 0, false
	}
	half := 0.5 / max32(scale, 1.0)
	reach := func(v float32) float32 { return clamp32(v, half, 1.0-half) }
	if len(states) == 0 {
		return 0, 0, false
	}
	last := states[len(states)-1]
	if t > last.T {
		lastCam := c.cameraSamples[len(c.cameraSamples)-1]
		x, y := inCrop(crop, lastCam.X, lastCam.Y)
		dead := half * followDeadZone
		pull := func(cursor, view float32) float32 {
			return cursor - clamp32(cursor-view, -dead, dead)
		}
		nx, ny := followStep(last.X, last.Y, pull(x, last.X), pull(y, last.Y), (t-last.T)*1000)
		return reach(nx), reach(ny), true
	}
	if len(states) == 1 {
		return last.X, last.Y, true
	}
	i := sort.Search(len(states), func(i int) bool { return states[i].T >= t })
	if i < 1 {
		i = 1
	}
	a, b := states[i-1], states[i]
	f := float32(1.0)
	if b.T > a.T {
		f = clamp32((t-a.T)/(b.T-a.T), 0, 1)
	}
	return a.X + (b.X-a.X)*f, a.Y + (b.Y-a.Y)*f, true
}

func (c *CursorTrack) viewStates(t0, tEnd, scale float32, crop [4]float32) ([]Sample, bool) {
	if tEnd < t0 {
		tEnd = t0
	}
	key := viewKey{
		t0: math.Float32bits(t0), tEnd: math.Float32bits(tEnd), scale: math.Float32bits(scale),
	}
	for i := range crop {
		key.crop4[i] = math.Float32bits(crop[i])
	}
	c.mu.Lock()
	for _, e := range c.viewCache {
		if e.key == key {
			states := e.states
			c.mu.Unlock()
			return states, true
		}
	}
	c.mu.Unlock()
	half := 0.5 / max32(scale, 1.0)
	dead := half * followDeadZone
	reach := func(v float32) float32 { return clamp32(v, half, 1.0-half) }
	pull := func(cursor, view float32) float32 {
		return cursor - clamp32(cursor-view, -dead, dead)
	}
	fx, fy, ok := c.FollowAt(t0)
	if !ok {
		return nil, false
	}
	x0, y0 := inCrop(crop, fx, fy)
	viewX, viewY := reach(x0), reach(y0)
	states := []Sample{{T: t0, X: viewX, Y: viewY}}
	first := sort.Search(len(c.cameraSamples), func(i int) bool { return c.cameraSamples[i].T > t0 })
	end := sort.Search(len(c.cameraSamples), func(i int) bool { return c.cameraSamples[i].T > tEnd })
	for _, s := range c.cameraSamples[first:end] {
		x, y := inCrop(crop, s.X, s.Y)
		at := states[len(states)-1].T
		nx, ny := followStep(viewX, viewY, pull(x, viewX), pull(y, viewY), (s.T-at)*1000)
		viewX, viewY = reach(nx), reach(ny)
		states = append(states, Sample{T: s.T, X: viewX, Y: viewY})
	}
	at := states[len(states)-1].T
	if at < tEnd && end < len(c.cameraSamples) {
		s := c.cameraSamples[end]
		x, y := inCrop(crop, s.X, s.Y)
		nx, ny := followStep(viewX, viewY, pull(x, viewX), pull(y, viewY), (s.T-at)*1000)
		f := clamp32((tEnd-at)/(s.T-at), 0, 1)
		states = append(states, Sample{T: tEnd, X: viewX + (nx-viewX)*f, Y: viewY + (ny-viewY)*f})
	}
	c.mu.Lock()
	if len(c.viewCache) >= viewCacheLen {
		c.viewCache = c.viewCache[1:]
	}
	c.viewCache = append(c.viewCache, viewCacheEntry{key: key, states: states})
	c.mu.Unlock()
	return states, true
}

// At returns the raw position (linear interpolation) at t.
func (c *CursorTrack) At(t float32) (float32, float32, bool) {
	return sampleAt(c.samples, t)
}

// PinnedAt returns At(t) pulled onto each click's raw point during the contact.
func (c *CursorTrack) PinnedAt(t float32) (float32, float32, bool) {
	x, y, ok := c.At(t)
	if !ok {
		return 0, 0, false
	}
	lo := sort.Search(len(c.clicks), func(i int) bool { return c.clicks[i] > t-pinHoldS-pinReleaseS })
	hi := sort.Search(len(c.clicks), func(i int) bool { return c.clicks[i] >= t+pinApproachS })
	if hi < lo {
		hi = lo
	}
	hold := func(i int) float32 {
		if i+1 < len(c.clicks) {
			return min32((c.clicks[i+1]-c.clicks[i])*0.5, pinHoldS)
		}
		return pinHoldS
	}
	for i := lo; i < hi; i++ {
		d := t - c.clicks[i]
		var w float32
		if d < 0 {
			approach := pinApproachS
			if i > 0 {
				approach = clamp32(c.clicks[i]-c.clicks[i-1]-hold(i-1), 1e-3, pinApproachS)
			}
			w = smoothstep01(1.0 + d/approach)
		} else {
			w = 1.0 - smoothstep01((d-hold(i))/pinReleaseS)
		}
		cx, cy := c.clickPoints[i][0], c.clickPoints[i][1]
		if w >= 1.0 {
			x, y = cx, cy
		} else {
			x, y = x+(cx-x)*w, y+(cy-y)*w
		}
	}
	return x, y, true
}

// ClicksWithPoints returns clicks in (lo, hi] with their raw points, sorted.
type ClickWithPoint struct {
	T     float32
	Point [2]float32
}

// ClicksWithPoints returns clicks in (lo, hi] with their raw points.
func (c *CursorTrack) ClicksWithPoints(lo, hi float32) []ClickWithPoint {
	a := sort.Search(len(c.clicks), func(i int) bool { return c.clicks[i] > lo })
	b := sort.Search(len(c.clicks), func(i int) bool { return c.clicks[i] > hi })
	if b < a {
		b = a
	}
	out := make([]ClickWithPoint, 0, b-a)
	for i := a; i < b; i++ {
		out = append(out, ClickWithPoint{T: c.clicks[i], Point: c.clickPoints[i]})
	}
	return out
}

// Bounce returns the click-bounce scale factor at t.
func (c *CursorTrack) Bounce(t float32) float32 {
	const animS float32 = 0.26
	const pressFrac float32 = 0.38
	tc, ok := c.LastClickAt(t)
	if !ok {
		return 1.0
	}
	elapsed := (t - tc) / animS
	if elapsed >= 1.0 {
		return 1.0
	}
	if elapsed < pressFrac {
		press := sin32(elapsed / pressFrac * float32(math.Pi))
		return 1.0 - press*0.24
	}
	rebound := sin32((elapsed - pressFrac) / (1.0 - pressFrac) * float32(math.Pi))
	return 1.0 + rebound*0.16
}

// LastClickAt returns the time of the last click at or before t.
func (c *CursorTrack) LastClickAt(t float32) (float32, bool) {
	i := sort.Search(len(c.clicks), func(i int) bool { return c.clicks[i] > t })
	if i == 0 {
		return 0, false
	}
	return c.clicks[i-1], true
}

// ClicksBetween returns click times in (lo, hi].
func (c *CursorTrack) ClicksBetween(lo, hi float32) []float32 {
	a := sort.Search(len(c.clicks), func(i int) bool { return c.clicks[i] > lo })
	b := sort.Search(len(c.clicks), func(i int) bool { return c.clicks[i] > hi })
	if b < a {
		b = a
	}
	return c.clicks[a:b]
}

// OpacityAt returns cursor opacity per auto-hide inactivity rules.
func (c *CursorTrack) OpacityAt(t float32, autoHide bool) float32 {
	samples := c.cameraSamples
	if !autoHide || len(samples) == 0 {
		return 1.0
	}
	const idleTimeoutS float32 = 1.5
	const fadeDurationS float32 = 0.3
	const moveThreshSq float32 = 0.015 * 0.015
	var lastClick float32
	haveClick := false
	ci := sort.Search(len(c.clicks), func(i int) bool { return c.clicks[i] > t })
	if ci > 0 {
		lastClick, haveClick = c.clicks[ci-1], true
	}
	cx, cy, ok := sampleAt(samples, t)
	if !ok {
		return 1.0
	}
	idx := sort.Search(len(samples), func(i int) bool { return samples[i].T > t })
	startT := samples[0].T
	arrivalT := startT
	if idx > 0 {
		arrivalT = samples[idx-1].T
	}
	if idx > 0 {
		i := idx - 1
		for i > 0 {
			prev := samples[i-1]
			dx, dy := cx-prev.X, cy-prev.Y
			if dx*dx+dy*dy > moveThreshSq {
				arrivalT = samples[i].T
				break
			}
			if t-prev.T > idleTimeoutS+fadeDurationS {
				arrivalT = prev.T
				break
			}
			i--
			if i == 0 {
				arrivalT = startT
			}
		}
	}
	if idx > 1 {
		s1, s0 := samples[idx-1], samples[idx-2]
		dStep := (s1.X-s0.X)*(s1.X-s0.X) + (s1.Y-s0.Y)*(s1.Y-s0.Y)
		if dStep > 0.005*0.005 && float32(math.Abs(float64(t-s1.T))) < 0.1 {
			arrivalT = t
		}
	}
	lastActivity := arrivalT
	if haveClick && lastClick > lastActivity {
		lastActivity = lastClick
	}
	idle := max32(t-lastActivity, 0.0)
	if idle <= idleTimeoutS {
		return 1.0
	}
	if idle >= idleTimeoutS+fadeDurationS {
		return 0.0
	}
	return 1.0 - (idle-idleTimeoutS)/fadeDurationS
}

// Smoothed returns the track resampled at 240 Hz and smoothed by the spring.
func (c *CursorTrack) Smoothed(factor float32) *CursorTrack {
	if len(c.samples) < 2 || factor <= 0 {
		return c.clone()
	}
	const stepS float32 = 1.0 / 240.0
	start := c.samples[0].T
	end := c.samples[len(c.samples)-1].T
	stepCount := int(math.Round(float64((end - start) / stepS)))
	if stepCount < 1 {
		stepCount = 1
	}
	n := stepCount + 1
	times := make([]float32, n)
	rawX, rawY := make([]float32, n), make([]float32, n)
	for i := 0; i < n; i++ {
		t := start + float32(i)*stepS
		if i == n-1 {
			t = end
		}
		cx, cy, ok := c.At(t)
		if !ok {
			cx, cy = 0, 0
		}
		times[i], rawX[i], rawY[i] = t, cx, cy
	}
	stiffness, damping, mass := cursorSpringConfig(factor)
	xs, ys := make([]float32, 0, n), make([]float32, 0, n)
	for runStart := 0; runStart < n; {
		visible := c.VisibleAt(times[runStart])
		runEnd := runStart + 1
		for runEnd < n && c.VisibleAt(times[runEnd]) == visible {
			runEnd++
		}
		xs = append(xs, springSmooth(rawX[runStart:runEnd], stiffness, damping, mass, stepS)...)
		ys = append(ys, springSmooth(rawY[runStart:runEnd], stiffness, damping, mass, stepS)...)
		runStart = runEnd
	}
	samples := make([]Sample, n)
	for i := range samples {
		samples[i] = Sample{T: times[i], X: xs[i], Y: ys[i]}
	}
	next := NewWithVisibility(samples, nil, nil, nil)
	next.clicks = append([]float32{}, c.clicks...)
	next.clickPoints = append([][2]float32{}, c.clickPoints...)
	next.visibility = append([]Visibility{}, c.visibility...)
	next.types = append([]TypeChange{}, c.types...)
	return next
}

// SmoothedWithBreaks is Smoothed(factor), with the drawn cursor's spring also
// restarted at each break (source seconds) just like a visibility reappearance.
// The camera (FollowAt/FollowInView) keeps reading the unbroken smoothing.
func (c *CursorTrack) SmoothedWithBreaks(factor float32, breaks []float32) *CursorTrack {
	camera := c.Smoothed(factor)
	if len(c.samples) < 2 || factor <= 0 {
		return camera
	}
	const stepS float32 = 1.0 / 240.0
	start := c.samples[0].T
	end := c.samples[len(c.samples)-1].T
	var br []float32
	for _, b := range breaks {
		if !math.IsNaN(float64(b)) && !math.IsInf(float64(b), 0) && b > start+1e-6 {
			br = append(br, b)
		}
	}
	sort.SliceStable(br, func(i, j int) bool { return br[i] < br[j] })
	dedup := br[:0]
	for _, b := range br {
		if len(dedup) == 0 || b-dedup[len(dedup)-1] >= 1e-6 {
			dedup = append(dedup, b)
		}
	}
	br = dedup
	if len(br) == 0 {
		return camera
	}
	stiffness, damping, mass := cursorSpringConfig(factor)
	unbroken := camera.samples
	drawn := make([]Sample, 0, len(unbroken)+2*len(br))
	i := 0
	var outX, outY float32
	haveOut := false
	for k, at := range br {
		if at >= end-1e-6 {
			break
		}
		first := i
		for first < len(unbroken) && unbroken[first].T < at && at-unbroken[first].T >= 1e-6 {
			first++
		}
		if first < i {
			first = i
		}
		drawn = append(drawn, unbroken[i:first]...)
		i = first
		x, y, ok := c.At(at)
		if !ok {
			x, y = 0, 0
		}
		vx, vy := c.velocityAfter(at, end)
		var leftX, leftY float32
		if haveOut {
			leftX, leftY = outX, outY
			haveOut = false
		} else if lx, ly, ok := sampleAt(unbroken, at); ok {
			leftX, leftY = lx, ly
		} else {
			leftX, leftY = x, y
		}
		drawn = append(drawn, Sample{T: at, X: leftX, Y: leftY})
		drawn = append(drawn, Sample{T: at, X: x, Y: y})
		if i < len(unbroken) && math.Abs(float64(unbroken[i].T-at)) < 1e-6 {
			i++
		}
		next := float32(math.Inf(1))
		if k+1 < len(br) {
			next = br[k+1]
		}
		visible := c.VisibleAt(at)
		for i < len(unbroken) {
			t, ux, uy := unbroken[i].T, unbroken[i].X, unbroken[i].Y
			if c.VisibleAt(t) != visible {
				if t >= next {
					last := drawn[len(drawn)-1]
					if sx, sy, ok := sampleAt([]Sample{last, {t, ux, uy}}, next); ok {
						outX, outY, haveOut = sx, sy, true
					}
				}
				break
			}
			tx, ty, ok := c.At(t)
			if !ok {
				tx, ty = 0, 0
			}
			x, vx = springStep(x, vx, tx, stiffness, damping, mass, stepS)
			y, vy = springStep(y, vy, ty, stiffness, damping, mass, stepS)
			if t >= next {
				last := drawn[len(drawn)-1]
				if sx, sy, ok := sampleAt([]Sample{last, {t, x, y}}, next); ok {
					outX, outY, haveOut = sx, sy, true
				}
				break
			}
			drawn = append(drawn, Sample{T: t, X: x, Y: y})
			i++
			prevIdx := i - 2
			if prevIdx < 0 {
				prevIdx = 0
			}
			px, py := unbroken[prevIdx].X, unbroken[prevIdx].Y
			rejoined := math.Abs(float64(x-ux)) < 1e-6 &&
				math.Abs(float64(y-uy)) < 1e-6 &&
				math.Abs(float64(vx-(ux-px)/stepS)) < 1e-4 &&
				math.Abs(float64(vy-(uy-py)/stepS)) < 1e-4
			if rejoined {
				break
			}
		}
	}
	drawn = append(drawn, unbroken[i:]...)
	var endBreak *float32
	for _, b := range br {
		if b >= end-1e-6 {
			v := b
			endBreak = &v
			break
		}
	}
	if endBreak != nil {
		var sx, sy float32
		haveS := false
		if haveOut {
			sx, sy, haveS = outX, outY, true
		} else if lx, ly, ok := sampleAt(drawn, *endBreak); ok {
			sx, sy, haveS = lx, ly, true
		}
		if haveS && len(c.samples) > 0 {
			b := *endBreak
			last := c.samples[len(c.samples)-1]
			cutIdx := 0
			for cutIdx < len(drawn) && drawn[cutIdx].T < b {
				cutIdx++
			}
			drawn = drawn[:cutIdx]
			drawn = append(drawn, Sample{T: b, X: sx, Y: sy})
			drawn = append(drawn, Sample{T: b, X: last.X, Y: last.Y})
		}
	}
	return &CursorTrack{
		samples:       drawn,
		cameraSamples: camera.cameraSamples,
		followSamples: camera.followSamples,
		clicks:        camera.clicks,
		clickPoints:   camera.clickPoints,
		visibility:    camera.visibility,
		types:         camera.types,
	}
}

// SmoothingGridBytes is the approximate allocation for the drawn, camera and follow
// grids of a smoothed variant.
func (c *CursorTrack) SmoothingGridBytes(factor float32, breaks int) int {
	if len(c.samples) < 2 || factor <= 0 {
		return 0
	}
	duration := c.samples[len(c.samples)-1].T - c.samples[0].T
	points := int(math.Ceil(float64(duration*240))) + 2
	return (3*points + 2*breaks) * 12
}

func (c *CursorTrack) velocityAfter(t, end float32) (float32, float32) {
	h := min32(1.0/30.0, end-t)
	ax, ay, okA := c.At(t)
	bx, by, okB := c.At(t + h)
	if okA && okB && h > 0 {
		return (bx - ax) / h, (by - ay) / h
	}
	return 0, 0
}

// Clone returns a copy sharing the immutable sample/click slices.
func (c *CursorTrack) Clone() *CursorTrack { return c.clone() }

// SharesSamplesWith reports whether two tracks share their sample grid (same backing data).
func (c *CursorTrack) SharesSamplesWith(other *CursorTrack) bool {
	if len(c.samples) == 0 || len(other.samples) == 0 {
		return len(c.samples) == len(other.samples)
	}
	return &c.samples[0] == &other.samples[0]
}

// SameTelemetry compares the inputs to smoothing, excluding derived view caches.
func (c *CursorTrack) SameTelemetry(other *CursorTrack) bool {
	if len(c.samples) != len(other.samples) || len(c.clicks) != len(other.clicks) ||
		len(c.clickPoints) != len(other.clickPoints) || len(c.visibility) != len(other.visibility) ||
		len(c.types) != len(other.types) {
		return false
	}
	for i := range c.samples {
		if c.samples[i] != other.samples[i] {
			return false
		}
	}
	for i := range c.clicks {
		if c.clicks[i] != other.clicks[i] || c.clickPoints[i] != other.clickPoints[i] {
			return false
		}
	}
	for i := range c.visibility {
		if c.visibility[i] != other.visibility[i] {
			return false
		}
	}
	for i := range c.types {
		if c.types[i] != other.types[i] {
			return false
		}
	}
	return true
}

func (c *CursorTrack) clone() *CursorTrack {
	return &CursorTrack{
		samples:       c.samples,
		cameraSamples: c.cameraSamples,
		followSamples: c.followSamples,
		clicks:        c.clicks,
		clickPoints:   c.clickPoints,
		visibility:    c.visibility,
		types:         c.types,
	}
}

func springSmooth(targets []float32, stiffness, damping, mass, stepS float32) []float32 {
	out := make([]float32, len(targets))
	if len(targets) == 0 {
		return out
	}
	x, v := targets[0], float32(0)
	out[0] = x
	for i := 1; i < len(targets); i++ {
		x, v = springStep(x, v, targets[i], stiffness, damping, mass, stepS)
		out[i] = x
	}
	return out
}

func springStep(x, v, target, stiffness, damping, mass, stepS float32) (float32, float32) {
	accel := (-stiffness*(x-target) - damping*v) / mass
	v = v + accel*stepS
	return x + v*stepS, v
}

func cursorSpringConfig(factor float32) (float32, float32, float32) {
	clamped := clamp32(factor, 0, 2)
	if clamped <= 0 {
		return 1000, 100, 1
	}
	const legacyMax float32 = 0.5
	if clamped <= legacyMax {
		n := clamp32(clamped/legacyMax, 0, 1)
		return 760 - n*420, 34 + n*24, 0.55 + n*0.45
	}
	n := clamp32((clamped-legacyMax)/(2.0-legacyMax), 0, 1)
	return 340 - n*180, 58 + n*22, 1.0 + n*0.35
}

func sin32(v float32) float32 { return float32(math.Sin(float64(v))) }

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
