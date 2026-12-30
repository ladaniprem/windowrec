package framegeometry

import "math"

// DeviceModelCacheKey is the exact key of a mode-17 device/shadow offscreen render,
// excluding dst and color alpha (handled at the blit).
type DeviceModelCacheKey struct {
	Bits [30]uint32
}

// DeviceModelCacheSpec prepares the offscreen cache spec for a mode-17 LayerCB.
func DeviceModelCacheSpec(cb LayerCB) (DeviceModelCacheKey, LayerCB, uint32, uint32, bool) {
	if cb.Mode <= 16.5 || cb.Mode >= 17.5 {
		return DeviceModelCacheKey{}, LayerCB{}, 0, 0, false
	}
	bw := uint32(maxF(float32(math.Round(float64(cb.QuadPx[0]))), 1))
	bh := uint32(maxF(float32(math.Round(float64(cb.QuadPx[1]))), 1))
	if bw > 8192 || bh > 8192 {
		return DeviceModelCacheKey{}, LayerCB{}, 0, 0, false
	}
	key := DeviceModelCacheKey{Bits: [30]uint32{
		f32bits(cb.Src[0]), f32bits(cb.Src[1]), f32bits(cb.Src[2]), f32bits(cb.Src[3]),
		bw, bh,
		f32bits(cb.RadiusPx), f32bits(cb.Mode),
		f32bits(cb.Color[0]), f32bits(cb.Color[1]), f32bits(cb.Color[2]),
		f32bits(cb.Fx[0]), f32bits(cb.Fx[1]), f32bits(cb.Fx[2]), f32bits(cb.Fx[3]),
		f32bits(cb.SrcPrev[0]), f32bits(cb.SrcPrev[1]), f32bits(cb.SrcPrev[2]), f32bits(cb.SrcPrev[3]),
		f32bits(cb.DstPrev[0]), f32bits(cb.DstPrev[1]), f32bits(cb.DstPrev[2]), f32bits(cb.DstPrev[3]),
		f32bits(cb.Mb[0]), f32bits(cb.Mb[1]), f32bits(cb.Mb[2]), f32bits(cb.Mb[3]),
		0, 0, 0,
	}}
	renderCB := cb
	renderCB.Dst = [4]float32{0, 0, 1, 1}
	renderCB.Color[3] = 1
	return key, renderCB, bw, bh, true
}

// CursorModelPoseKey is the cache key of a modelled cursor pose (sprite + pose bits).
type CursorModelPoseKey struct {
	SpritePath string
	Bits       [22]uint32
}

// CursorModelCacheSpec is the cache spec for a mode-15 modelled cursor render.
type CursorModelCacheSpec struct {
	PoseKey        CursorModelPoseKey
	ExactSrcXY     [2]uint32
	ExactQuadPx    [2]uint32
	Tip            [3]float32
	OriginPx       [2]float32
	HotspotInTexPx [2]float32
	SizePx         [2]float32
	CbDst          [4]float32
	BW             uint32
	BH             uint32
	NearEdge       bool
	Flat           bool
	RenderCB       LayerCB
}

func f32bits(v float32) uint32 { return math.Float32bits(v) }

func flatCursorHotspotPx(cb LayerCB, renderPx [2]float32) ([2]float32, bool) {
	denom := 1 - cb.SrcPrev[2]/maxF(cb.Src[2], 1e-3)
	if math.Abs(float64(denom)) < 1e-4 {
		return [2]float32{}, false
	}
	return [2]float32{
		cb.Dst[0]*renderPx[0] - cb.Src[0] + (cb.SrcPrev[0]+cb.Mb[2])/denom,
		cb.Dst[1]*renderPx[1] - cb.Src[1] + (cb.SrcPrev[1]+cb.Mb[3])/denom,
	}, true
}

func cursorPoseBits(cb LayerCB) [22]uint32 {
	return [22]uint32{
		f32bits(cb.Color[0]), f32bits(cb.Color[1]), f32bits(cb.Color[2]),
		f32bits(cb.Fx[0]), f32bits(cb.Fx[1]), f32bits(cb.Fx[2]), f32bits(cb.Fx[3]),
		f32bits(cb.Src[2]), f32bits(cb.Src[3]), f32bits(cb.SrcPrev[3]),
		f32bits(cb.Mb[0]), f32bits(cb.Mb[1]), f32bits(cb.Mb[2]), f32bits(cb.Mb[3]),
		f32bits(cb.RadiusPx),
		f32bits(cb.TrailA[0]), f32bits(cb.TrailA[1]), f32bits(cb.TrailA[2]), f32bits(cb.TrailA[3]),
		0, 0, 0,
	}
}

func cursorNearPlaneEdge(cb LayerCB, renderPx [2]float32) bool {
	const edgePadPx float32 = 4.0
	_ = renderPx
	bw := cb.QuadPx[0]
	bh := cb.QuadPx[1]
	flat := cb.Fx[0] == 0 && cb.Fx[1] == 0 && cb.Fx[2] == 0
	if flat {
		gminX := cb.Src[0] - cb.Mb[2]
		gmaxX := gminX + bw
		gminY := cb.Src[1] - cb.Mb[3]
		gmaxY := gminY + bh
		return gminX-edgePadPx <= -cb.Mb[0] ||
			gmaxX+edgePadPx >= cb.Mb[0] ||
			gminY-edgePadPx <= -cb.Mb[1] ||
			gmaxY+edgePadPx >= cb.Mb[1]
	}
	return math.Abs(float64(cb.SrcPrev[0]))+float64(bw)+float64(edgePadPx) >= float64(cb.Mb[0]) ||
		math.Abs(float64(cb.SrcPrev[1]))+float64(bh)+float64(edgePadPx) >= float64(cb.Mb[1])
}

// CursorModelCacheSpecFor prepares the cache spec for a mode-15 cursor LayerCB.
func CursorModelCacheSpecFor(cb LayerCB, spritePath string, renderPx [2]float32) (CursorModelCacheSpec, bool) {
	if cb.Mode <= 14.5 || cb.Mode >= 15.5 || math.Abs(float64(cb.Color[3]-1)) > 1e-3 {
		return CursorModelCacheSpec{}, false
	}
	bw := uint32(maxF(float32(math.Round(float64(cb.QuadPx[0]))), 1))
	bh := uint32(maxF(float32(math.Round(float64(cb.QuadPx[1]))), 1))
	if bw > 2048 || bh > 2048 {
		return CursorModelCacheSpec{}, false
	}
	flat := cb.Fx[0] == 0 && cb.Fx[1] == 0 && cb.Fx[2] == 0
	originPx := [2]float32{cb.Dst[0] * renderPx[0], cb.Dst[1] * renderPx[1]}
	hotspotPx, ok := flatCursorHotspotPx(cb, renderPx)
	if !ok {
		return CursorModelCacheSpec{}, false
	}
	hotspotInTex := [2]float32{hotspotPx[0] - originPx[0], hotspotPx[1] - originPx[1]}
	nearEdge := cursorNearPlaneEdge(cb, renderPx)
	poseKey := CursorModelPoseKey{SpritePath: spritePath, Bits: cursorPoseBits(cb)}
	renderCB := cb
	renderCB.Dst = [4]float32{0, 0, 1, 1}
	renderCB.DstPrev = [4]float32{0, 0, 1, 1}
	renderCB.Color[3] = 1
	return CursorModelCacheSpec{
		PoseKey:        poseKey,
		ExactSrcXY:     [2]uint32{f32bits(cb.Src[0]), f32bits(cb.Src[1])},
		ExactQuadPx:    [2]uint32{f32bits(cb.QuadPx[0]), f32bits(cb.QuadPx[1])},
		Tip:            [3]float32{cb.SrcPrev[0], cb.SrcPrev[1], cb.SrcPrev[2]},
		OriginPx:       originPx,
		HotspotInTexPx: hotspotInTex,
		SizePx:         [2]float32{float32(bw), float32(bh)},
		CbDst:          cb.Dst,
		BW:             bw,
		BH:             bh,
		NearEdge:       nearEdge,
		Flat:           flat,
		RenderCB:       renderCB,
	}, true
}

// MatchBlitDst returns the dst to blit another cached spec at, if it is compatible.
func (s *CursorModelCacheSpec) MatchBlitDst(other *CursorModelCacheSpec, renderPx [2]float32) ([4]float32, bool) {
	if s.PoseKey != other.PoseKey {
		return [4]float32{}, false
	}
	if f32bits(s.Tip[0]) == f32bits(other.Tip[0]) && f32bits(s.Tip[1]) == f32bits(other.Tip[1]) && f32bits(s.Tip[2]) == f32bits(other.Tip[2]) &&
		s.ExactSrcXY == other.ExactSrcXY && s.ExactQuadPx == other.ExactQuadPx {
		return other.CbDst, true
	}
	if s.Flat && !s.NearEdge && !other.NearEdge &&
		math.Abs(float64(other.Tip[0]-s.Tip[0])) <= 4 &&
		math.Abs(float64(other.Tip[1]-s.Tip[1])) <= 4 &&
		math.Abs(float64(other.Tip[2]-s.Tip[2])) < 0.01 {
		otherHotspot := [2]float32{
			other.OriginPx[0] + other.HotspotInTexPx[0],
			other.OriginPx[1] + other.HotspotInTexPx[1],
		}
		ox := otherHotspot[0] - s.HotspotInTexPx[0]
		oy := otherHotspot[1] - s.HotspotInTexPx[1]
		return [4]float32{
			ox / renderPx[0],
			oy / renderPx[1],
			s.SizePx[0] / renderPx[0],
			s.SizePx[1] / renderPx[1],
		}, true
	}
	return [4]float32{}, false
}

// TapBlitDst returns the dst for a motion-blur tap LayerCB, if compatible.
func (s *CursorModelCacheSpec) TapBlitDst(tapCB LayerCB, renderPx [2]float32) ([4]float32, bool) {
	if math.Abs(float64(tapCB.Color[3]-1)) > 1e-3 ||
		cursorPoseBits(tapCB) != s.PoseKey.Bits ||
		s.NearEdge || cursorNearPlaneEdge(tapCB, renderPx) {
		return [4]float32{}, false
	}
	if s.Flat &&
		math.Abs(float64(tapCB.SrcPrev[0]-s.Tip[0])) <= 4 &&
		math.Abs(float64(tapCB.SrcPrev[1]-s.Tip[1])) <= 4 &&
		math.Abs(float64(tapCB.SrcPrev[2]-s.Tip[2])) < 0.01 {
		if f32bits(s.Tip[0]) == f32bits(tapCB.SrcPrev[0]) &&
			f32bits(s.Tip[1]) == f32bits(tapCB.SrcPrev[1]) &&
			f32bits(s.Tip[2]) == f32bits(tapCB.SrcPrev[2]) &&
			s.ExactSrcXY == [2]uint32{f32bits(tapCB.Src[0]), f32bits(tapCB.Src[1])} &&
			s.ExactQuadPx == [2]uint32{f32bits(tapCB.QuadPx[0]), f32bits(tapCB.QuadPx[1])} {
			return tapCB.Dst, true
		}
		tapHotspot, ok := flatCursorHotspotPx(tapCB, renderPx)
		if !ok {
			return [4]float32{}, false
		}
		ox := tapHotspot[0] - s.HotspotInTexPx[0]
		oy := tapHotspot[1] - s.HotspotInTexPx[1]
		return [4]float32{
			ox / renderPx[0],
			oy / renderPx[1],
			s.SizePx[0] / renderPx[0],
			s.SizePx[1] / renderPx[1],
		}, true
	}
	if !s.Flat &&
		math.Abs(float64(tapCB.SrcPrev[0]-s.Tip[0])) <= 4 &&
		math.Abs(float64(tapCB.SrcPrev[1]-s.Tip[1])) <= 4 &&
		math.Abs(float64(tapCB.SrcPrev[2]-s.Tip[2])) < 0.01 &&
		math.Abs(float64(tapCB.QuadPx[0]-s.SizePx[0])) <= 4 &&
		math.Abs(float64(tapCB.QuadPx[1]-s.SizePx[1])) <= 4 {
		return tapCB.Dst, true
	}
	return [4]float32{}, false
}
