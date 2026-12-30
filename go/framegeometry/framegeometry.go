// Package framegeometry holds the CPU-side sprite geometry types shared by the
// compositor modules. This is the first slice of the large frame_geometry.rs
// port: SpriteShape is what the sculpted/extruded cursor modes need.
package framegeometry

// MODEL_THICK is the extruded sprite's thickness: its top is z = 0, its bottom
// is z = -thick.
const MODEL_THICK float32 = 0.19

// SpriteShape is what the mode-15 shader knows about the sprite it extrudes:
// its rect in model space and the top of its silhouette.
type SpriteShape struct {
	// Sprite size in model units: its longest side is 1.
	Size [2]float32
	// Hotspot as a fraction of the sprite.
	Hotspot [2]float32
	// Top of the silhouette (alpha 0.5), fraction of the sprite height.
	Top float32
	// Model height above z = 0, in model units: 0 for an extruded sprite.
	MaxHeight float32
	// Thickness below z = 0: MODEL_THICK for an extruded sprite, the model's
	// own thickness for a sculpted cursor.
	Thick float32
	// Sculpted cursor the shader draws (sculpt), 0 for the extruded sprite.
	Sculpt uint32
}

// Origin is the sprite's top-left corner in model space.
func (s SpriteShape) Origin() [2]float32 {
	return [2]float32{-s.Hotspot[0] * s.Size[0], -s.Hotspot[1] * s.Size[1]}
}
