package cursorsdf

import (
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestHalfFloatsEncodeUsualValues(t *testing.T) {
	cases := []struct {
		v    float32
		bits uint16
	}{
		{0.0, 0x0000}, {1.0, 0x3c00}, {-2.0, 0xc000}, {0.5, 0x3800}, {-0.25, 0xb400},
	}
	for _, c := range cases {
		if got := f16Bits(c.v); got != c.bits {
			t.Errorf("f16Bits(%v) = %#04x, want %#04x", c.v, got, c.bits)
		}
	}
	if got := f16Bits(0.1); got != 0x2e66 {
		t.Errorf("f16Bits(0.1) = %#04x, want 0x2e66", got)
	}
	if got := f16Bits(1e9); got != 0x7c00 {
		t.Errorf("f16Bits(1e9) = %#04x, want 0x7c00", got)
	}
}

func TestDistanceTransformIsExact(t *testing.T) {
	w, h := 23, 17
	seed := make([]bool, w*h)
	for i := range seed {
		seed[i] = (i*7919+13)%29 == 0
	}
	got := squaredEDT(seed, w, h)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			best := math.Inf(1)
			for sy := 0; sy < h; sy++ {
				for sx := 0; sx < w; sx++ {
					if seed[sy*w+sx] {
						dx, dy := float64(x-sx), float64(y-sy)
						if d := dx*dx + dy*dy; d < best {
							best = d
						}
					}
				}
			}
			if got[y*w+x] != best {
				t.Errorf("(%d,%d) = %v, want %v", x, y, got[y*w+x], best)
			}
		}
	}
	empty := squaredEDT(make([]bool, 6), 3, 2)
	for _, d := range empty {
		if !math.IsInf(d, 1) {
			t.Errorf("empty seed distance = %v, want +Inf", d)
		}
	}
}

func TestShapeTouchingSpriteEdgeIsClosedByIt(t *testing.T) {
	rgba := make([]byte, 6*5*4)
	for i := range rgba {
		rgba[i] = 255
	}
	sdf := FromRGBA(rgba, 6, 5)
	for _, d := range sdf.Texels {
		if d >= 0 {
			t.Fatalf("fully opaque sprite must be all negative, got %v", d)
		}
	}
	corner := sdf.Texels[0] * 6.0 * 4.0
	if !(corner >= -3.0 && corner < -0.5) {
		t.Errorf("corner depth = %v fine texels", corner)
	}
	if sdf.Shape.Top != 0 {
		t.Errorf("top = %v, want 0", sdf.Shape.Top)
	}
	if sdf.Shape.Size != [2]float32{1, 5.0 / 6.0} {
		t.Errorf("size = %v", sdf.Shape.Size)
	}
	if got, want := float32(Upsample)/float32(maxU32(sdf.Width, sdf.Height)), float32(1.0/6.0); math.Abs(float64(got-want)) > 1e-6 {
		t.Errorf("fine texel = %v, want %v", got, want)
	}
}

func TestDiscGetsItsExactDistanceNearEdge(t *testing.T) {
	const cx, cy, r float32 = 21.3, 18.6, 12.4
	w, h := uint32(44), uint32(38)
	rgba := make([]byte, w*h*4)
	const sub = 16
	for y := uint32(0); y < h; y++ {
		for x := uint32(0); x < w; x++ {
			n := 0
			for k := uint32(0); k < sub*sub; k++ {
				sx := float32(k%sub)/sub + 1.0/32.0
				sy := float32(k/sub)/sub + 1.0/32.0
				dx, dy := float32(x)+sx-cx, float32(y)+sy-cy
				if dx*dx+dy*dy < r*r {
					n++
				}
			}
			rgba[(y*w+x)*4+3] = uint8(math.Round(float64(float32(n) / float32(sub*sub) * 255)))
		}
	}
	sdf := FromRGBA(rgba, w, h)
	if sdf.Width != w*4 || sdf.Height != h*4 {
		t.Fatalf("size = %dx%d", sdf.Width, sdf.Height)
	}
	long := float32(maxU32(w, h))
	var worst, worstFar float32
	for fy := uint32(0); fy < sdf.Height; fy++ {
		for fx := uint32(0); fx < sdf.Width; fx++ {
			x := (float32(fx) + 0.5) / 4
			y := (float32(fy) + 0.5) / 4
			dx, dy := x-cx, y-cy
			want := float32(math.Hypot(float64(dx), float64(dy))) - r
			got := sdf.Texels[fy*sdf.Width+fx] * long
			diff := float32(math.Abs(float64(got - want)))
			if float32(math.Abs(float64(want))) <= 3 {
				if diff > worst {
					worst = diff
				}
			} else if diff > worstFar {
				worstFar = diff
			}
			if float32(math.Abs(float64(want))) > 0.5 && (got < 0) != (want < 0) {
				t.Errorf("wrong sign at (%v,%v): %v vs %v", x, y, got, want)
			}
		}
	}
	if worst >= 0.5 {
		t.Errorf("worst near edge = %v texels", worst)
	}
	if worstFar >= 1.0 {
		t.Errorf("worst far from edge = %v texels", worstFar)
	}
	fx, fy := sdf.Width/3, sdf.Height/2
	uv := [2]float32{(float32(fx) + 0.5) / float32(sdf.Width), (float32(fy) + 0.5) / float32(sdf.Height)}
	if math.Abs(float64(sdf.Sample(uv)-sdf.Texels[fy*sdf.Width+fx])) >= 1e-6 {
		t.Error("sample at texel centre must return that texel")
	}
}

func TestShippedArrowLoads(t *testing.T) {
	path := filepath.Join("..", "..", "public", "cursors", "default", "arrow.png")
	if _, err := os.Stat(path); err != nil {
		t.Skip("public cursor sprites not present")
	}
	sdf, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if sdf.Width != 83*4 || sdf.Height != 139*4 {
		t.Fatalf("size = %dx%d, want %dx%d", sdf.Width, sdf.Height, 83*4, 139*4)
	}
	if sdf.Shape.Size != [2]float32{83.0 / 139.0, 1.0} {
		t.Errorf("size shape = %v", sdf.Shape.Size)
	}
	if sdf.Shape.Top >= 0.02 {
		t.Errorf("silhouette top = %v", sdf.Shape.Top)
	}
	if sdf.Sample([2]float32{0.1205, 0.0881}) >= 0 {
		t.Error("hotspot must be inside the silhouette")
	}
	if sdf.Sample([2]float32{0.9, 0.1}) <= 0 {
		t.Error("corner must be outside the silhouette")
	}
	if len(sdf.F16Bytes()) != len(sdf.Texels)*2 {
		t.Error("f16 byte length mismatch")
	}
}
