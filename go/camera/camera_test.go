package camera

import (
	"math"
	"testing"

	"windowrec.local/compositor/cursor"
)

var box = [2]float32{1536, 864}

func near(a, b, tol float32) bool { return float32(math.Abs(float64(a-b))) < tol }

func poseAt(orbit [2]float32, zoom float32) CameraPose {
	r := reach(zoom)
	return CameraPose{
		Weight: 1,
		Aim:    [2]float32{clamp32(orbit[0], 0.5-r, 0.5+r), clamp32(orbit[1], 0.5-r, 0.5+r)},
		Orbit:  orbit,
		Zoom:   zoom,
	}
}

func viewAt(orbit [2]float32, zoom float32) (View, [2]float32) {
	bx := [2]float32{box[0] * zoom, box[1] * zoom}
	return NewView(bx, poseAt(orbit, zoom)), bx
}

func TestZeroWeightIsFlatLayout(t *testing.T) {
	for _, zoom := range []float32{1, 1.8, 5} {
		for _, press := range []float32{0, -1, 0.4} {
			bx := [2]float32{box[0] * zoom, box[1] * zoom}
			v := NewView(bx, CameraPose{Weight: 0, Aim: [2]float32{0.5, 0.5}, Orbit: [2]float32{0.5, 0.5}, Zoom: zoom, Press: press})
			q := v.Quad(bx)
			for i, c := range q.Corners {
				e := corners(bx[0], bx[1])[i]
				if !near(c[0], e[0], 0.05) || !near(c[1], e[1], 0.05) {
					t.Errorf("corner %d = %v, want %v", i, c, e)
				}
			}
			if !near(q.Scale, 1, 1e-4) || q.Rot != ([3]float32{}) {
				t.Errorf("flat quad scale=%v rot=%v", q.Scale, q.Rot)
			}
		}
	}
}

func TestOrbitFollowsPointerSide(t *testing.T) {
	height := func(q interface{}) float32 { return 0 }
	_ = height
	for _, zoom := range []float32{1, 1.8, 3.5} {
		right, bx := viewAt([2]float32{0.9, 0.5}, zoom)
		left, _ := viewAt([2]float32{0.1, 0.5}, zoom)
		top, _ := viewAt([2]float32{0.5, 0.1}, zoom)
		bottom, _ := viewAt([2]float32{0.5, 0.9}, zoom)
		mid, _ := viewAt([2]float32{0.5, 0.5}, zoom)
		qr, ql := right.Quad(bx), left.Quad(bx)
		qt, qb := top.Quad(bx), bottom.Quad(bx)
		h := func(q [4][2]float32, a, b int) float32 { return abs32(q[b][1] - q[a][1]) }
		w := func(q [4][2]float32, a, b int) float32 { return abs32(q[b][0] - q[a][0]) }
		if !(h(qr.Corners, 1, 2) > 1.1*h(qr.Corners, 0, 3)) {
			t.Errorf("zoom %v: right side not closer", zoom)
		}
		if !(h(ql.Corners, 0, 3) > 1.1*h(ql.Corners, 1, 2)) {
			t.Errorf("zoom %v: left side not closer", zoom)
		}
		if !(w(qt.Corners, 0, 1) > 1.05*w(qt.Corners, 3, 2)) {
			t.Errorf("zoom %v: top not wider", zoom)
		}
		if !(w(qb.Corners, 3, 2) > 1.03*w(qb.Corners, 0, 1)) {
			t.Errorf("zoom %v: bottom not wider", zoom)
		}
		azR := right.AnglesDeg()[0]
		azL := left.AnglesDeg()[0]
		azM := mid.AnglesDeg()[0]
		elM := mid.AnglesDeg()[1]
		elT, elB := top.AnglesDeg()[1], bottom.AnglesDeg()[1]
		if !near(azR, 0.8*AzimuthDeg, 1e-3) || !near(azL, -0.8*AzimuthDeg, 1e-3) {
			t.Errorf("azimuths: right %v left %v", azR, azL)
		}
		if !near(azM, 0, 1e-4) || !near(elM, ElevationDeg[0], 1e-3) {
			t.Errorf("mid angles az=%v el=%v", azM, elM)
		}
		if !(elT > elM+9 && elB < elM-9) {
			t.Errorf("elevations top=%v mid=%v bottom=%v", elT, elM, elB)
		}
		if !(right.Eye[0] > 0 && left.Eye[0] < 0 && top.Eye[1] < bottom.Eye[1]) {
			t.Error("eye not on the pointer's side")
		}
	}
}

func TestCameraFramesZoomWindowLikeFlatZoom(t *testing.T) {
	hw, hh := box[0]*0.5, box[1]*0.5
	for _, zoom := range []float32{2, 2.2, 3.5, 5} {
		bx := [2]float32{box[0] * zoom, box[1] * zoom}
		window := func(p [2]float32) [4]float32 {
			v := NewView(bx, CameraPose{Weight: 1, Aim: p, Orbit: p, Zoom: zoom})
			aim := [2]float32{(p[0] - 0.5) * bx[0], (p[1] - 0.5) * bx[1]}
			cs := corners(box[0], box[1])
			var proj [4][2]float32
			for i, c := range cs {
				px, py, _ := v.Project([3]float32{aim[0] + c[0], aim[1] + c[1], 0})
				proj[i] = [2]float32{px, py}
			}
			tl, tr, br, bl := proj[0], proj[1], proj[2], proj[3]
			return [4]float32{min32(tl[0], bl[0]), max32(tr[0], br[0]), min32(tl[1], tr[1]), max32(bl[1], br[1])}
		}
		r := reach(zoom)
		c := window([2]float32{0.5, 0.5})
		if !near(c[0]+c[1], 0, 1.0) || !near(c[2]+c[3], 0, 1.0) {
			t.Errorf("zoom %v centre window = %v", zoom, c)
		}
		lo := window([2]float32{0.5 - r, 0.5 - r})
		if !near(lo[0], -hw, 1.0) || !near(lo[2], -hh, 1.0) {
			t.Errorf("zoom %v top-left window = %v", zoom, lo)
		}
		hi := window([2]float32{0.5 + r, 0.5 + r})
		if !near(hi[1], hw, 1.0) || !near(hi[3], hh, 1.0) {
			t.Errorf("zoom %v bottom-right window = %v", zoom, hi)
		}
	}
}

func TestAtZoom1WholeScreenStaysInBox(t *testing.T) {
	for _, bx := range [][2]float32{box, {864, 1536}, {1000, 1000}, {2560, 1080}} {
		tightest := float32(math.MaxFloat32)
		for _, k := range []int{1, 4, 7, 10} {
			weight := float32(k) / 10
			for i := 0; i <= 12; i++ {
				for j := 0; j <= 12; j++ {
					o := [2]float32{
						0.5 + (float32(i)/12-0.5)*weight,
						0.5 + (float32(j)/12-0.5)*weight,
					}
					p := CameraPose{Weight: weight, Aim: [2]float32{0.5, 0.5}, Orbit: o, Zoom: 1}
					q := NewView(bx, p).Quad(bx)
					mx, my := q.HalfExtentsPx()
					if !(mx <= bx[0]*0.5+0.5 && my <= bx[1]*0.5+0.5) {
						t.Errorf("%v weight %v %v: extents %v %v exceed box", bx, weight, o, mx, my)
					}
					tightest = min32(tightest, min32(bx[0]*0.5-mx, bx[1]*0.5-my))
				}
			}
		}
		if !(tightest < 0.01*min32(bx[0], bx[1])) {
			t.Errorf("%v: never came near the box edge (tightest %v)", bx, tightest)
		}
	}
	mx, my := NewView(box, Rest).Quad(box).HalfExtentsPx()
	if !(mx > 0.8*box[0]*0.5 && my > 0.8*box[1]*0.5) {
		t.Errorf("rest extents %v %v too small", mx, my)
	}
}

func trackOf(at func(t float32) (float32, float32)) *cursor.CursorTrack {
	var samples []cursor.Sample
	for i := 0; i <= 1800; i++ {
		t := float32(i) / 30
		x, y := at(t)
		samples = append(samples, cursor.Sample{T: t, X: x, Y: y})
	}
	return cursor.New(samples, nil, nil)
}

func whole(track *cursor.CursorTrack) *CameraFrame {
	return &CameraFrame{Track: track, Crop: [4]float32{0, 0, 1, 1}, Window: [2]float32{0, 100}}
}

func TestJumpSettlesInAboutASecond(t *testing.T) {
	tr := trackOf(func(t float32) (float32, float32) {
		if t < 4.0 {
			return 0.3, 0.6
		}
		return 0.8, 0.2
	})
	f := whole(tr)
	at := func(t float32) Follow { return FollowAt(f, t, 2.0) }
	if !near(at(3.5).Orbit[0], 0.3, 1e-4) {
		t.Errorf("before jump orbit = %v", at(3.5).Orbit[0])
	}
	if !(at(3.9).Orbit[0] > 0.31) {
		t.Errorf("lookahead must start the camera before the jump, got %v", at(3.9).Orbit[0])
	}
	progress := func(t float32) float32 { return (at(t).Orbit[0] - 0.3) / 0.5 }
	var last float32
	var settled = float32(-1)
	for i := 0; i <= 300; i++ {
		tt := 3.5 + float32(i)/100
		p := progress(tt)
		if !(p >= last-1e-5 && p <= 1.0+1e-4) {
			t.Fatalf("t %v: progress %v after %v", tt, p, last)
		}
		if settled < 0 && p >= 0.95 {
			settled = tt - 4.0
		}
		last = p
	}
	if settled < 0 {
		t.Fatal("never settled")
	}
	if !(settled >= 0.6 && settled <= 1.0) {
		t.Errorf("95%% of jump settled %.2f s after it", settled)
	}
	posed := at(8.0)
	if !near(posed.Aim[0], 0.75, 1e-3) || !near(posed.Aim[1], 0.25, 1e-3) {
		t.Errorf("aim = %v", posed.Aim)
	}
	if !near(posed.Orbit[0], 0.8, 1e-3) {
		t.Errorf("orbit = %v", posed.Orbit)
	}
}

func TestFollowIsPureFunctionOfTimeAndSmooth(t *testing.T) {
	tr := trackOf(func(t float32) (float32, float32) {
		return 0.5 + 0.4*sin32(t*1.3), 0.5 + 0.3*cos32(t*0.7)
	})
	f := whole(tr)
	at := func(i int) Follow { return FollowAt(f, 1.0+float32(i)/60, 2.0) }
	forward := make([]Follow, 600)
	for i := range forward {
		forward[i] = at(i)
	}
	for i := 599; i >= 0; i -= 7 {
		if at(i) != forward[i] {
			t.Fatalf("frame %d not pure: %+v vs %+v", i, at(i), forward[i])
		}
	}
	if MathAbsTest(at(5).Aim[0]) > 1 || MathAbsTest(at(5).Orbit[1]) > 1 {
		t.Fatal("follow outside 0..1")
	}
}

func TestFixedClampsAimToReach(t *testing.T) {
	f := Fixed([2]float32{1.0, 0.0}, 2.0)
	if !near(f.Orbit[0], 1, 1e-6) || !near(f.Orbit[1], 0, 1e-6) {
		t.Errorf("orbit = %v", f.Orbit)
	}
	if !near(f.Aim[0], 0.75, 1e-6) || !near(f.Aim[1], 0.25, 1e-6) {
		t.Errorf("aim = %v", f.Aim)
	}
}

func MathAbsTest(v float32) float32 { return abs32(v) }
