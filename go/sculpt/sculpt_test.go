package sculpt

import (
	"math"
	"testing"

	"windowrec.local/compositor/prismmesh"
)

var names = [12]string{
	"studio-ink/arrow", "studio-ink/pointer",
	"prism-glow/arrow", "prism-glow/pointer",
	"pop-coral/arrow", "pop-coral/pointer",
	"pixel-candy/arrow", "pixel-candy/pointer",
	"star-sprout/arrow", "star-sprout/pointer",
	"glass-lens/arrow", "glass-lens/pointer",
}

func TestEachThemeArrowAndHandHasOwnIDInShaderOrder(t *testing.T) {
	for k, name := range names {
		shape, ok := SculptedShape(name)
		if !ok {
			t.Fatalf("%s did not resolve", name)
		}
		if shape.Sculpt != uint32(k)+1 {
			t.Errorf("%s sculpt = %d, want %d", name, shape.Sculpt, k+1)
		}
	}
}

func TestOtherStatesAndThemesKeptExtrudedSprite(t *testing.T) {
	for _, name := range []string{
		"default/arrow", "pop-coral/text", "pop-coral", "", "pop-coral/arrow/x", "prism-glow/text",
	} {
		if _, ok := SculptedShape(name); ok {
			t.Errorf("%s must not be sculpted", name)
		}
	}
}

func TestBoxHoldsHotspotAndSilhouetteTop(t *testing.T) {
	for _, name := range names {
		s, _ := SculptedShape(name)
		if !(s.Hotspot[0] >= 0 && s.Hotspot[0] < 1 && s.Hotspot[1] >= 0 && s.Hotspot[1] < 1) {
			t.Errorf("%s hotspot out of range: %v", name, s.Hotspot)
		}
		if s.Top > s.Hotspot[1]+1e-6 {
			t.Errorf("%s silhouette top above hotspot", name)
		}
		if !(s.Thick > 0.04 && s.MaxHeight > 0) {
			t.Errorf("%s thick=%v maxHeight=%v", name, s.Thick, s.MaxHeight)
		}
		if !(s.Size[0] < 1 && s.Size[1] == 1) {
			t.Errorf("%s size=%v longest side is not 1", name, s.Size)
		}
	}
}

func TestOnlyGlassThemesRefract(t *testing.T) {
	for _, name := range names {
		glass := len(name) >= 10 && (name[:10] == "prism-glow" || name[:10] == "glass-lens")
		if got := Refracts(name); got != glass {
			t.Errorf("%s refracts=%v, want %v", name, got, glass)
		}
	}
	if Refracts("prism-glow/text") || Refracts("glass-lens/text") {
		t.Error("non-sculpted names must not refract")
	}
}

func TestPrismBoxesHoldTheirMesh(t *testing.T) {
	for k, name := range []string{"prism-glow/arrow", "prism-glow/pointer"} {
		s, _ := SculptedShape(name)
		m := prismmesh.MODELS[k]
		x0 := -s.Hotspot[0] * s.Size[0]
		y0 := -s.Hotspot[1] * s.Size[1]
		inside := func(x, y float32) bool {
			return x >= x0 && x <= x0+s.Size[0] && y >= y0 && y <= y0+s.Size[1]
		}
		zlo := float32(math.MaxFloat32)
		zhi := float32(-math.MaxFloat32)
		for i := m.TriStart; i < m.TriStart+m.TriCount; i++ {
			tri := prismmesh.TRIS[4*i : 4*i+4]
			offsets := [3][3]float32{{0, 0, 0}, {tri[1][0], tri[1][1], tri[1][2]}, {tri[2][0], tri[2][1], tri[2][2]}}
			for _, e := range offsets {
				x, y, z := tri[0][0]+e[0], tri[0][1]+e[1], tri[0][2]+e[2]
				if !inside(x, y) {
					t.Errorf("%s: vertex (%v, %v) outside the box", name, x, y)
				}
				if z < zlo {
					zlo = z
				}
				if z > zhi {
					zhi = z
				}
			}
		}
		for _, p := range prismmesh.POLYS[m.SilStart : m.SilStart+m.SilCount] {
			if !inside(p[0], p[1]) {
				t.Errorf("%s: silhouette (%v, %v) outside the box", name, p[0], p[1])
			}
		}
		for _, p := range prismmesh.POLYS[m.OutStart : m.OutStart+m.OutCount] {
			if !inside(p[0], p[1]) {
				t.Errorf("%s: contour (%v, %v) outside the box", name, p[0], p[1])
			}
		}
		if math.Abs(float64(zlo+s.Thick)) >= 1e-5 {
			t.Errorf("%s: bottom %v, thickness %v", name, zlo, s.Thick)
		}
		if math.Abs(float64(zhi-s.MaxHeight)) >= 1e-5 {
			t.Errorf("%s: top %v, height %v", name, zhi, s.MaxHeight)
		}
	}
}

func TestEachCrystalTriangleSitsInItsBox(t *testing.T) {
	for k, m := range prismmesh.MODELS {
		next := m.TriStart
		for b := m.BoxStart; b < m.BoxStart+m.BoxCount; b++ {
			lo, hi := prismmesh.BOXES[2*b], prismmesh.BOXES[2*b+1]
			first, count := int(lo[3]), int(hi[3])
			if first != next {
				t.Errorf("model %d box %d: non-contiguous triangles (%d != %d)", k, b, first, next)
			}
			next += count
			for i := first; i < first+count; i++ {
				tri := prismmesh.TRIS[4*i : 4*i+4]
				offsets := [3][3]float32{{0, 0, 0}, {tri[1][0], tri[1][1], tri[1][2]}, {tri[2][0], tri[2][1], tri[2][2]}}
				for _, e := range offsets {
					v := [3]float32{tri[0][0] + e[0], tri[0][1] + e[1], tri[0][2] + e[2]}
					for a := 0; a < 3; a++ {
						if v[a] < lo[a] || v[a] > hi[a] {
							t.Errorf("model %d box %d: vertex %v outside", k, b, v)
						}
					}
				}
			}
		}
		if next != m.TriStart+m.TriCount {
			t.Errorf("model %d: triangles outside boxes", k)
		}
	}
}
