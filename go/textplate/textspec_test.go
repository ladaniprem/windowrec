package textplate

import (
	"math"
	"testing"
)

func textSpec(content string) TextSpec {
	return TextSpec{
		Content:    content,
		Color:      [4]float32{1, 1, 1, 1},
		Background: [4]float32{0, 0, 0, 0},
		FontSizePx: 32,
		FontFamily: "Inter",
		Bold:       true,
		Italic:     false,
		Underline:  false,
		Align:      "center",
		Valign:     "center",
		BoxPx:      [2]uint32{400, 120},
	}
}

func TestTextSpecCacheKey(t *testing.T) {
	if textSpec("Bonjour").CacheKey() != textSpec("Bonjour").CacheKey() {
		t.Error("identical specs must share the key")
	}
	base := textSpec("Bonjour").CacheKey()
	cases := []struct {
		name   string
		mutate func(*TextSpec)
	}{
		{"content", func(s *TextSpec) { s.Content = "Bonsoir" }},
		{"size", func(s *TextSpec) { s.FontSizePx = 33 }},
		{"italic", func(s *TextSpec) { s.Italic = true }},
		{"colour", func(s *TextSpec) { s.Color = [4]float32{1, 0, 0, 1} }},
		{"align", func(s *TextSpec) { s.Align = "left" }},
		{"valign", func(s *TextSpec) { s.Valign = "bottom" }},
		{"box", func(s *TextSpec) { s.BoxPx = [2]uint32{401, 120} }},
		{"family", func(s *TextSpec) { s.FontFamily = "Noto Sans" }},
		{"background", func(s *TextSpec) { s.Background = [4]float32{0, 0, 0, 1} }},
		{"underline", func(s *TextSpec) { s.Underline = true }},
	}
	for _, c := range cases {
		other := textSpec("Bonjour")
		c.mutate(&other)
		if other.CacheKey() == base {
			t.Errorf("%s change must change cache key", c.name)
		}
	}
	// Unicode stability and distinctness.
	for _, content := range []string{"مرحبا", "こんにちは", "Grüße", "Здравствуйте"} {
		if textSpec(content).CacheKey() != textSpec(content).CacheKey() {
			t.Errorf("unicode %q key unstable", content)
		}
	}
	if textSpec("مرحبا").CacheKey() == textSpec("こんにちは").CacheKey() {
		t.Error("different unicode content must differ")
	}
}

func TestPlateRectAnchorsAndClamp(t *testing.T) {
	metricsFor := func(valign string, boxH, textH, padY float32) [4]float32 {
		layoutH := math.Max(float64(boxH-padY*2), 1)
		slack := math.Max(layoutH-float64(textH), 0)
		top := float32(0)
		switch valign {
		case "top":
			top = 0
		case "bottom":
			top = float32(slack)
		default:
			top = float32(slack * 0.5)
		}
		return [4]float32{0, top, 200, textH}
	}
	const boxW, boxH, padY, textH = float32(400), float32(120), float32(4.8), float32(56)
	m := metricsFor("bottom", boxH, textH, padY)
	r := PlateRect(m, [2]float32{boxW, boxH}, 9.6, padY)
	if math.Abs(float64(r[3]-boxH)) >= 0.01 {
		t.Errorf("bottom anchored plate bottom = %v want %v", r[3], boxH)
	}
	if r[1] < 0 {
		t.Errorf("plate top outside: %v", r[1])
	}
	if math.Abs(float64(r[3]-r[1]-(textH+padY*2))) >= 0.01 {
		t.Errorf("plate height = %v want %v", r[3]-r[1], textH+padY*2)
	}
	// Centered plate matches the legacy formula.
	legacyTop := (boxH-textH)*0.5 - padY
	legacyBottom := (boxH-textH)*0.5 + textH + padY
	mc := metricsFor("center", boxH, textH, padY)
	rc := PlateRect(mc, [2]float32{boxW, boxH}, 9.6, padY)
	if math.Abs(float64(rc[1]-legacyTop)) >= 0.01 || math.Abs(float64(rc[3]-legacyBottom)) >= 0.01 {
		t.Errorf("centered plate = %v,%v want %v,%v", rc[1], rc[3], legacyTop, legacyBottom)
	}
	// Larger-than-box block is clamped on every anchor.
	for _, valign := range []string{"top", "center", "bottom"} {
		m := metricsFor(valign, 60, 400, 4.8)
		r := PlateRect(m, [2]float32{200, 60}, 9.6, 4.8)
		if r[0] < 0 || r[1] < 0 || r[2] > 200.01 || r[3] > 60.01 {
			t.Errorf("%s: plate left box: %v", valign, r)
		}
	}
}

func TestWideAndHorizontalAlignment(t *testing.T) {
	w := Wide("a😀")
	if len(w) != 4 || w[0] != 'a' || w[len(w)-1] != 0 {
		t.Errorf("wide = %v", w)
	}
	if Wide("") == nil || len(Wide("")) != 1 || Wide("")[0] != 0 {
		t.Errorf("wide empty = %v", Wide(""))
	}
	if rtl, h := HorizontalAlignment("left", "hello"); rtl || h != "leading" {
		t.Errorf("LTR left = %v %v", rtl, h)
	}
	if rtl, h := HorizontalAlignment("right", "hello"); rtl || h != "trailing" {
		t.Errorf("LTR right = %v %v", rtl, h)
	}
	if rtl, h := HorizontalAlignment("left", "مرحبا"); !rtl || h != "trailing" {
		t.Errorf("RTL left = %v %v", rtl, h)
	}
	if rtl, h := HorizontalAlignment("right", "مرحبا"); !rtl || h != "leading" {
		t.Errorf("RTL right = %v %v", rtl, h)
	}
	if _, h := HorizontalAlignment("center", "hello"); h != "center" {
		t.Errorf("center = %v", h)
	}
}
