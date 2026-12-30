// Package config ports crates/compositor/src/config.rs: the cumulative
// benchmark configurations C0..C8. Each cfg adds one capability layer on top
// of the previous one, so the fps delta between rows is the cost of that layer.
package config

// Cfg is one cumulative benchmark configuration.
type Cfg struct {
	Name       string
	Composite  bool    // C1+: composite 2 sources (otherwise decode+encode only = C0)
	Rounded    bool    // C2+: rounded corners (SDF)
	Shadow     bool    // C3+: drop shadows
	BgBlur     float32 // C4+: blurred background strength 0..1 (0 = off)
	Zoom       bool    // C5+: animated zoom
	LayoutAnim bool    // C6+: layout animation A<->B
	Cursor     bool    // C7+: custom cursor + click bounce
	MblurN     uint32  // C8: motion blur — velocity taps (1 = off)
	Desc       string
}

// All returns C0..C8, cumulative.
func All() []Cfg {
	base := Cfg{
		Name:   "C0",
		Desc:   "decode + encode, no compositing",
		MblurN: 1,
	}
	c1 := base
	c1.Name = "C1"
	c1.Composite = true
	c1.Desc = "+ background, layout, 2 sources (E1)"

	c2 := c1
	c2.Name = "C2"
	c2.Rounded = true
	c2.Desc = "+ rounded corners (E2)"

	c3 := c2
	c3.Name = "C3"
	c3.Shadow = true
	c3.Desc = "+ drop shadows (E4)"

	c4 := c3
	c4.Name = "C4"
	c4.BgBlur = 0.5
	c4.Desc = "+ blurred background (E3)"

	c5 := c4
	c5.Name = "C5"
	c5.Zoom = true
	c5.Desc = "+ animated zoom"

	c6 := c5
	c6.Name = "C6"
	c6.LayoutAnim = true
	c6.Desc = "+ layout animation"

	c7 := c6
	c7.Name = "C7"
	c7.Cursor = true
	c7.Desc = "+ custom cursor (bounce)"

	c8 := c7
	c8.Name = "C8"
	c8.MblurN = 8
	c8.Desc = "+ motion blur (velocity, 8 taps)"

	return []Cfg{base, c1, c2, c3, c4, c5, c6, c7, c8}
}

// ByName finds a cfg by name.
func ByName(name string) (Cfg, bool) {
	for _, c := range All() {
		if c.Name == name {
			return c, true
		}
	}
	return Cfg{}, false
}

// C8 returns the full cumulative cfg, the starting point for exports that
// reproduce the preview exactly.
func C8() Cfg {
	c, ok := ByName("C8")
	if !ok {
		panic("C8 is in All()")
	}
	return c
}
