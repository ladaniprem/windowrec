package textanim

import (
	"math"
	"testing"
)

const long float32 = 10000.0

func near(a, b float32) bool { return float32(math.Abs(float64(a-b))) < 1e-3 }

func TestNoAnimationShowsTextAsIs(t *testing.T) {
	for _, at := range []float32{0, 350, 5000} {
		if TextAnimationState("", at, long) != Idle() || TextAnimationState("none", at, long) != Idle() {
			t.Errorf("none at %v must be idle", at)
		}
	}
}

func TestUnknownNameShowsText(t *testing.T) {
	if TextAnimationState("kenburns", 0, long) != Idle() {
		t.Error("unknown animation must be idle")
	}
}

func TestEveryAnimationSettlesOnPlainText(t *testing.T) {
	for _, name := range []string{"fade", "rise", "pop", "slide-left", "typewriter", "pulse"} {
		end := TextAnimationState(name, TextAnimationDurationMs+1, long)
		if !near(end.Opacity, 1) || !near(end.Scale, 1) || !near(end.TranslateX, 0) ||
			!near(end.TranslateY, 0) || !near(end.Reveal, 1) {
			t.Errorf("%s did not settle: %+v", name, end)
		}
	}
}

func TestFadeAndRiseStartInvisible(t *testing.T) {
	if fade := TextAnimationState("fade", 0, long); fade.Opacity != 0 {
		t.Errorf("fade opacity = %v", fade.Opacity)
	}
	rise := TextAnimationState("rise", 0, long)
	if rise.Opacity != 0 || !near(rise.TranslateY, 18) {
		t.Errorf("rise start = %+v", rise)
	}
}

func TestSlideLeftEntersFromRight(t *testing.T) {
	s := TextAnimationState("slide-left", 0, long)
	if !near(s.TranslateX, -28) {
		t.Errorf("translate_x = %v, want -28", s.TranslateX)
	}
}

func TestPopOvershootsThenComesBack(t *testing.T) {
	var mid float32
	for i := 0; i <= 100; i++ {
		s := TextAnimationState("pop", float32(i)*7.0, long)
		if s.Scale > mid {
			mid = s.Scale
		}
	}
	if mid <= 1.0 {
		t.Errorf("no overshoot: max scale %v", mid)
	}
	if TextAnimationState("pop", 0, long).Scale < 0.72 {
		t.Error("floor 0.72 not respected")
	}
}

func TestPulseSwellsInMiddleAndNeverMoves(t *testing.T) {
	mid := TextAnimationState("pulse", TextAnimationDurationMs*0.5, long)
	if !near(mid.Scale, 1.06) || mid.Opacity != 1 || mid.TranslateX != 0 {
		t.Errorf("pulse mid = %+v", mid)
	}
}

func TestTypewriterRevealsLinearlyWithoutFading(t *testing.T) {
	cases := []struct {
		at, want float32
	}{{0, 0}, {175, 0.25}, {350, 0.5}, {700, 1}}
	for _, c := range cases {
		s := TextAnimationState("typewriter", c.at, long)
		if !near(s.Reveal, c.want) || s.Opacity != 1 {
			t.Errorf("at %v: %+v", c.at, s)
		}
	}
}

func TestNegativeElapsedIsStart(t *testing.T) {
	if s := TextAnimationState("fade", -50, long); s.Opacity != 0 {
		t.Errorf("opacity = %v", s.Opacity)
	}
}

func TestEveryEntranceLeavesTheWayItCame(t *testing.T) {
	for _, name := range []string{"fade", "rise", "pop", "slide-left", "typewriter"} {
		start := TextAnimationState(name, 0, long)
		end := TextAnimationState(name, long, long)
		if start != end {
			t.Errorf("%s: start %+v != end %+v", name, start, end)
		}
		halfExit := TextAnimationState(name, long-TextExitDurationMs*0.5, long)
		halfEnter := TextAnimationState(name, TextAnimationDurationMs*0.5, long)
		if halfExit != halfEnter {
			t.Errorf("%s: half exit %+v != half enter %+v", name, halfExit, halfEnter)
		}
	}
}

func TestExitOnlyStartsInLast300ms(t *testing.T) {
	if before := TextAnimationState("fade", long-TextExitDurationMs, long); before != Idle() {
		t.Errorf("before exit must be idle: %+v", before)
	}
	during := TextAnimationState("fade", long-100, long)
	if !(during.Opacity > 0 && during.Opacity < 1) {
		t.Errorf("opacity during exit = %v", during.Opacity)
	}
}

func TestShortRegionSplitsTime(t *testing.T) {
	const region float32 = 500
	atJoin := TextAnimationState("fade", 350, region)
	if !near(atJoin.Opacity, 1) {
		t.Errorf("seam opacity = %v", atJoin.Opacity)
	}
	rising := TextAnimationState("fade", 175, region)
	falling := TextAnimationState("fade", 425, region)
	if !near(rising.Opacity, falling.Opacity) {
		t.Errorf("rising %+v != falling %+v", rising, falling)
	}
	if TextAnimationState("fade", region, region).Opacity != 0 {
		t.Error("end opacity must be 0")
	}
}

func TestPulseHasNoExit(t *testing.T) {
	if s := TextAnimationState("pulse", long-10, long); s != Idle() {
		t.Errorf("pulse end = %+v", s)
	}
	mid := TextAnimationState("pulse", TextAnimationDurationMs*0.5, 500)
	if !near(mid.Scale, 1.06) {
		t.Errorf("short region sped up pulse: scale %v", mid.Scale)
	}
}

func TestEmptyRegionDoesNotDivideByZero(t *testing.T) {
	s := TextAnimationState("fade", 0, 0)
	if math.IsNaN(float64(s.Opacity)) || math.IsInf(float64(s.Opacity), 0) {
		t.Errorf("opacity not finite: %v", s.Opacity)
	}
}

func TestRevealDirectionUsesUnicodeBidiClasses(t *testing.T) {
	if IsRTLText("१. مرحبا") {
		t.Error("U+0967 is strong L")
	}
	if !IsRTLText("\u0345مرحبا") {
		t.Error("U+0345 is a nonspacing mark")
	}
	if !IsRTLText("\u2066English\u2069 مرحبا") {
		t.Error("must skip isolated text")
	}
	if !IsRTLText("تسجيل الشاشة: الإصدار 2.2") || !IsRTLText("1. تسجيل الشاشة") ||
		!IsRTLText("\uFEFFمرحبا") {
		t.Error("Arabic RTL text not detected")
	}
	if IsRTLText("WindowRec 2.2 — Release") || IsRTLText("\uFEFFWindowRec 2.2 — Release") {
		t.Error("LTR text detected as RTL")
	}
	if IsRTLText("Welcome to مرحبا world!") {
		t.Error("first strong char is L and must win")
	}
	if !IsRTLText("مرحبا WindowRec!") {
		t.Error("first strong char is R and must win")
	}

	dst, src := RevealQuad(100, 50, 400, 80, 0.25, false)
	if !nearf(dst[0], 100) || !nearf(dst[2], 100) || !nearf(src[0], 0) || !nearf(src[2], 0.25) {
		t.Errorf("LTR quad dst=%v src=%v", dst, src)
	}
	dst, src = RevealQuad(100, 50, 400, 80, 0.25, true)
	if !nearf(dst[0], 400) || !nearf(dst[2], 100) || !nearf(src[0], 0.75) || !nearf(src[2], 1) {
		t.Errorf("RTL quad dst=%v src=%v", dst, src)
	}
	dst, src = RevealQuad(100, 50, 400, 80, 0.5, true)
	if !nearf(dst[0], 300) || !nearf(dst[2], 200) || !nearf(src[0], 0.5) || !nearf(src[2], 1) {
		t.Errorf("RTL half quad dst=%v src=%v", dst, src)
	}
}

func nearf(a, b float32) bool { return float32(math.Abs(float64(a-b))) < 1e-4 }
