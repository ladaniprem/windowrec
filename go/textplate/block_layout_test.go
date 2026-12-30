package textplate

import (
	"math"
	"testing"
)

func TestBlockLayoutCentersAndSizesPlate(t *testing.T) {
	frame, plate := BlockLayout(1536, 238, 500, 56, 2, "center", true, 48)
	above := 238.0 - (frame.Origin[1] + frame.Size[1])
	below := frame.Origin[1]
	if math.Abs(float64(above-below)) > 1.5 {
		t.Errorf("frame off-centre: above %v below %v", above, below)
	}
	// Plate = text block + 0.2em/0.1em (font 48 => padX 9.6, padY 4.8).
	if math.Abs(float64(plate.Size[0]-(500+2*9.6))) >= 0.01 {
		t.Errorf("plate width = %v want %v", plate.Size[0], 500+2*9.6)
	}
	if math.Abs(float64(plate.Size[1]-(56+2*4.8))) >= 0.01 {
		t.Errorf("plate height = %v want %v", plate.Size[1], 56+2*4.8)
	}
	if math.Abs(float64(plate.Origin[0]-(1536-plate.Size[0])*0.5)) >= 0.01 {
		t.Errorf("plate x = %v want %v", plate.Origin[0], (1536-plate.Size[0])*0.5)
	}
}

func TestBlockLayoutClampsPlateAndPinsAnchors(t *testing.T) {
	for _, align := range []uint8{0, 1, 2} {
		_, plate := BlockLayout(200, 60, 400, 200, align, "center", true, 48)
		if plate.Origin[0] < 0 || plate.Origin[1] < 0 {
			t.Errorf("align %d: plate origin outside: %v", align, plate.Origin)
		}
		if plate.Origin[0]+plate.Size[0] > 200.01 || plate.Origin[1]+plate.Size[1] > 60.01 {
			t.Errorf("align %d: plate outside: %+v", align, plate)
		}
	}

	edges := func(valign string, textH float32) (bottom, top float32) {
		frame, _ := BlockLayout(1536, 238, 500, textH, 2, valign, true, 48)
		return frame.Origin[1], frame.Origin[1] + frame.Size[1]
	}
	// Bottom anchor keeps bottom edge constant across one/three lines.
	b1, _ := edges("bottom", 56)
	b3, _ := edges("bottom", 168)
	if math.Abs(float64(b1-b3)) >= 0.01 {
		t.Errorf("bottom anchor moved: %v -> %v", b1, b3)
	}
	// Top anchor keeps top edge constant.
	_, t1 := edges("top", 56)
	_, t3 := edges("top", 168)
	if math.Abs(float64(t1-t3)) >= 0.01 {
		t.Errorf("top anchor moved: %v -> %v", t1, t3)
	}
	// Center moves both edges.
	cb1, ct1 := edges("center", 56)
	cb3, ct3 := edges("center", 168)
	if math.Abs(float64(cb1-cb3)) <= 1 || math.Abs(float64(ct1-ct3)) <= 1 {
		t.Errorf("centre should move both edges: %v/%v vs %v/%v", cb1, ct1, cb3, ct3)
	}
}

func TestCTAlignment(t *testing.T) {
	if CTAlignment("left") != 0 || CTAlignment("right") != 1 || CTAlignment("center") != 2 || CTAlignment("other") != 2 {
		t.Error("CTAlignment mapping wrong")
	}
}
