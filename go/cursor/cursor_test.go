package cursor

import (
	"math"
	"os"
	"path/filepath"
	"testing"
)

func near(a, b, tol float32) bool { return float32(math.Abs(float64(a-b))) < tol }

func TestBounceEnvelope(t *testing.T) {
	tr := New([]Sample{{0, 0.5, 0.5}, {1, 0.5, 0.5}}, []float32{0.5}, nil)
	if got := tr.Bounce(0.2); got > 1.0 {
		t.Errorf("bounce during press > 1: %v", got)
	}
	press := tr.Bounce(0.5 + 0.38*0.26/2)
	if !near(press, 1.0-0.24, 0.01) {
		t.Errorf("press bottom = %v, want ~0.76", press)
	}
	rebound := tr.Bounce(0.5 + 0.38*0.26 + 0.31*0.26)
	if rebound <= 1.0 {
		t.Errorf("rebound must be > 1, got %v", rebound)
	}
	if got := tr.Bounce(0.5 + 0.26); got != 1.0 {
		t.Errorf("after window bounce = %v, want 1", got)
	}
	if got := tr.Bounce(0.4); got != 1.0 {
		t.Errorf("before first click bounce = %v, want 1", got)
	}
}

func TestPinnedPositionHoldsRawClickPoint(t *testing.T) {
	// Raw path slides right; the click at 1.0 is recorded at (0.8, 0.5).
	samples := []Sample{{0, 0.0, 0.5}, {1, 0.4, 0.5}, {2, 0.8, 0.5}}
	tr := New(samples, []float32{1.0}, nil)
	tr.clickPoints[0] = [2]float32{0.8, 0.5}
	x, y, ok := tr.PinnedAt(1.05)
	if !ok || !near(x, 0.8, 1e-4) || !near(y, 0.5, 1e-4) {
		t.Errorf("pinned = (%v,%v), want click point", x, y)
	}
}

func TestAutoHideDisabledAlwaysFullOpacity(t *testing.T) {
	tr := New([]Sample{{0, 0.1, 0.1}, {1, 0.1, 0.1}, {10, 0.1, 0.1}}, nil, nil)
	if got := tr.OpacityAt(5, false); got != 1 {
		t.Errorf("opacity = %v, want 1", got)
	}
	if got := tr.OpacityAt(5, true); got != 0 {
		t.Errorf("idle auto-hide should have faded to 0, got %v", got)
	}
	if got := tr.OpacityAt(0.5, true); got != 1 {
		t.Errorf("recent movement should stay visible, got %v", got)
	}
}

func TestLoadPreservesVisibilityAndIgnoresHiddenClicksAndNullType(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "t.cursor.json")
	const js = `{"samples":[
		{"timeMs":0,"cx":0.1,"cy":0.2,"visible":true,"cursorType":"arrow"},
		{"timeMs":100,"cx":0.2,"cy":0.3,"visible":true,"cursorType":"pointer"},
		{"timeMs":200,"cx":0.3,"cy":0.4,"visible":false,"interactionType":"click"},
		{"timeMs":300,"cx":0.4,"cy":0.5,"visible":true,"interactionType":"click","cursorType":null}
	]}`
	if err := os.WriteFile(path, []byte(js), 0o644); err != nil {
		t.Fatal(err)
	}
	tr, err := Load(path, 0, 1)
	if err != nil {
		t.Fatal(err)
	}
	if tr.SampleCount() != 4 {
		t.Fatalf("samples = %d", tr.SampleCount())
	}
	if !tr.VisibleAt(0.15) || tr.VisibleAt(0.25) || !tr.VisibleAt(0.35) {
		t.Error("visibility transitions wrong")
	}
	clicks := tr.ClicksBetween(-1, 1)
	if len(clicks) != 1 || !near(clicks[0], 0.3, 1e-5) {
		t.Errorf("hidden click must be ignored, got %v", clicks)
	}
	if typ, ok := tr.TypeAt(0.15); !ok || typ != "pointer" {
		t.Errorf("type at 0.15 = %q, want pointer", typ)
	}
	if typ, ok := tr.TypeAt(0.25); !ok || typ != "arrow" {
		t.Errorf("absence/null cursorType must reset to arrow, got %q", typ)
	}
}

func TestTurnedTrackMirrorsPositionsAndKeepsTimes(t *testing.T) {
	tr := New([]Sample{{0, 0.2, 0.3}, {1, 0.7, 0.8}}, []float32{0.5}, []TypeChange{{0, "arrow"}})
	turned := tr.Turned()
	x, y, _ := turned.At(0)
	if !near(x, 0.8, 1e-6) || !near(y, 0.7, 1e-6) {
		t.Errorf("turned = (%v,%v), want (0.8,0.7)", x, y)
	}
	if len(turned.ClicksBetween(0, 1)) != 1 {
		t.Error("clicks must be unchanged")
	}
}

func TestSmoothedPassthroughOnZeroFactor(t *testing.T) {
	tr := New([]Sample{{0, 0.1, 0.1}, {1, 0.9, 0.9}}, nil, nil)
	got := tr.Smoothed(0)
	if got == tr {
		return
	}
	x, y, _ := got.At(0)
	if x != 0.1 || y != 0.1 {
		t.Errorf("zero factor changed samples")
	}
}

func TestFollowViewStaysInsideDeadZoneAndCache(t *testing.T) {
	// Pointer barely moves near the centre: the view must not react.
	tr := New([]Sample{{0, 0.5, 0.5}, {0.5, 0.52, 0.5}, {1, 0.51, 0.5}}, nil, nil)
	v1x, v1y, ok := tr.FollowInView(0, 0.4, 1, 2, WholeFrame)
	if !ok || !near(v1x, v1y, 1e-4) {
		t.Errorf("view moved inside dead zone: (%v,%v)", v1x, v1y)
	}
	// Exact function of time, even after caching.
	againX, againY, _ := tr.FollowInView(0, 0.4, 1, 2, WholeFrame)
	if againX != v1x || againY != v1y {
		t.Error("cached follow view differs")
	}
	if _, _, ok := tr.FollowInView(0, 0.5, 1, 2, WholeFrame); !ok {
		t.Error("fresh replay failed")
	}
}

func TestCursorTypeHoldsUntilNextTransition(t *testing.T) {
	tr := New(nil, nil, []TypeChange{{1, "text"}, {3, "pointer"}})
	if _, ok := tr.TypeAt(0.5); ok {
		t.Error("no type before first transition")
	}
	if typ, _ := tr.TypeAt(2); typ != "text" {
		t.Errorf("type = %q, want text", typ)
	}
	if typ, _ := tr.TypeAt(5); typ != "pointer" {
		t.Errorf("type = %q, want pointer", typ)
	}
}
