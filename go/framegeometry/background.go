package framegeometry

import (
	"math"
	"reflect"

	"windowrec.local/compositor/scene"
)

// BackgroundKey decides alone whether the composited background can be reused from the
// previous frame. It holds the background description, blur strength, fallback colour
// and render size used for the cache.
type BackgroundKey struct {
	Background *scene.SceneBackground
	Blur       float32
	Fallback   [4]float32
	RenderPx   [2]float32
}

// BackgroundKeyOf builds the key for a static background. ok=false for an animated
// background, which changes every frame.
func BackgroundKeyOf(background *scene.SceneBackground, blur float32, fallback [4]float32, renderPx [2]float32) (BackgroundKey, bool) {
	if background != nil && (background.Kind == "gradient" || background.Kind == "image") &&
		background.Motion != scene.MotionNone {
		return BackgroundKey{}, false
	}
	return BackgroundKey{Background: cloneBackground(background), Blur: blur, Fallback: fallback, RenderPx: renderPx}, true
}

func cloneBackground(b *scene.SceneBackground) *scene.SceneBackground {
	if b == nil {
		return nil
	}
	c := *b
	if b.Stops != nil {
		c.Stops = append([]string{}, b.Stops...)
	}
	if b.Offsets != nil {
		c.Offsets = append([]float32{}, b.Offsets...)
	}
	return &c
}

// Matches reports whether the requested background is this one.
func (k BackgroundKey) Matches(background *scene.SceneBackground, blur float32, fallback [4]float32, renderPx [2]float32) bool {
	return reflect.DeepEqual(k.Background, background) &&
		k.Blur == blur &&
		k.Fallback == fallback &&
		k.RenderPx == renderPx
}

// WallpaperMotionSlots returns the free slots for the animated background modes 5/6:
// fx.zw = (wrapped programme time, motion index), mb.x = aspect ratio. A still
// background returns zero slots exactly as before animations existed.
func WallpaperMotionSlots(motion scene.WallpaperMotion, programmeT, aspect float32) ([2]float32, [4]float32) {
	var index float32
	switch motion {
	case scene.MotionNone:
		return [2]float32{}, [4]float32{}
	case scene.MotionDrift:
		index = 1
	case scene.MotionAurora:
		index = 2
	case scene.MotionWaves:
		index = 3
	default:
		return [2]float32{}, [4]float32{}
	}
	wrapped := float32(math.Mod(float64(programmeT), float64(WallpaperMotionPeriodS)))
	if wrapped < 0 {
		wrapped += WallpaperMotionPeriodS
	}
	return [2]float32{wrapped, index}, [4]float32{aspect, 0, 0, 0}
}

// GradientLayer builds the mode-5 linear gradient layer with up to four knots
// [r,g,b,position] in color, src_prev, dst_prev, src in gradient order.
func GradientLayer(stops []string, offsets []float32, fallback [4]float32) LayerCB {
	knots := make([][4]float32, 0, maxInt(4, len(stops)))
	floor := float32(0)
	for i, stop := range stops {
		c, ok := ParseHex(stop)
		if !ok {
			continue
		}
		var raw float32
		switch {
		case len(offsets) == len(stops):
			raw = offsets[i]
		case len(stops) > 1:
			raw = float32(i) / float32(len(stops)-1)
		default:
			raw = 0
		}
		at := floor
		if !math.IsNaN(float64(raw)) && !math.IsInf(float64(raw), 0) {
			at = clamp(raw, 0, 1)
		}
		if at < floor {
			at = floor
		}
		floor = at
		// Translucent stops are premultiplied: the background below is opaque.
		knots = append(knots, [4]float32{c[0] * c[3], c[1] * c[3], c[2] * c[3], at})
	}
	if len(knots) == 0 {
		knots = append(knots, [4]float32{fallback[0], fallback[1], fallback[2], 0})
	}
	for len(knots) > 4 {
		best, bestMiss := 1, float32(math.Inf(1))
		for i := 1; i < len(knots)-1; i++ {
			m := gradientMiss(knots, i)
			if m < bestMiss {
				best, bestMiss = i, m
			}
		}
		knots = append(knots[:best], knots[best+1:]...)
	}
	for len(knots) < 4 {
		knots = append(knots, knots[len(knots)-1])
	}
	return LayerCB{
		Mode:    5,
		Color:   knots[0],
		SrcPrev: knots[1],
		DstPrev: knots[2],
		Src:     knots[3],
	}
}

func gradientMiss(knots [][4]float32, i int) float32 {
	p, k, n := knots[i-1], knots[i], knots[i+1]
	span := n[3] - p[3]
	if span <= 1e-6 {
		return 0
	}
	f := (k[3] - p[3]) / span
	var sum float32
	for c := 0; c < 3; c++ {
		sum += float32(math.Abs(float64(k[c] - (p[c] + (n[c]-p[c])*f))))
	}
	return sum
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
