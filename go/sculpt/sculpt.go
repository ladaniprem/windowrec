// Package sculpt ports crates/compositor/src/sculpt.rs: sculpted cursors for
// the original themes (mode 15 in the shaders). This module holds what the
// CPU needs: the shader identifier and the model box (SpriteShape) that places
// the hotspot, sets the ground rule and bounds the drawing box.
//
// Shapes are authored in the prototype frame: cursor height 1, x right, y UP,
// z toward the camera, screen at z = 0. The constants mirror the SCULPT_*
// constants in the three shaders.
package sculpt

import (
	"strings"

	"windowrec.local/compositor/framegeometry"
	"windowrec.local/compositor/prismmesh"
)

// SculptScale is sprite units per prototype unit: a sculpted cursor (~1.03
// tall) then has the size of the themes' flat arrow, which fills 87.5% of its
// sprite.
const SculptScale float32 = 0.85

const (
	zrefArrow float32 = 0.2
	zrefHand  float32 = 0.185
	zLow      float32 = 0.05
	vox       float32 = 0.0625
	zHighArr  float32 = 0.31
	zHighHand float32 = 0.4
)

var (
	boxPixelArrow  = [3]float32{-0.03, 0.72, 0.03}
	boxPixelHand   = [3]float32{-0.345, 0.72, 0.03}
	boxInkArrow    = [3]float32{-0.08, 0.6, 0.03}
	boxInkHand     = [3]float32{-0.36, 0.6, 0.03}
	boxCoralArrow  = [3]float32{-0.35, 0.6, 0.06}
	boxCoralHand   = [3]float32{-0.38, 0.62, 0.04}
	boxSproutArrow = [3]float32{-0.08, 0.87, 0.03}
	boxSproutHand  = [3]float32{-0.33, 0.56, 0.03}
	boxGlassArrow  = [3]float32{-0.1, 0.56, 0.03}
	boxGlassHand   = [3]float32{-0.4, 0.63, 0.03}
)

// themes in shader id order.
var themes = [6]string{"studio-ink", "prism-glow", "pop-coral", "pixel-candy", "star-sprout", "glass-lens"}

// modelBox returns the model box (x0, x1, top) in the prototype frame.
func modelBox(theme int, arrow bool) [3]float32 {
	switch themes[theme] {
	case "studio-ink":
		if arrow {
			return boxInkArrow
		}
		return boxInkHand
	case "pop-coral":
		if arrow {
			return boxCoralArrow
		}
		return boxCoralHand
	case "pixel-candy":
		if arrow {
			return boxPixelArrow
		}
		return boxPixelHand
	case "star-sprout":
		if arrow {
			return boxSproutArrow
		}
		return boxSproutHand
	case "glass-lens":
		if arrow {
			return boxGlassArrow
		}
		return boxGlassHand
	default:
		panic("unknown sculpted theme: " + themes[theme])
	}
}

// Refracts reports whether the sculpted cursor named by the scene is glass
// (the Prism Glow crystal, the Glass Lens lens): it refracts what is behind.
func Refracts(name string) bool {
	s, ok := SculptedShape(name)
	if !ok {
		return false
	}
	t := themes[int((s.Sculpt-1)/2)]
	return t == "prism-glow" || t == "glass-lens"
}

// SculptedShape returns the sculpted cursor named by the scene
// ("<theme>/<state>", cf. resolveCursorSprites) in the shape mode 15 expects.
// ok is false for an unknown name: the caller extrudes the sprite.
func SculptedShape(name string) (framegeometry.SpriteShape, bool) {
	themeName, state, found := strings.Cut(name, "/")
	if !found {
		return framegeometry.SpriteShape{}, false
	}
	theme := -1
	for i, t := range themes {
		if t == themeName {
			theme = i
			break
		}
	}
	if theme < 0 {
		return framegeometry.SpriteShape{}, false
	}
	var arrow bool
	switch state {
	case "arrow":
		arrow = true
	case "pointer":
		arrow = false
	default:
		return framegeometry.SpriteShape{}, false
	}
	sculptID := uint32(1 + 2*theme)
	if !arrow {
		sculptID++
	}
	if themes[theme] == "prism-glow" {
		// The mesh is already in the model frame: its box, top and bottom.
		idx := 0
		if !arrow {
			idx = 1
		}
		m := prismmesh.MODELS[idx]
		return framegeometry.SpriteShape{
			Size:      m.Size,
			Hotspot:   m.Hotspot,
			Top:       m.Top,
			MaxHeight: m.Height,
			Thick:     m.Thick,
			Sculpt:    sculptID,
		}, true
	}
	box := modelBox(theme, arrow)
	x0, x1, y1 := box[0], box[1], box[2]
	zref, zHigh := zrefHand, zHighHand
	if arrow {
		zref, zHigh = zrefArrow, zHighArr
	}
	s := SculptScale
	// Model frame: y points down, so the box's top-left corner is (x0, y1).
	size := [2]float32{(x1 - x0) * s, 1.0}
	return framegeometry.SpriteShape{
		Size:      size,
		Hotspot:   [2]float32{-x0 * s / size[0], y1 * s},
		Top:       y1 * s,
		MaxHeight: (zHigh - zref) * s,
		Thick:     (zref - zLow) * s,
		Sculpt:    sculptID,
	}, true
}
