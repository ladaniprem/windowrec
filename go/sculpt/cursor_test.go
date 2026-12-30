package sculpt

import (
	"math"
	"testing"

	"windowrec.local/compositor/framegeometry"
	"windowrec.local/compositor/scene"
)

func TestModelShapeUsesSculptedOrExtrudedHotspot(t *testing.T) {
	sdf := framegeometry.SpriteShape{Size: [2]float32{0.5, 1}, Top: 0.3, Thick: framegeometry.MODEL_THICK}
	name := "prism-glow/arrow"
	sprite := &scene.SceneCursorSprite{Sculpt: &name, HotspotX: 0.1, HotspotY: 0.2}
	got := ModelShape(sprite, sdf)
	sh, _ := SculptedShape(name)
	if got != sh {
		t.Errorf("sculpted shape = %+v want %+v", got, sh)
	}
	unknown := "nothing/arrow"
	sprite = &scene.SceneCursorSprite{Sculpt: &unknown, HotspotX: 0.1, HotspotY: 0.2}
	got = ModelShape(sprite, sdf)
	if got.Hotspot != ([2]float32{0.1, 0.2}) || got.Top != 0.3 {
		t.Errorf("unknown sculpt falls back to extruded at scene hotspot: %+v", got)
	}
}

func TestCursorGlassCB(t *testing.T) {
	clip := [4]float32{0, 0, 1, 1}
	render := [2]float32{1000, 1000}
	placement := framegeometry.UprightPlacement([2]float32{0.5, 0.5})
	cb, ok := CursorGlassCB(placement, 100, "glass-lens/arrow", 0.9, clip, render)
	if !ok {
		t.Fatal("glass-lens arrow must resolve")
	}
	shape, _ := SculptedShape("glass-lens/arrow")
	if cb.Mode != 19 || cb.DstPrev != clip || cb.Color[3] != 0.9 || cb.RadiusPx != shape.Size[0]/shape.Size[1] {
		t.Errorf("glass cb = %+v", cb)
	}
	if cb.TrailA[0] != float32(shape.Sculpt) {
		t.Errorf("sculpt id = %v want %v", cb.TrailA[0], shape.Sculpt)
	}
	// Upright placement has a positive width unit derived from shape height.
	if !(cb.Src[0] > 0 && cb.Src[1] > 0) {
		t.Errorf("unit = %v", cb.Src)
	}
	h := shape.Size[1] * 100
	if math.Abs(float64(cb.Src[0]*render[0]-h)) > 1e-3 {
		t.Errorf("unit px = %v want sprite height %v", cb.Src[0]*render[0], h)
	}
	if _, ok := CursorGlassCB(placement, 100, "studio-ink/text", 1, clip, render); ok {
		t.Error("non-sculpt name must return false")
	}
}
