package textplate

import (
	"math"
	"testing"
)

func near(a, b float32) bool { return math.Abs(float64(a-b)) < 1e-4 }

func TestReferenceBoxModelAtDefaultCaptionSize(t *testing.T) {
	px, py := Padding(48.0)
	if !near(px, 9.6) {
		t.Errorf("padX = %v, want 9.6", px)
	}
	if !near(py, 4.8) {
		t.Errorf("padY = %v, want 4.8", py)
	}
	if !near(Radius(48.0, 400.0, 60.0), 4.0) {
		t.Errorf("radius = %v, want 4.0", Radius(48.0, 400.0, 60.0))
	}
}

func TestPaddingScalesWithFont(t *testing.T) {
	x1, y1 := Padding(48.0)
	x2, y2 := Padding(96.0)
	if !near(x2, x1*2.0) || !near(y2, y1*2.0) {
		t.Errorf("padding did not double with font")
	}
}

func TestRadiusNeverDegeneratesPlate(t *testing.T) {
	if !near(Radius(200.0, 300.0, 6.0), 3.0) {
		t.Errorf("thin plate radius = %v, want 3.0", Radius(200.0, 300.0, 6.0))
	}
	if Radius(48.0, 0.0, 0.0) < 0 {
		t.Errorf("radius went negative")
	}
}

func TestLayoutWidthNeverCollapses(t *testing.T) {
	if !near(LayoutWidth(1000.0, 48.0), 1000.0-19.2) {
		t.Errorf("layout width = %v", LayoutWidth(1000.0, 48.0))
	}
	if LayoutWidth(4.0, 200.0) < 1.0 {
		t.Errorf("layout width collapsed: %v", LayoutWidth(4.0, 200.0))
	}
}
