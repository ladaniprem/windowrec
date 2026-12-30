package framegeometry

import (
	"math"
	"testing"
)

func modelLayerCB() LayerCB {
	return LayerCB{
		Dst:      [4]float32{0.2, 0.3, 0.1, 0.1},
		Src:      [4]float32{50, 60, 1000, 50},
		QuadPx:   [2]float32{100, 100},
		RadiusPx: 1.2,
		Mode:     15,
		Color:    [4]float32{-0.2, -0.9, 1, 1},
		Fx:       [4]float32{0, 0, 0, 0.1},
		SrcPrev:  [4]float32{10, 20, 0, -0.05},
		Mb:       [4]float32{500, 500, 5, 6},
		TrailA:   [4]float32{3, 0.19, 0, 0},
	}
}

func TestDeviceModelCacheSpec(t *testing.T) {
	cb := LayerCB{Dst: [4]float32{0.1, 0.2, 0.3, 0.4}, Src: [4]float32{1, 2, 3, 4}, QuadPx: [2]float32{100.4, 200.6},
		RadiusPx: 10, Mode: 17, Color: [4]float32{1, 1, .1, 0.5}, Fx: [4]float32{1, 2, 3, 4},
		SrcPrev: [4]float32{5, 6, 7, 8}, DstPrev: [4]float32{9, 10, 11, 12}, Mb: [4]float32{13, 14, 15, 16},
		TrailA: [4]float32{99, 99, 99, 99}}
	if _, _, _, _, ok := DeviceModelCacheSpec(LayerCB{Mode: 14}); ok {
		t.Error("mode 14 must not build a device model cache spec")
	}
	if _, _, _, _, ok := DeviceModelCacheSpec(LayerCB{Mode: 18}); ok {
		t.Error("mode 18 must not build a device model cache spec")
	}
	key, renderCB, bw, bh, ok := DeviceModelCacheSpec(cb)
	if !ok {
		t.Fatal("mode 17 spec failed")
	}
	if bw != 100 || bh != 201 {
		t.Errorf("rounded dims = %vx%v want 100x201", bw, bh)
	}
	if renderCB.Dst != ([4]float32{0, 0, 1, 1}) || renderCB.Color[3] != 1 || renderCB.Mode != 17 {
		t.Errorf("render cb = %+v", renderCB)
	}
	// Key excludes dst, color.a, and trail fields (not part of device cache key).
	cb2 := cb
	cb2.Dst = [4]float32{9, 9, 9, 9}
	cb2.Color[3] = 0.1
	cb2.TrailA = [4]float32{0, 0, 0, 0}
	key2, _, _, _, _ := DeviceModelCacheSpec(cb2)
	if key != key2 {
		t.Error("dst/alpha/trail must not change device model key")
	}
	// Any keyed field changes the key.
	cb3 := cb
	cb3.Src[0] = 99
	key3, _, _, _, _ := DeviceModelCacheSpec(cb3)
	if key3 == key {
		t.Error("src change must change key")
	}
	cb4 := cb
	cb4.Color[0] = 2
	key4, _, _, _, _ := DeviceModelCacheSpec(cb4)
	if key4 == key {
		t.Error("kind change must change key")
	}
	// Oversized bbox rejected, and tiny bbox floors at 1px.
	if _, _, _, _, ok := DeviceModelCacheSpec(LayerCB{Mode: 17, QuadPx: [2]float32{9000, 10}}); ok {
		t.Error("bbox >8192 must be rejected")
	}
	_, _, bw, bh, ok = DeviceModelCacheSpec(LayerCB{Mode: 17, QuadPx: [2]float32{0, 0.2}})
	if !ok || bw != 1 || bh != 1 {
		t.Errorf("tiny dims = %vx%v ok=%v", bw, bh, ok)
	}
}

func TestCursorModelCacheSpecAndMatchBlit(t *testing.T) {
	cb := modelLayerCB()
	render := [2]float32{1000, 1000}
	if _, ok := CursorModelCacheSpecFor(LayerCB{Mode: 14, Color: [4]float32{1, 1, 1, 1}}, "a", render); ok {
		t.Error("mode 14 must not make a cursor model spec")
	}
	if _, ok := CursorModelCacheSpecFor(LayerCB{Mode: 15, Color: [4]float32{1, 1, 1, 0.5}}, "a", render); ok {
		t.Error("fractional alpha must not cache")
	}
	cbOversize := cb
	cbOversize.QuadPx = [2]float32{3000, 10}
	if _, ok := CursorModelCacheSpecFor(cbOversize, "a", render); ok {
		t.Error("oversized cursor model bbox must be rejected")
	}
	// Denominator tiny (src_prev[2] ~ src[2]) cannot solve flat hotspot.
	cbDenom := cb
	cbDenom.SrcPrev[2] = 1000
	if _, ok := CursorModelCacheSpecFor(cbDenom, "a", render); ok {
		t.Error("degenerate hotspot denominator must fail")
	}
	spec, ok := CursorModelCacheSpecFor(cb, "cursor.png", render)
	if !ok {
		t.Fatal("model spec failed")
	}
	if !spec.Flat || spec.NearEdge || spec.BW != 100 || spec.BH != 100 || spec.PoseKey.SpritePath != "cursor.png" {
		t.Errorf("spec flags = %+v", spec)
	}
	// hotspot_px = [200-50+15, 300-60+26] = [165,266]; origin [200,300] => [-35,-34].
	if !close2(spec.HotspotInTexPx, [2]float32{-35, -34}) || !close2(spec.OriginPx, [2]float32{200, 300}) {
		t.Errorf("hotspot/origin = %v / %v", spec.HotspotInTexPx, spec.OriginPx)
	}
	if spec.Tip != ([3]float32{10, 20, 0}) || spec.SizePx != ([2]float32{100, 100}) {
		t.Errorf("tip/size = %v / %v", spec.Tip, spec.SizePx)
	}
	if spec.RenderCB.Dst != ([4]float32{0, 0, 1, 1}) || spec.RenderCB.DstPrev != ([4]float32{0, 0, 1, 1}) || spec.RenderCB.Color[3] != 1 {
		t.Errorf("render cb = %+v", spec.RenderCB)
	}
	// Different sprite path / pose bits fail match.
	otherSpr, _ := CursorModelCacheSpecFor(cb, "other.png", render)
	if _, ok := spec.MatchBlitDst(&otherSpr, render); ok {
		t.Error("different sprite must not match")
	}
	// Exact same pose/tip/src/quad: blit at other's dst.
	cbMoved := cb
	cbMoved.Dst = [4]float32{0.25, 0.35, 0.1, 0.1}
	otherExact, _ := CursorModelCacheSpecFor(cbMoved, "cursor.png", render)
	if dst, ok := spec.MatchBlitDst(&otherExact, render); !ok || dst != otherExact.CbDst {
		t.Errorf("exact match dst = %v ok=%v want %v", dst, ok, otherExact.CbDst)
	}
	// Nearby tip on flat cursor: blit with translated dst.
	cbNear := cb
	cbNear.SrcPrev[0] = 11
	cbNear.SrcPrev[1] = 21
	cbNear.Dst = [4]float32{0.22, 0.32, 0.1, 0.1}
	otherNear, _ := CursorModelCacheSpecFor(cbNear, "cursor.png", render)
	dst, ok := spec.MatchBlitDst(&otherNear, render)
	if !ok {
		t.Fatal("nearby flat tip should match")
	}
	// other hotspot = origin(220,320) + hotspotInTex; expected approximate dst computed directly.
	wantOtherHotspot := [2]float32{otherNear.OriginPx[0] + otherNear.HotspotInTexPx[0], otherNear.OriginPx[1] + otherNear.HotspotInTexPx[1]}
	ox := wantOtherHotspot[0] - spec.HotspotInTexPx[0]
	oy := wantOtherHotspot[1] - spec.HotspotInTexPx[1]
	wantDst := [4]float32{ox / 1000, oy / 1000, 100.0 / 1000, 100.0 / 1000}
	if !close4(dst, wantDst) {
		t.Errorf("near match dst = %v want %v", dst, wantDst)
	}
	// Tip too far: no match.
	cbFar := cb
	cbFar.SrcPrev[0] = 30
	otherFar, _ := CursorModelCacheSpecFor(cbFar, "cursor.png", render)
	if _, ok := spec.MatchBlitDst(&otherFar, render); ok {
		t.Error("tip > 4px must not match")
	}
	// Near-edge cursor never reuses an approximate blit.
	cbEdge := cb
	cbEdge.Src[0] = -510 // gmin_x = -515, gmin_x-4 <= -500
	edgeSpec, ok := CursorModelCacheSpecFor(cbEdge, "cursor.png", render)
	if !ok || !edgeSpec.NearEdge {
		t.Fatal("test setup: near edge spec")
	}
	cbEdgeNear := cbEdge
	cbEdgeNear.SrcPrev[0] = 11
	edgeNear, _ := CursorModelCacheSpecFor(cbEdgeNear, "cursor.png", render)
	if _, ok := edgeSpec.MatchBlitDst(&edgeNear, render); ok {
		t.Error("near-edge cursor must not use flat approximate match")
	}

	// Tap blit: exact tap at different dst reuses that dst.
	tap := cb
	tap.Dst = [4]float32{0.3, 0.3, 0.1, 0.1}
	if d, ok := spec.TapBlitDst(tap, render); !ok || d != tap.Dst {
		t.Errorf("exact tap blit = %v ok=%v want %v", d, ok, tap.Dst)
	}
	// Different pose bits fail.
	tap2 := tap
	tap2.Color[0] = -0.1
	if _, ok := spec.TapBlitDst(tap2, render); ok {
		t.Error("different pose tap must fail")
	}
	// Fractional alpha fails.
	tap3 := tap
	tap3.Color[3] = 0.5
	if _, ok := spec.TapBlitDst(tap3, render); ok {
		t.Error("fractional alpha tap must fail")
	}
	// Non-flat cursor accepts tap with nearby tip and matching quad.
	tilted := cb
	tilted.Fx[1] = 0.2
	tiltedSpec, _ := CursorModelCacheSpecFor(tilted, "cursor.png", render)
	tapTilted := tilted
	tapTilted.SrcPrev[0] += 1
	tapTilted.Dst = [4]float32{0.4, 0.4, 0.1, 0.1}
	if d, ok := tiltedSpec.TapBlitDst(tapTilted, render); !ok || d != tapTilted.Dst {
		t.Errorf("tilted tap blit = %v ok=%v", d, ok)
	}
	if tiltedSpec.Flat {
		t.Error("rotated fx must not be flat")
	}
	_ = math.Abs(0)
}
