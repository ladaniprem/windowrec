package framegeometry

import (
	"math"
	"testing"

	"windowrec.local/compositor/cursor"
	"windowrec.local/compositor/regions"
)

func TestLayerCBNeedsModels(t *testing.T) {
	for mode := 0; mode <= 20; mode++ {
		cb := LayerCB{Mode: float32(mode)}
		want := (mode >= 15 && mode <= 17) || mode == 19
		if cb.NeedsModels() != want {
			t.Errorf("mode %d needs models = %v, want %v", mode, cb.NeedsModels(), want)
		}
	}
	cb := CachedPremulBlit([4]float32{0, 0, 1, 1}, [4]float32{0, 0, 1, 1}, 0.5)
	if cb.Mode != 20 || cb.Src != ([4]float32{0, 0, 1, 1}) || cb.Color[3] != 0.5 {
		t.Errorf("cached premul cb = %+v", cb)
	}
	if CursorSculptGroup(0) != 0 || CursorSculptGroup(2) != 1 || CursorSculptGroup(3) != 2 || CursorSculptGroup(7) != 3 || CursorSculptGroup(11) != 4 {
		t.Error("sculpt groups wrong")
	}
}

func TestCursorSpriteDstHotspotAndUprightCB(t *testing.T) {
	dst := CursorSpriteDst([2]float32{0.5, 0.5}, 0.2, 0.4, [2]float32{0.25, 0.5})
	if !close4(dst, [4]float32{0.45, 0.3, 0.2, 0.4}) {
		t.Errorf("sprite dst = %v", dst)
	}
	clip := [4]float32{0, 0, 0.5, 0.5}
	cb := CursorSpriteCB(UprightPlacement([2]float32{0.5, 0.5}), [2]float32{200, 400}, [2]float32{0.25, 0.5}, 0.8, clip, [2]float32{1000, 1000})
	if cb.Mode != 7 || !close4(cb.Dst, [4]float32{0.45, 0.3, 0.2, 0.4}) || cb.Fx != clip || cb.Color[3] != 0.8 {
		t.Errorf("upright cb = %+v", cb)
	}
	// Upright placement has its own centre; Lerp interpolates linearly.
	mix := UprightPlacement([2]float32{0, 0}).Lerp(UprightPlacement([2]float32{1, 1}), 0.25)
	if mix.UprightCenter() != ([2]float32{0.25, 0.25}) {
		t.Errorf("upright lerp = %v", mix.UprightCenter())
	}
}

func TestTiltedCursorCBAndLerp(t *testing.T) {
	quad := regions.TiltedQuad{
		Corners: [4][2]float32{{-50, -50}, {50, -50}, {50, 50}, {-50, 50}},
		Scale:   1,
		Rot:     [3]float32{10, -5, 0},
	}
	p := CursorPlacement{
		Tilted:   true,
		PlanePt:  [2]float32{0.5, 0.5},
		Quad:     quad,
		CenterPx: [2]float32{500, 500},
		ScreenPx: [2]float32{100, 100},
		RenderPx: [2]float32{1000, 1000},
	}
	c := p.UprightCenter()
	if math.Abs(float64(c[0]-0.5)) > 1e-5 || math.Abs(float64(c[1]-0.5)) > 1e-5 {
		t.Errorf("tilted upright centre = %v", c)
	}
	cb := CursorSpriteCB(p, [2]float32{10, 10}, [2]float32{0, 0}, 1, [4]float32{0, 0, 1, 1}, [2]float32{1000, 1000})
	if cb.Mode != 13 || math.Abs(float64(cb.Dst[0]-0.5)) > 1e-5 || math.Abs(float64(cb.Dst[1]-0.5)) > 1e-5 || math.Abs(float64(cb.Dst[2]-0.01)) > 1e-5 || math.Abs(float64(cb.Dst[3]-0.01)) > 1e-5 {
		t.Errorf("tilted cb = %+v", cb)
	}
	if cb.Fx != ([4]float32{0, 0, 10, 0}) || cb.SrcPrev != ([4]float32{10, 10, 0, 10}) || cb.DstPrev != ([4]float32{0, 0, 1, 1}) || cb.Mb[0] != 0 {
		t.Errorf("tilted corners/clip = %+v", cb)
	}
	// Bilinear warp flag follows quad.Projective.
	quad.Projective = true
	p2 := p
	p2.Quad = quad
	if CursorSpriteCB(p2, [2]float32{10, 10}, [2]float32{0, 0}, 1, [4]float32{0, 0, 1, 1}, [2]float32{1000, 1000}).Mb[0] != 1 {
		t.Error("projective quad must set warp flag")
	}
	p3 := p
	p3.PlanePt = [2]float32{0.75, 0.75}
	mix := p.Lerp(p3, 0.5)
	if mix.PlanePt != ([2]float32{0.625, 0.625}) || mix.Rot() != ([3]float32{10, -5, 0}) {
		t.Errorf("tilted lerp = %+v", mix)
	}
}

func (p CursorPlacement) Rot() [3]float32 { return p.Quad.Rot } // test helper

func TestImpactAtRingAndWindow(t *testing.T) {
	if _, ok := ImpactAt(ImpactDelayS-0.01, 1); ok {
		t.Error("before contact must have no impact")
	}
	if _, ok := ImpactAt(ImpactDelayS+ImpactS, 1); ok {
		t.Error("after duration must have no impact")
	}
	early, ok := ImpactAt(ImpactDelayS+0.01, 1)
	if !ok {
		t.Fatal("early impact missing")
	}
	late, _ := ImpactAt(ImpactDelayS+0.3, 1)
	if !(late.RingR > early.RingR) || !(late.RingA < early.RingA) {
		t.Errorf("ring must grow and fade: early=%+v late=%+v", early, late)
	}
	if early.SpotR != 0.3 || late.SpotA > early.SpotA {
		t.Errorf("spot must shrink in opacity: early=%+v late=%+v", early, late)
	}
	if _, ok := ImpactAt(ImpactDelayS+0.05, 0); !ok {
		t.Error("none bounce still returns an impact shape with zero alpha")
	}
	zero, _ := ImpactAt(ImpactDelayS+0.05, 0)
	if zero.RingA != 0 || zero.SpotA != 0 {
		t.Errorf("strength 0 must be invisible: %+v", zero)
	}
}

func TestCursorPoseClickContactAndRest(t *testing.T) {
	track := cursor.New(
		[]cursor.Sample{{T: 0, X: 0.2, Y: 0.5}, {T: 1, X: 0.8, Y: 0.5}},
		[]float32{0.5},
		nil,
	)
	rest := CursorPoseAt(track, 0.1, 1, 1)
	if math.Abs(float64(rest.Clearance-ModelHover)) > 1e-5 {
		t.Errorf("rest clearance = %v want hover %v", rest.Clearance, ModelHover)
	}
	expectedPitch := float64(ModelPitchIdleDeg) * math.Pi / 180
	if math.Abs(float64(rest.Pitch)-expectedPitch) > 1e-5 {
		t.Errorf("rest pitch = %v want %v", rest.Pitch, expectedPitch)
	}
	noPoint := CursorPoseAt(track, 0.1, 1, 0)
	if noPoint.Pitch != 0 || noPoint.Yaw != 0 {
		t.Errorf("non-pointing cursor must not tilt: %+v", noPoint)
	}
	click := CursorPoseAt(track, 0.5, 1, 1)
	if math.Abs(float64(click.Clearance)) > 1e-5 {
		t.Errorf("click contact clearance = %v, want 0", click.Clearance)
	}
	wantDivePitch := float64(ModelPitchIdleDeg+ModelPitchDiveDeg) * math.Pi / 180
	if math.Abs(float64(click.Pitch)-wantDivePitch) > 1e-4 {
		t.Errorf("click pitch = %v want %v (idle+dive)", click.Pitch, wantDivePitch)
	}
	none := CursorPoseAt(track, 0.5, 0, 1)
	if math.Abs(float64(none.Clearance-ModelHover)) > 1e-5 {
		t.Errorf("bounce None must not move: clearance %v", none.Clearance)
	}
	wantNonePitch := float64(ModelPitchIdleDeg) * math.Pi / 180
	if math.Abs(float64(none.Pitch)-wantNonePitch) > 1e-5 {
		t.Errorf("bounce None pitch = %v want idle %v", none.Pitch, wantNonePitch)
	}
	// Lead-in: 0.1s before the click the cursor is lifted above hover.
	lead := CursorPoseAt(track, 0.4, 1, 1)
	if !(lead.Clearance > ModelHover) {
		t.Errorf("lead-in clearance = %v, want above hover", lead.Clearance)
	}
	if !(lead.Pitch < rest.Pitch) {
		t.Errorf("lifted cursor should pitch toward the target, got %v", lead.Pitch)
	}
}

func TestPointingFactorAndModelShapeHelpers(t *testing.T) {
	if PointingFactor([2]float32{0.5, 0.5}) != 0 {
		t.Error("centred hotspot points by 0")
	}
	if PointingFactor([2]float32{0.9, 0.9}) < 0.99 {
		t.Errorf("corner hotspot points fully, got %v", PointingFactor([2]float32{0.9, 0.9}))
	}
	shape := SpriteShape{Size: [2]float32{0.5, 1}, Hotspot: [2]float32{0, 0.2}, Top: 0.2, Thick: 0.19, MaxHeight: 0}
	lo, hi := shape.ModelBox()
	if lo != ([3]float32{0, -0.2, -0.19}) || hi != ([3]float32{0.5, 0.8, 0}) {
		t.Errorf("model box = %v %v", lo, hi)
	}
	if got, want := shape.ContactLift(0), float32(0.19-0); math.Abs(float64(got-want)) > 1e-6 {
		t.Errorf("contact lift level = %v want %v", got, want)
	}
}

func TestCursorTapWeightAndLruEvictions(t *testing.T) {
	var sum float32
	for k := uint32(0); k < 5; k++ {
		sum += CursorTapWeight(k, 5)
	}
	if math.Abs(float64(sum-1)) > 1e-5 {
		t.Errorf("tap weights sum = %v, want 1", sum)
	}
	if CursorTapWeight(0, 5) >= CursorTapWeight(4, 5) || CursorTapWeight(3, 1) != 1 {
		t.Error("tap weight ramp wrong")
	}
	entries := []LruEntry{
		{Key: "a", Bytes: 50, Tick: 1},
		{Key: "b", Bytes: 50, Tick: 5},
		{Key: "c", Bytes: 50, Tick: 3},
		{Key: "d", Bytes: 50, Tick: 2},
	}
	got := LruEvictions(entries, 100, 4)
	if len(got) != 2 || got[0] != "a" || got[1] != "d" {
		t.Errorf("evictions = %v, want [a d]", got)
	}
	if LruEvictions(entries, 1000, 4) != nil {
		t.Error("under budget must evict nothing")
	}
	if got := LruEvictions(entries, 50, 10); len(got) != 3 {
		t.Errorf("nothing protected must evict 3, got %v", got)
	}
	if got := LruEvictions(entries, 10, 10); len(got) != 4 {
		t.Errorf("active set over budget evicts all candidates, got %v", got)
	}
}
