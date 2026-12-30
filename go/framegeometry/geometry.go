package framegeometry

import (
	"math"

	"windowrec.local/compositor/camera"
	"windowrec.local/compositor/config"
	"windowrec.local/compositor/cursor"
	"windowrec.local/compositor/regions"
	"windowrec.local/compositor/scene"
)

const (
	ScreenShadowOffsetFrac = 16.0 / ShadowTuningRefPx
	DofOnCPUBackend        = true
	CursorBaseSizeFrac     = 34.0 / ShadowTuningRefPx
)

// WindowFrame is the frame drawn around the screen (flat chrome or modelled device).
type WindowFrame struct {
	Kind    scene.SceneFrame
	Dark    bool
	Margins [4]float32
	Radius  [2]float32
}

// TiltTrail is the previous frame's tilted plane plus the motion-blur setting.
type TiltTrail struct {
	Corners [4][2]float32
	Mb      [2]float32
}

// ScreenMask is a block layout's fixed container clipping the screen.
type ScreenMask struct {
	Rect      [4]float32
	RadiusPx  float32
	SquareTop bool
}

// Clip returns dst clipped to the mask slot; ok=false if nothing remains.
func (m ScreenMask) Clip(dst [4]float32) ([4]float32, bool) {
	x, y, w, h := m.Rect[0], m.Rect[1], m.Rect[2], m.Rect[3]
	if dst[0] >= x && dst[1] >= y && dst[0]+dst[2] <= x+w && dst[1]+dst[3] <= y+h {
		return dst, true
	}
	r := intersectRect(dst, m.Rect)
	return r, r[2] > 0 && r[3] > 0
}

func intersectRect(a, b [4]float32) [4]float32 {
	x0 := maxF(a[0], b[0])
	y0 := maxF(a[1], b[1])
	x1 := minF(a[0]+a[2], b[0]+b[2])
	y1 := minF(a[1]+a[3], b[1]+b[3])
	return [4]float32{x0, y0, maxF(x1-x0, 0), maxF(y1-y0, 0)}
}

// ReframeWarped rebases a warped layer (modes 8/16) into another dst box.
func ReframeWarped(cb *LayerCB, dst [4]float32, renderPx [2]float32) {
	shift := [2]float32{(dst[0] - cb.Dst[0]) * renderPx[0], (dst[1] - cb.Dst[1]) * renderPx[1]}
	reframe := func(c *[4]float32) {
		*c = [4]float32{c[0] - shift[0], c[1] - shift[1], c[2] - shift[0], c[3] - shift[1]}
	}
	reframe(&cb.Fx)
	reframe(&cb.SrcPrev)
	if cb.TrailMb[0] > 0 {
		reframe(&cb.TrailA)
		reframe(&cb.TrailB)
	}
	cb.Dst = dst
	cb.QuadPx = [2]float32{dst[2] * renderPx[0], dst[3] * renderPx[1]}
}

// FrameGeometryInput is what plan_frame needs: dimensions, scene and live settings.
type FrameGeometryInput struct {
	RenderPx          [2]float32
	ScreenTexPx       [2]float32
	ScreenVisiblePx   [2]float32
	WebcamVisiblePx   [2]float32
	UMax              float32
	VMax              float32
	Frame             float32
	Cfg               *config.Cfg
	Live              LiveParams
	Scene             *scene.Scene
	Cursor            *cursor.CursorTrack
	TimelineTOverride *float32
	ProgrammeTime     *float32
}

// FrameGeometry is the per-frame draw geometry shared by all backends.
type FrameGeometry struct {
	ScenePreset      *string
	ShowScreen       bool
	WebcamShadow     float32
	MbTaps           float32
	MbAmount         float32
	SourceT          float32
	ProgrammeT       float32
	ZoomRotation     [3]float32
	ZoomRotationDyn  [3]float32
	Camera           *camera.CameraPose
	ZoomRotationPrev [3]float32
	CameraPrev       *camera.CameraPose
	PaddingScale     float32
	Cut              [4]float32
	ContentCut       [4]float32
	FillTilt         bool
	FocusPlane       [2]float32
	DepthOfField     bool
	SDst             [4]float32
	SDstPrev         [4]float32
	SAnn             [4]float32
	SRadius          float32
	FrameMinPx       float32
	ScreenUnitPx     float32
	WDst             [4]float32
	WDstPrev         [4]float32
	WPx              [2]float32
	WRadius          float32
	ShapeFade        float32
	WindowFrame      *WindowFrame
	ScreenMask       *ScreenMask
	ScreenTurn       bool
	ScreenUVMax      [2]float32
}

// ScreenSrc returns the texture rect to sample; turned clips mirror within the valid area.
func (g *FrameGeometry) ScreenSrc(uv [4]float32) [4]float32 {
	if !g.ScreenTurn {
		return uv
	}
	um, vm := g.ScreenUVMax[0], g.ScreenUVMax[1]
	return [4]float32{um - uv[0], vm - uv[1], um - uv[2], vm - uv[3]}
}

// Tilted reports whether the screen goes through the projected plane.
func (g *FrameGeometry) Tilted() bool {
	return g.Camera != nil || !regions.IsIdentityRotation(g.ZoomRotation)
}

// ScreenTilt returns the tilted quad for an sPx screen box, or nil when upright.
func (g *FrameGeometry) ScreenTilt(sPx [2]float32) *regions.TiltedQuad {
	if g.Camera != nil {
		v := camera.NewView(sPx, *g.Camera)
		q := v.Quad(sPx)
		return &q
	}
	if !g.Tilted() {
		return nil
	}
	q := regions.RotatedQuadCornersPx(sPx[0], sPx[1], g.ZoomRotation, g.ZoomRotationDyn)
	if g.WindowFrame != nil && g.WindowFrame.Kind.IsDevice() && g.ScreenMask == nil {
		q.Projective = true
	}
	return &q
}

// ScreenTiltIn is ScreenTilt using the current screen box at renderPx.
func (g *FrameGeometry) ScreenTiltIn(renderPx [2]float32) *regions.TiltedQuad {
	return g.ScreenTilt([2]float32{g.SDst[2] * renderPx[0], g.SDst[3] * renderPx[1]})
}

// ScreenCenterPx is the output-px centre of sDst.
func (g *FrameGeometry) ScreenCenterPx(renderPx [2]float32) [2]float32 {
	return [2]float32{
		(g.SDst[0] + g.SDst[2]*0.5) * renderPx[0],
		(g.SDst[1] + g.SDst[3]*0.5) * renderPx[1],
	}
}

// TiltTrail returns the previous frame's tilted plane with its motion-blur setting.
func (g *FrameGeometry) TiltTrail(renderPx [2]float32) *TiltTrail {
	if !g.Tilted() || g.MbTaps < 2 || g.MbAmount <= 0.001 {
		return nil
	}
	d := g.SDstPrev
	px := [2]float32{d[2] * renderPx[0], d[3] * renderPx[1]}
	var quad regions.TiltedQuad
	if g.CameraPrev != nil {
		v := camera.NewView(px, *g.CameraPrev)
		quad = v.Quad(px)
	} else {
		quad = regions.RotatedQuadCornersPx(px[0], px[1], g.ZoomRotationPrev, g.ZoomRotationDyn)
	}
	now := g.ScreenCenterPx(renderPx)
	shift := [2]float32{
		(d[0]+d[2]*0.5)*renderPx[0] - now[0],
		(d[1]+d[3]*0.5)*renderPx[1] - now[1],
	}
	var corners [4][2]float32
	for i, c := range quad.Corners {
		corners[i] = [2]float32{c[0] + shift[0], c[1] + shift[1]}
	}
	return &TiltTrail{Corners: corners, Mb: [2]float32{g.MbTaps, g.MbAmount}}
}

// DepthOfFieldOn reports whether depth of field runs on this frame.
func (g *FrameGeometry) DepthOfFieldOn(cpuBackend bool) bool {
	return g.DepthOfField && g.Tilted() && (DofOnCPUBackend || !cpuBackend)
}

// AnnotationDst maps an annotation box into sAnn.
func (g *FrameGeometry) AnnotationDst(x, y, w, h float32) [4]float32 {
	return AnnotationDstIn(g.SAnn, x, y, w, h)
}

// AnnotationAnchorHPx is the annotation anchor height in output px.
func (g *FrameGeometry) AnnotationAnchorHPx(rh float32) float32 {
	return g.SAnn[3] * rh
}

// ScreenSquareTop is 1 under flat window chrome (square top corners), else 0.
func (g *FrameGeometry) ScreenSquareTop() float32 {
	if g.WindowFrame != nil && g.WindowFrame.Kind == scene.FrameWindow {
		return 1
	}
	return 0
}

// FrameBox is the box the frame is built around.
func (g *FrameGeometry) FrameBox() [4]float32 {
	if g.ScreenMask != nil {
		return g.ScreenMask.Rect
	}
	return g.SDst
}

// FrameScreenRadius is the screen corner radius the frame follows.
func (g *FrameGeometry) FrameScreenRadius() float32 {
	if g.ScreenMask != nil {
		return g.ScreenMask.RadiusPx
	}
	return g.SRadius
}

// ScreenTrail reports whether the framed screen moves as a whole under motion blur.
func (g *FrameGeometry) ScreenTrail(renderPx [2]float32) bool {
	if g.MbTaps < 2 || g.MbAmount <= 0.001 || g.ScreenMask != nil || g.FillTilt {
		return false
	}
	if quad := g.ScreenTiltIn(renderPx); quad == nil {
		return g.SDst != g.SDstPrev
	} else {
		trail := g.TiltTrail(renderPx)
		return trail != nil && trail.Corners != quad.Corners
	}
}

// ScreenPixelTaps is the per-pixel motion-blur taps for the screen layer.
func (g *FrameGeometry) ScreenPixelTaps(renderPx [2]float32) float32 {
	if g.ScreenTrail(renderPx) {
		return 1
	}
	return g.MbTaps
}

// TiltPixelTrail is TiltTrail unless the whole framed screen is blurred already.
func (g *FrameGeometry) TiltPixelTrail(renderPx [2]float32) *TiltTrail {
	if g.ScreenTrail(renderPx) {
		return nil
	}
	return g.TiltTrail(renderPx)
}

// MaskFlatScreen clips a flat screen layer to the block-layout slot and remaps src.
func (g *FrameGeometry) MaskFlatScreen(dst, src [4]float32, quadPx [2]float32, radiusPx float32, renderPx [2]float32) ([4]float32, [4]float32, [2]float32, float32) {
	if g.ScreenMask == nil {
		return dst, src, quadPx, radiusPx
	}
	clipped := intersectRect(dst, g.ScreenMask.Rect)
	u := func(x float32) float32 {
		return src[0] + (x-dst[0])/dst[2]*(src[2]-src[0])
	}
	v := func(y float32) float32 {
		return src[1] + (y-dst[1])/dst[3]*(src[3]-src[1])
	}
	x0, y0, w, h := clipped[0], clipped[1], clipped[2], clipped[3]
	return clipped,
		[4]float32{u(x0), v(y0), u(x0 + w), v(y0 + h)},
		[2]float32{w * renderPx[0], h * renderPx[1]},
		g.ScreenMask.RadiusPx
}

// ScreenShadowOffset is the screen drop-shadow offset in output px.
func (g *FrameGeometry) ScreenShadowOffset() [2]float32 {
	off := ScreenShadowOffsetFrac * g.ScreenUnitPx
	if g.ScreenMask != nil || g.Camera == nil {
		return [2]float32{0, off}
	}
	lx, ly := -ModelLight[0], -ModelLight[1]
	n := float32(math.Hypot(float64(lx), float64(ly)))
	w := clamp(g.Camera.Weight, 0, 1)
	dir := [2]float32{lx / n * w, ly/n*w + (1 - w)}
	length := float32(math.Max(math.Hypot(float64(dir[0]), float64(dir[1])), 1e-6))
	return [2]float32{off * dir[0] / length, off * dir[1] / length}
}

// CursorPlanInput is what plan_cursor needs beyond FrameGeometry.
type CursorPlanInput struct {
	RenderPx [2]float32
	UMax     float32
	VMax     float32
	Cfg      *config.Cfg
	Live     LiveParams
	Scene    *scene.Scene
	Track    *cursor.CursorTrack
	T        float32
}

// EffectClick is one recent click for effects: tip at click time and age seconds.
type EffectClick struct {
	Point [2]float32
	Age   float32
}

// EffectPointer is what shader effects read from the pointer.
type EffectPointer struct {
	Cursor *[2]float32
	Clicks []EffectClick
}

type cursorPlacer struct {
	g          *FrameGeometry
	track      *cursor.CursorTrack
	uvMax      [2]float32
	renderPx   [2]float32
	sPx        [2]float32
	tilt       *regions.TiltedQuad
	quadCenter [2]float32
	model3d    bool
}

func newCursorPlacer(g *FrameGeometry, input *CursorPlanInput, model3d bool) *cursorPlacer {
	rw, rh := input.RenderPx[0], input.RenderPx[1]
	sPx := [2]float32{g.SDst[2] * rw, g.SDst[3] * rh}
	return &cursorPlacer{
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

func (p *cursorPlacer) at(t float32) *[2]float32 {
	x, y, ok := p.track.PinnedAt(t)
	if !ok {
		return nil
	}
	return &[2]float32{x, y}
}

func (p *cursorPlacer) place(cxy *[2]float32, dst [4]float32) (CursorPlacement, bool) {
	if cxy == nil {
		return CursorPlacement{}, false
	}
	f, ok := CursorPlanePoint(p.g.Cut, p.uvMax, *cxy)
	if !ok {
		return CursorPlacement{}, false
	}
	fx, fy := f[0], f[1]
	rw, rh := p.renderPx[0], p.renderPx[1]
	if p.tilt != nil {
		return CursorPlacement{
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
		return CursorPlacement{
			Tilted:   true,
			PlanePt:  [2]float32{fx, fy},
			Quad:     regions.RotatedQuadCornersPx(screenPx[0], screenPx[1], [3]float32{}, [3]float32{}),
			CenterPx: [2]float32{(dst[0] + dst[2]*0.5) * rw, (dst[1] + dst[3]*0.5) * rh},
			ScreenPx: screenPx,
			RenderPx: [2]float32{rw, rh},
		}, true
	}
	return UprightPlacement([2]float32{dst[0] + fx*dst[2], dst[1] + fy*dst[3]}), true
}

func hasModelledSprite(s *scene.Scene, cursorType string) bool {
	if s == nil {
		return false
	}
	if cursorType != "" {
		if _, ok := s.Cursor.CursorSprites[cursorType]; ok {
			return true
		}
	}
	_, ok := s.Cursor.CursorSprites["arrow"]
	return ok
}

// EffectPointer computes the pointer tip and recent clicks for shader effects.
func EffectPointerFor(g *FrameGeometry, input *CursorPlanInput) EffectPointer {
	cursorType, ok := input.Track.TypeAt(input.T)
	model3d := input.Live.CursorModel3d && ok && hasModelledSprite(input.Scene, cursorType)
	placer := newCursorPlacer(g, input, model3d)
	var out EffectPointer
	if input.Track.VisibleAt(input.T) {
		if placement, ok := placer.place(placer.at(input.T), g.SDst); ok {
			center := placement.UprightCenter()
			out.Cursor = &center
		}
	}
	clicks := input.Track.ClicksWithPoints(input.T-ClickWindowS, input.T)
	// Most recent first, at most MAX_CLICKS.
	for i := len(clicks) - 1; i >= 0 && len(out.Clicks) < MaxClicks; i-- {
		c := clicks[i]
		if placement, ok := placer.place(&c.Point, g.SDst); ok {
			center := placement.UprightCenter()
			out.Clicks = append(out.Clicks, EffectClick{Point: center, Age: input.T - c.T})
		}
	}
	return out
}

const (
	ClickWindowS = 2.0
	MaxClicks    = 4
)

func minF(a, b float32) float32 {
	if a < b {
		return a
	}
	return b
}

func maxF(a, b float32) float32 {
	if a > b {
		return a
	}
	return b
}
