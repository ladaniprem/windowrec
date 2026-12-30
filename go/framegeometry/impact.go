package framegeometry

import "math"

// CursorImpactCB builds the click-impact LayerCB (mode 16) centered on the
// placement's plane point. ok=false for an upright placement: the modelled
// cursor always has a plane.
func CursorImpactCB(placement CursorPlacement, halfPx float32, impact Impact, alpha float32) (LayerCB, bool) {
	if !placement.Tilted {
		return LayerCB{}, false
	}
	quad := placement.Quad
	hx := halfPx / placement.ScreenPx[0]
	hy := halfPx / placement.ScreenPx[1]
	x0 := placement.PlanePt[0] - hx
	y0 := placement.PlanePt[1] - hy
	planeCorners := [4][2]float32{
		{x0, y0},
		{x0 + 2*hx, y0},
		{x0 + 2*hx, y0 + 2*hy},
		{x0, y0 + 2*hy},
	}
	var corners [4][2]float32
	minX, maxX := float32(math.MaxFloat32), float32(-math.MaxFloat32)
	minY, maxY := float32(math.MaxFloat32), float32(-math.MaxFloat32)
	for i, c := range planeCorners {
		px, py := quad.PointPx(c[0], c[1])
		x, y := placement.CenterPx[0]+px, placement.CenterPx[1]+py
		corners[i] = [2]float32{x, y}
		minX = float32(math.Min(float64(minX), float64(x)))
		maxX = float32(math.Max(float64(maxX), float64(x)))
		minY = float32(math.Min(float64(minY), float64(y)))
		maxY = float32(math.Max(float64(maxY), float64(y)))
	}
	bw := float32(math.Max(float64(maxX-minX), 1))
	bh := float32(math.Max(float64(maxY-minY), 1))
	rw, rh := placement.RenderPx[0], placement.RenderPx[1]
	local := func(c [2]float32) [2]float32 { return [2]float32{c[0] - minX, c[1] - minY} }
	tl := local(corners[0])
	tr := local(corners[1])
	br := local(corners[2])
	bl := local(corners[3])
	return LayerCB{
		Dst:      [4]float32{minX / rw, minY / rh, bw / rw, bh / rh},
		Src:      [4]float32{impact.RingR, impact.RingW, impact.RingA, impact.HaloA},
		QuadPx:   [2]float32{bw, bh},
		RadiusPx: 2 / float32(math.Min(float64(bw), float64(bh))),
		Mode:     16,
		Color:    [4]float32{1, 1, 1, alpha},
		Fx:       [4]float32{tl[0], tl[1], tr[0], tr[1]},
		SrcPrev:  [4]float32{br[0], br[1], bl[0], bl[1]},
		DstPrev:  [4]float32{x0, y0, 2 * hx, 2 * hy},
		Mb:       [4]float32{quad.WarpFlag(), impact.SpotR, impact.SpotA, 0},
	}, true
}
