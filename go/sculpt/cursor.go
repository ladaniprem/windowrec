package sculpt

import (
	"math"

	"windowrec.local/compositor/framegeometry"
	"windowrec.local/compositor/scene"
)

// ModelShape gives the mode-15 shape for sprite: its sculpted cursor if it has
// one, otherwise the extruded sdfShape at the scene hotspot.
func ModelShape(sprite *scene.SceneCursorSprite, sdfShape framegeometry.SpriteShape) framegeometry.SpriteShape {
	if sprite.Sculpt != nil {
		if sh, ok := SculptedShape(*sprite.Sculpt); ok {
			return sh
		}
	}
	sdfShape.Hotspot = [2]float32{sprite.HotspotX, sprite.HotspotY}
	return sdfShape
}

// CursorGlassCB builds the flat glass lens layer (mode 19) for a sculpted cursor.
func CursorGlassCB(placement framegeometry.CursorPlacement, sizePx float32, name string, alpha float32, clip [4]float32, renderPx [2]float32) (framegeometry.LayerCB, bool) {
	shape, ok := SculptedShape(name)
	if !ok {
		return framegeometry.LayerCB{}, false
	}
	rw, rh := renderPx[0], renderPx[1]
	spritePx := [2]float32{shape.Size[0] * sizePx, shape.Size[1] * sizePx}
	cb := framegeometry.CursorSpriteCB(placement, spritePx, shape.Hotspot, alpha, clip, renderPx)
	if cb.Mode < 12.5 {
		w, h := cb.Dst[2]*rw, cb.Dst[3]*rh
		cb.QuadPx = [2]float32{w, h}
		cb.Fx = [4]float32{0, 0, w, 0}
		cb.SrcPrev = [4]float32{w, h, 0, h}
		cb.DstPrev = clip
	}
	dx := cb.SrcPrev[2] - cb.Fx[0]
	dy := cb.SrcPrev[3] - cb.Fx[1]
	unitPx := float32(math.Hypot(float64(dx), float64(dy))) / shape.Size[1]
	cb.Mode = 19
	cb.Src = [4]float32{unitPx / rw, unitPx / rh, 0, 0}
	origin := shape.Origin()
	cb.Color = [4]float32{origin[0], origin[1], unitPx, alpha}
	cb.RadiusPx = shape.Size[0] / shape.Size[1]
	cb.TrailA = [4]float32{float32(shape.Sculpt), 0, 0, 0}
	return cb, true
}
