// Package cursorplan ports plan_cursor / CursorPlan from frame_geometry.rs. It
// lives outside package framegeometry because it needs sculpt + scene sprite
// callbacks while framegeometry stays a lower layer.
package cursorplan

import (
	"math"

	"windowrec.local/compositor/cursor"
	"windowrec.local/compositor/framegeometry"
	"windowrec.local/compositor/regions"
	"windowrec.local/compositor/scene"
	"windowrec.local/compositor/sculpt"
)

// CursorPlan is the cursor placement for one frame, as a backend draws it.
type CursorPlan struct {
	Placement     framegeometry.CursorPlacement
	PrevPlacement framegeometry.CursorPlacement
	SizePx        float32
	Taps          uint32
	Clip          [4]float32
	CursorType    *string
	Alpha         float32
	Model         *framegeometry.CursorPose
	Impacts       []framegeometry.LayerCB
	Glass         bool
}

// ForBackend adapts the plan to the software backend: modelled cursors draw only
// the head (a single tap) because ray marching each trail copy is costly.
func (p CursorPlan) ForBackend(cpuBackend bool) CursorPlan {
	if cpuBackend && p.Model != nil {
		p.Taps = 1
		p.PrevPlacement = p.Placement
	}
	return p
}

type placer struct {
	g          *framegeometry.FrameGeometry
	track      *cursor.CursorTrack
	uvMax      [2]float32
	renderPx   [2]float32
	sPx        [2]float32
	tilt       *regions.TiltedQuad
	quadCenter [2]float32
	model3d    bool
}

func newPlacer(g *framegeometry.FrameGeometry, input *framegeometry.CursorPlanInput, model3d bool) *placer {
	rw, rh := input.RenderPx[0], input.RenderPx[1]
	sPx := [2]float32{g.SDst[2] * rw, g.SDst[3] * rh}
	return &placer{
		g:          g,
		track:      input.Track,
		uvMax:      [2]float32{input.UMax, input.VMax},
		renderPx:   input.RenderPx,
		sPx:        sPx,
		tilt:       g.ScreenTilt(sPx),
		quadCenter: [2]float32{(g.SDst[0] + g.SDst[2]*0.5) * rw, (g.SDst[1] + g.SDst[3]*0.5) * rh},
		model3d:    model3d,
	}
}

func (p *placer) at(t float32) *[2]float32 {
	x, y, ok := p.track.PinnedAt(t)
	if !ok {
		return nil
	}
	return &[2]float32{x, y}
}

func (p *placer) place(cxy *[2]float32, dst [4]float32) (framegeometry.CursorPlacement, bool) {
	if cxy == nil {
		return framegeometry.CursorPlacement{}, false
	}
	f, ok := framegeometry.CursorPlanePoint(p.g.Cut, p.uvMax, *cxy)
	if !ok {
		return framegeometry.CursorPlacement{}, false
	}
	fx, fy := f[0], f[1]
	rw, rh := p.renderPx[0], p.renderPx[1]
	if p.tilt != nil {
		return framegeometry.CursorPlacement{
			Tilted:   true,
			PlanePt:  [2]float32{fx, fy},
			Quad:     *p.tilt,
			CenterPx: p.quadCenter,
			ScreenPx: p.sPx,
			RenderPx: [2]float32{rw, rh},
		}, true
	}
	if p.model3d {
		screenPx := [2]float32{dst[2] * rw, dst[3] * rh}
		return framegeometry.CursorPlacement{
			Tilted:   true,
			PlanePt:  [2]float32{fx, fy},
			Quad:     regions.RotatedQuadCornersPx(screenPx[0], screenPx[1], [3]float32{}, [3]float32{}),
			CenterPx: [2]float32{(dst[0] + dst[2]*0.5) * rw, (dst[1] + dst[3]*0.5) * rh},
			ScreenPx: screenPx,
			RenderPx: [2]float32{rw, rh},
		}, true
	}
	return framegeometry.UprightPlacement([2]float32{dst[0] + fx*dst[2], dst[1] + fy*dst[3]}), true
}

func modelledSprite(s *scene.Scene, cursorType *string) *scene.SceneCursorSprite {
	if s == nil {
		return nil
	}
	sprite, ok := func() (scene.SceneCursorSprite, bool) {
		if cursorType != nil {
			if v, ok := s.Cursor.CursorSprites[*cursorType]; ok {
				return v, true
			}
		}
		v, ok := s.Cursor.CursorSprites["arrow"]
		return v, ok
	}()
	if !ok {
		return nil
	}
	return &sprite
}

func intersectRect(a, b [4]float32) [4]float32 {
	x0 := float32(math.Max(float64(a[0]), float64(b[0])))
	y0 := float32(math.Max(float64(a[1]), float64(b[1])))
	x1 := float32(math.Min(float64(a[0]+a[2]), float64(b[0]+b[2])))
	y1 := float32(math.Min(float64(a[1]+a[3]), float64(b[1]+b[3])))
	return [4]float32{x0, y0, float32(math.Max(float64(x1-x0), 0)), float32(math.Max(float64(y1-y0), 0))}
}

// PlanCursor builds the cursor plan, or nil when nothing is drawn this frame.
func PlanCursor(g *framegeometry.FrameGeometry, input *framegeometry.CursorPlanInput) *CursorPlan {
	if !g.ShowScreen {
		return nil
	}
	rw, rh := input.RenderPx[0], input.RenderPx[1]
	if !input.Track.VisibleAt(input.T) {
		return nil
	}
	alpha := framegeometry.CursorAlpha(input.Scene, input.Cfg, &input.Live, input.Track, input.T)
	if alpha <= 0.001 {
		return nil
	}
	cursorTypeVal, hasType := input.Track.TypeAt(input.T)
	var cursorType *string
	if hasType {
		copy := cursorTypeVal
		cursorType = &copy
	}
	sprite := modelledSprite(input.Scene, cursorType)
	var modelSprite *scene.SceneCursorSprite
	if sprite != nil && input.Live.CursorModel3d {
		modelSprite = sprite
	}
	model3d := modelSprite != nil
	p := newPlacer(g, input, model3d)
	sPx, tilt, quadCenter := p.sPx, p.tilt, p.quadCenter
	placement, ok := p.place(p.at(input.T), g.SDst)
	if !ok {
		return nil
	}
	lp := input.Live
	var bounce float32
	if model3d {
		bounce = 1
	} else {
		bounce = float32(math.Max(float64(1+(input.Track.Bounce(input.T)-1)*lp.CursorBounceScale), 0))
	}
	sizePx := framegeometry.CursorBaseSizeFrac * g.ScreenUnitPx * lp.CursorSizeScale * bounce * g.PaddingScale
	if tilt != nil && g.Camera == nil {
		z := tilt.DepthMb(sPx, g.FocusPlane, false)[2]
		forward := tilt.Perspective - z
		denom := tilt.Perspective * tilt.Scale
		if denom != 0 {
			sizePx = sizePx * forward / denom
		}
	}
	if !(sizePx > 0) {
		return nil
	}

	blur01 := float32(math.Min(math.Max(float64(lp.CursorMotionBlur), 0), 1))
	hasScene := input.Scene != nil
	trailFrom := func(t float32) framegeometry.CursorPlacement {
		if input.Track.VisibleAt(t) {
			if prev, ok := p.place(p.at(t), g.SDstPrev); ok {
				return prev
			}
		}
		return placement
	}
	var taps uint32
	var prevPlacement framegeometry.CursorPlacement
	if !hasScene {
		taps = input.Cfg.MblurN
		if taps <= 1 {
			prevPlacement = placement
		} else {
			prevPlacement = trailFrom(input.T - 1/framegeometry.FPS)
		}
	} else if blur01 <= 0.001 {
		taps = 1
		prevPlacement = placement
	} else {
		trailDt := blur01 / framegeometry.FPS
		prev := trailFrom(input.T - trailDt)
		cNow := placement.UprightCenter()
		cPrev := prev.UprightCenter()
		distPx := math.Hypot(float64((cNow[0]-cPrev[0])*rw), float64((cNow[1]-cPrev[1])*rh))
		if distPx < 1 {
			taps = 1
			prevPlacement = placement
		} else {
			needed := uint32(math.Ceil(distPx / 2.5))
			if needed < 2 {
				needed = 2
			}
			if needed > 16 {
				needed = 16
			}
			taps = needed
			prevPlacement = prev
		}
	}

	var cursorBounds [4]float32
	if tilt == nil {
		cursorBounds = g.SDst
	} else {
		hx, hy := tilt.HalfExtentsPx()
		cursorBounds = [4]float32{
			(quadCenter[0] - hx) / rw,
			(quadCenter[1] - hy) / rh,
			2 * hx / rw,
			2 * hy / rh,
		}
	}
	clip := [4]float32{-1, -1, 3, 3}
	if input.Scene != nil && input.Scene.Cursor.ClipToBounds {
		clip = cursorBounds
	}
	if g.ScreenMask != nil {
		clip = intersectRect(clip, g.ScreenMask.Rect)
	}

	rawStrength := float32(math.Min(math.Max(float64(lp.CursorBounceScale/framegeometry.ModelClickBounceRef), 0), 2))
	var impacts []framegeometry.LayerCB
	if model3d && rawStrength > 0 {
		halfPx := framegeometry.ImpactExtent * sizePx * (0.75 + 0.25*rawStrength)
		clicks := input.Track.ClicksWithPoints(input.T-framegeometry.ImpactDelayS-framegeometry.ImpactS, input.T-framegeometry.ImpactDelayS)
		for _, c := range clicks {
			impact, ok := framegeometry.ImpactAt(input.T-c.T, rawStrength)
			if !ok {
				continue
			}
			pc, ok := p.place(&c.Point, g.SDst)
			if !ok {
				continue
			}
			cb, ok := framegeometry.CursorImpactCB(pc, halfPx, impact, alpha)
			if !ok {
				continue
			}
			if g.ScreenMask != nil {
				dst, ok := g.ScreenMask.Clip(cb.Dst)
				if !ok {
					continue
				}
				framegeometry.ReframeWarped(&cb, dst, input.RenderPx)
			}
			impacts = append(impacts, cb)
		}
	}

	var model *framegeometry.CursorPose
	if modelSprite != nil {
		pointing := framegeometry.PointingFactor([2]float32{modelSprite.HotspotX, modelSprite.HotspotY})
		pose := framegeometry.CursorPoseAt(input.Track, input.T, lp.CursorBounceScale, pointing)
		model = &pose
	}
	glass := false
	if modelSprite != nil {
		if modelSprite.Sculpt != nil {
			glass = sculpt.Refracts(*modelSprite.Sculpt)
		}
	} else if sprite != nil && sprite.Glass != nil {
		_, ok := sculpt.SculptedShape(*sprite.Glass)
		glass = ok
	}
	return &CursorPlan{
		Placement:     placement,
		PrevPlacement: prevPlacement,
		SizePx:        sizePx,
		Taps:          taps,
		Clip:          clip,
		CursorType:    cursorType,
		Alpha:         alpha,
		Model:         model,
		Impacts:       impacts,
		Glass:         glass,
	}
}
