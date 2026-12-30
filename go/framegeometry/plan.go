package framegeometry

import (
	"math"

	"windowrec.local/compositor/camera"
	"windowrec.local/compositor/config"
	"windowrec.local/compositor/cursor"
	"windowrec.local/compositor/regions"
	"windowrec.local/compositor/scene"
	"windowrec.local/compositor/zoom"
)

// Placement is an animated video layer geometry (output rect, radius).
type Placement struct {
	Dst    [4]float32
	Radius float32
}

// FrameParams are the fixture timeline's frame parameters.
type FrameParams struct {
	Zoom   float32
	Focus  [2]float32
	Screen Placement
	Webcam Placement
}

func max2(a, b float32) float32 {
	if a > b {
		return a
	}
	return b
}

func lerpF32(a, b, t float32) float32 { return a + (b-a)*t }

// Timeline is the frozen fixture timeline (6s): zoom 1→1.8→1, layout A(PiP)↔B(side).
func Timeline(frame float32, cfg *config.Cfg) FrameParams {
	t := frame / FPS
	zoom := float32(1)
	if cfg.Zoom {
		var zt float32
		if t < 3 {
			zt = EaseInOutCubic(t / 3)
		} else {
			zt = EaseInOutCubic((6 - t) / 3)
		}
		zoom = 1 + 0.8*zt
	}
	lf := float32(0)
	if cfg.LayoutAnim {
		switch {
		case t < 2:
			lf = 0
		case t < 2.5:
			lf = EaseInOutCubic((t - 2) / 0.5)
		case t < 4:
			lf = 1
		case t < 4.5:
			lf = 1 - EaseInOutCubic((t-4)/0.5)
		default:
			lf = 0
		}
	}
	aScreen := Placement{Dst: [4]float32{0.05, 0.05, 0.90, 0.90}, Radius: 24}
	aSide := float32(320)
	aWebcam := Placement{
		Dst: [4]float32{
			(float32(OutW) - 40 - aSide) / float32(OutW),
			(float32(OutH) - 40 - aSide) / float32(OutH),
			aSide / float32(OutW),
			aSide / float32(OutH),
		},
		Radius: 40,
	}
	bScreen := Placement{Dst: [4]float32{0.035, 0.22, 0.60, 0.5625}, Radius: 20}
	bSide := float32(520)
	bWebcam := Placement{
		Dst: [4]float32{
			0.70,
			(float32(OutH) - bSide) * 0.5 / float32(OutH),
			bSide / float32(OutW),
			bSide / float32(OutH),
		},
		Radius: 40,
	}
	return FrameParams{
		Zoom:   zoom,
		Focus:  [2]float32{0.5, 0.32},
		Screen: Placement{Dst: Lerp4(aScreen.Dst, bScreen.Dst, lf), Radius: lerpF32(aScreen.Radius, bScreen.Radius, lf)},
		Webcam: Placement{Dst: Lerp4(aWebcam.Dst, bWebcam.Dst, lf), Radius: lerpF32(aWebcam.Radius, bWebcam.Radius, lf)},
	}
}

// PresetPlacements returns static screen+webcam placements for a layout preset.
func PresetPlacements(preset string) FrameParams {
	fullScreen := Placement{Dst: [4]float32{0, 0, 1, 1}, Radius: 24}
	aSide := float32(320)
	pipWebcam := Placement{
		Dst: [4]float32{
			(float32(OutW) - 40 - aSide) / float32(OutW),
			(float32(OutH) - 40 - aSide) / float32(OutH),
			aSide / float32(OutW),
			aSide / float32(OutH),
		},
		Radius: 40,
	}
	offWebcam := Placement{Dst: [4]float32{2, 2, 0, 0}, Radius: 0}
	var screen, webcam Placement
	switch preset {
	case "dual-frame":
		bSide := float32(520)
		screen = Placement{Dst: [4]float32{0.035, 0.22, 0.60, 0.5625}, Radius: 20}
		webcam = Placement{
			Dst: [4]float32{
				0.70,
				(float32(OutH) - bSide) * 0.5 / float32(OutH),
				bSide / float32(OutW),
				bSide / float32(OutH),
			},
			Radius: 40,
		}
	case "vertical-stack":
		wSide := float32(360)
		screen = Placement{Dst: [4]float32{0.13, 0.04, 0.74, 0.52}, Radius: 20}
		webcam = Placement{
			Dst: [4]float32{
				0.5 - (wSide*0.5)/float32(OutW),
				0.60,
				wSide / float32(OutW),
				wSide / float32(OutH),
			},
			Radius: 40,
		}
	case "no-webcam":
		screen, webcam = fullScreen, offWebcam
	default:
		screen, webcam = fullScreen, pipWebcam
	}
	return FrameParams{Zoom: 1, Focus: [2]float32{0.5, 0.5}, Screen: screen, Webcam: webcam}
}

// PlanFrame ports plan_frame: turns dimensions, scene, live settings and cursor
// into the per-frame FrameGeometry.
func PlanFrame(input *FrameGeometryInput) FrameGeometry {
	rw, rh := input.RenderPx[0], input.RenderPx[1]
	stw, sth := input.ScreenTexPx[0], input.ScreenTexPx[1]
	scw, sch := input.ScreenVisiblePx[0], input.ScreenVisiblePx[1]
	wcw, wch := input.WebcamVisiblePx[0], input.WebcamVisiblePx[1]
	uMax, vMax := input.UMax, input.VMax
	frame, cfg := input.Frame, input.Cfg
	lp := input.Live
	sc := input.Scene
	cursorTrack := input.Cursor
	layoutTime := input.TimelineTOverride
	if layoutTime == nil {
		v := frame / FPS
		layoutTime = &v
	}
	lt := *layoutTime
	var sampled *scene.SampledLayout
	if sc != nil {
		if s, ok := sc.LayoutAt(lt); ok {
			sampled = &s
		}
	}
	prevLayoutTime := lt - 1/FPS
	if sampled != nil && sampled.HardCut {
		prevLayoutTime = lt
	}
	var previousLayout *scene.SampledLayout
	if sc != nil {
		if s, ok := sc.LayoutAt(prevLayoutTime); ok {
			previousLayout = &s
		}
	}
	if sampled != nil && sampled.Layout.WebcamShape != nil {
		lp.WebcamShape = WebcamShapeCode(*sampled.Layout.WebcamShape)
	}

	var scenePreset *string
	if sampled != nil {
		v := sampled.Preset
		scenePreset = &v
	} else if sc != nil {
		v := sc.Layout.Preset
		scenePreset = &v
	}
	var appWebcamRect *[4]float32
	if sampled != nil {
		if r := sampled.Layout.WebcamRect; r != nil {
			appWebcamRect = &[4]float32{r.X, r.Y, r.Width, r.Height}
		}
	} else if sc != nil {
		if r := sc.Layout.WebcamRect; r != nil {
			appWebcamRect = &[4]float32{r.X, r.Y, r.Width, r.Height}
		}
	}
	var appScreenRect *[4]float32
	if sampled != nil {
		r := sampled.Layout.ScreenRect
		appScreenRect = &[4]float32{r.X, r.Y, r.Width, r.Height}
	} else if sc != nil && sc.Layout.ScreenRect != nil {
		r := sc.Layout.ScreenRect
		appScreenRect = &[4]float32{r.X, r.Y, r.Width, r.Height}
	}
	var p, pp FrameParams
	if scenePreset != nil {
		fp := PresetPlacements(*scenePreset)
		if appWebcamRect != nil {
			fp.Webcam.Dst = *appWebcamRect
		}
		if appScreenRect != nil {
			fp.Screen.Dst = *appScreenRect
		}
		p, pp = fp, fp
	} else {
		p = Timeline(frame, cfg)
		pp = Timeline(frame-1, cfg)
	}
	if previousLayout != nil {
		r := previousLayout.Layout.ScreenRect
		pp.Screen.Dst = [4]float32{r.X, r.Y, r.Width, r.Height}
		if r := previousLayout.Layout.WebcamRect; r != nil {
			pp.Webcam.Dst = [4]float32{r.X, r.Y, r.Width, r.Height}
		} else {
			pp.Webcam.Dst = [4]float32{}
		}
	}
	mbTaps := float32(cfg.MblurN)
	mbAmount := float32(0)
	if cfg.MblurN > 1 {
		mbAmount = 1
	}
	if sc != nil {
		m := clamp(sc.Effects.MotionBlur, 0, 1)
		mbTaps = 1 + m*15
		mbAmount = m
	}

	var zoomRegions []scene.SceneZoomRegion
	var camRegions []scene.SceneCameraFullscreenRegion
	if sc != nil {
		zoomRegions = sc.ZoomRegions
		camRegions = sc.CameraFullscreenRegions
	}
	webcamReactive := float32(0)
	if sampled != nil {
		webcamReactive = sampled.WebcamReactiveZoom
	} else if sc != nil {
		if sc.Layout.WebcamReactiveZoom {
			webcamReactive = 1
		}
	}
	webcamReactivePrev := webcamReactive
	if previousLayout != nil {
		webcamReactivePrev = previousLayout.WebcamReactiveZoom
	}
	sourceT := frame / FPS
	if input.TimelineTOverride != nil {
		sourceT = *input.TimelineTOverride
	}
	var clock regions.ScreenClock
	if sc != nil {
		clock = regions.NewScreenClock(sc.SpeedRegions, sc.ActiveClipIndex)
	}
	sourceTPrev := clock.SourceAt(clock.At(sourceT) - 1/FPS)
	if sc != nil && sc.ActiveClipIndex >= 0 && sc.ActiveClipIndex < len(sc.Clips) {
		clip := sc.Clips[sc.ActiveClipIndex]
		if float64(sourceT) >= clip.SourceStartSec {
			sourceTPrev = max2(sourceTPrev, float32(clip.SourceStartSec))
		}
	}
	cursorForZoom := cursorTrack
	var parallaxTrack *cursor.CursorTrack
	if cursorForZoom != nil && sc != nil && sc.Cursor.Show {
		parallaxTrack = cursorForZoom
	}
	screenTurn := sc != nil && sc.ScreenTurned()
	var activeCrop *scene.SceneCrop
	if sc != nil && sc.ActiveClipIndex >= 0 && sc.ActiveClipIndex < len(sc.CropByClip) && sc.CropByClip[sc.ActiveClipIndex] != nil {
		c := *sc.CropByClip[sc.ActiveClipIndex]
		if screenTurn {
			c.X = 1 - c.X - c.Width
			c.Y = 1 - c.Y - c.Height
		}
		activeCrop = &c
	}

	zoomRotation := [3]float32{}
	zoomRotationPrev := [3]float32{}
	var zoomTilt, zoomCamera, zoomCameraPrev, zoomStrength, zoomStrengthPrev float32
	zoomAim := [2]float32{0.5, 0.5}
	zoomOrbit := [2]float32{0.5, 0.5}
	zoomAimPrev := [2]float32{0.5, 0.5}
	zoomOrbitPrev := [2]float32{0.5, 0.5}
	if len(zoomRegions) > 0 {
		camFrame := camera.CameraFrame{
			Track:  parallaxTrack,
			Crop:   NormalizedCrop(activeCrop),
			Window: [2]float32{float32(math.Inf(-1)), float32(math.Inf(1))},
		}
		if sc != nil && sc.ActiveClipIndex >= 0 && sc.ActiveClipIndex < len(sc.Clips) {
			c := sc.Clips[sc.ActiveClipIndex]
			camFrame.Window = [2]float32{float32(c.SourceStartSec), float32(c.SourceEndSec)}
		}
		zs := zoom.ZoomStateIn(zoomRegions, sourceT, cursorForZoom, &camFrame, clock)
		p.Zoom = zs.Scale
		p.Focus = zs.Focus
		zoomRotation = zs.Rotation
		zoomTilt = zs.Tilt
		zoomCamera = zs.Camera
		zoomStrength = zs.Strength
		zoomAim = zs.Aim
		zoomOrbit = zs.Orbit
		zsP := zoom.ZoomStateIn(zoomRegions, sourceTPrev, cursorForZoom, &camFrame, clock)
		pp.Zoom = zsP.Scale
		pp.Focus = zsP.Focus
		zoomRotationPrev = zsP.Rotation
		zoomCameraPrev = zsP.Camera
		zoomStrengthPrev = zsP.Strength
		zoomAimPrev = zsP.Aim
		zoomOrbitPrev = zsP.Orbit
	}
	camProgress := zoom.CameraFullscreenProgressAt(camRegions, sourceT, clock)
	camProgressPrev := zoom.CameraFullscreenProgressAt(camRegions, sourceTPrev, clock)
	shapeFade := zoom.CameraFullscreenShapeAt(camRegions, sourceT, clock)

	reactiveScale := func(strength, zoomVal, progress, layoutWeight float32) float32 {
		if layoutWeight > 0 && progress <= 0 && zoomVal > 1 && !math.IsNaN(float64(strength)) && !math.IsInf(float64(strength), 0) {
			return clamp(1-0.3*clamp(strength, 0, 1)*layoutWeight, 0.7, 1)
		}
		return 1
	}
	baseSizeScale := float32(1)
	if appWebcamRect == nil {
		baseSizeScale = lp.WebcamSizeScale
	}
	webcamSizeScale := baseSizeScale * reactiveScale(zoomStrength, p.Zoom, camProgress, webcamReactive)
	webcamSizeScalePrev := baseSizeScale * reactiveScale(zoomStrengthPrev, pp.Zoom, camProgressPrev, webcamReactivePrev)

	paddingScale := 1 - lp.Padding*0.4
	scaleFrame := func(dst [4]float32, s float32) [4]float32 {
		return [4]float32{
			0.5 + (dst[0]-0.5)*s,
			0.5 + (dst[1]-0.5)*s,
			dst[2] * s,
			dst[3] * s,
		}
	}
	scaleCornerBR := func(dst [4]float32, s float32) [4]float32 {
		brx, bry := dst[0]+dst[2], dst[1]+dst[3]
		nw, nh := dst[2]*s, dst[3]*s
		return [4]float32{brx - nw, bry - nh, nw, nh}
	}
	isSquareShape := lp.WebcamShape == 1 || lp.WebcamShape == 2
	camAR := float32(1)
	if !isSquareShape {
		camAR = max2(wcw/max2(wch, 1e-6), 0.01)
	}
	fitCamAspect := func(dst [4]float32) [4]float32 {
		s := minF(dst[2]*rw, dst[3]*rh)
		var pw, ph float32
		if camAR >= 1 {
			pw, ph = s, s/camAR
		} else {
			pw, ph = s*camAR, s
		}
		nw, nh := pw/rw, ph/rh
		brx, bry := dst[0]+dst[2], dst[1]+dst[3]
		return [4]float32{brx - nw, bry - nh, nw, nh}
	}
	anchor := [2]float32{0.5, 0.5}
	if sc != nil {
		anchor = sc.Layout.WebcamAnchorFractions()
	}
	scaleAnchored := func(dst [4]float32, s float32) [4]float32 {
		ax, ay := dst[0]+dst[2]*anchor[0], dst[1]+dst[3]*anchor[1]
		nw, nh := dst[2]*s, dst[3]*s
		return [4]float32{ax - nw*anchor[0], ay - nh*anchor[1], nw, nh}
	}
	cropAspect := scw / maxF(sch, 0.0001)
	if activeCrop != nil && activeCrop.Width > 0.0001 && activeCrop.Height > 0.0001 {
		cropAspect = (activeCrop.Width * scw) / maxF(activeCrop.Height*sch, 0.0001)
	}
	fitDstToAspect := func(dst [4]float32, aspect float32) [4]float32 {
		boxWPx := dst[2] * rw
		boxHPx := dst[3] * rh
		boxAR := boxWPx / maxF(boxHPx, 0.0001)
		var nwPx, nhPx float32
		if aspect > boxAR {
			nwPx, nhPx = boxWPx, boxWPx/maxF(aspect, 0.0001)
		} else {
			nwPx, nhPx = boxHPx*aspect, boxHPx
		}
		nw, nh := nwPx/rw, nhPx/rh
		cx, cy := dst[0]+dst[2]*0.5, dst[1]+dst[3]*0.5
		return [4]float32{cx - nw*0.5, cy - nh*0.5, nw, nh}
	}
	fitScreen := func(dst [4]float32) [4]float32 {
		if appScreenRect != nil {
			return dst
		}
		return fitDstToAspect(scaleFrame(dst, paddingScale), cropAspect)
	}
	sBox := fitScreen(p.Screen.Dst)
	sBoxPrev := fitScreen(pp.Screen.Dst)

	sceneFrame := scene.FrameNone
	if sc != nil {
		sceneFrame = sc.Effects.Frame
	}
	frameKind := sceneFrame.Resolved()
	frameDark := false
	if theme, ok := sceneFrame.ThemeOverride(); ok {
		frameDark = theme == scene.ThemeDark
	} else if sc != nil {
		frameDark = sc.Effects.FrameTheme == scene.ThemeDark
	}
	sBoxPx := [2]float32{sBox[2] * rw, sBox[3] * rh}
	sBoxU := FrameUnitPx(sBoxPx, [2]float32{rw, rh})
	var frameMargins *[4]float32
	if frameKind != scene.FrameNone {
		var m [4]float32
		if frameKind.IsDevice() {
			m = DeviceFrameMargins(frameKind, sBoxPx, sBoxU)
		} else {
			m = WindowFrameMargins(sBoxPx, sBoxU)
		}
		frameMargins = &m
	}
	sBase, sBasePrev := sBox, sBoxPrev

	keepScreenClip := zoomStrength > 0 && sampled != nil && sampled.KeepScreenClipFromSec != nil &&
		zoom.ZoomContinuesSince(zoomRegions, *sampled.KeepScreenClipFromSec, sourceT, clock)
	keepScreenClipPrev := zoomStrengthPrev > 0 && previousLayout != nil && previousLayout.KeepScreenClipFromSec != nil &&
		zoom.ZoomContinuesSince(zoomRegions, *previousLayout.KeepScreenClipFromSec, sourceTPrev, clock)
	sceneCover := false
	if sc != nil {
		sceneCover = sc.Layout.ScreenCover
	}
	screenCover := keepScreenClip
	if !screenCover {
		if sampled != nil {
			screenCover = sampled.Layout.ScreenCover
		} else {
			screenCover = sceneCover
		}
	}
	var coverBoxAR *float32
	if screenCover {
		v := (sBase[2] * rw) / maxF(sBase[3]*rh, 0.0001)
		coverBoxAR = &v
	}
	follow := coverBoxAR != nil && sc != nil && sc.Layout.ScreenFollow
	followAt := func(t float32) *[2]float32 {
		if !follow || cursorTrack == nil {
			return nil
		}
		x, y, ok := cursorTrack.FollowAt(t)
		if !ok {
			return nil
		}
		return &[2]float32{x * uMax, y * vMax}
	}
	prevScreenCover := screenCover
	if keepScreenClipPrev {
		prevScreenCover = true
	} else if previousLayout != nil {
		prevScreenCover = previousLayout.Layout.ScreenCover
	}
	var prevCoverBoxAR *float32
	if prevScreenCover {
		v := (sBasePrev[2] * rw) / maxF(sBasePrev[3]*rh, 0.0001)
		prevCoverBoxAR = &v
	}
	texPx := [2]float32{stw, sth}
	coverFor := func(uv [4]float32, at *[2]float32, boxAR *float32) [4]float32 {
		if boxAR != nil {
			if at != nil {
				return FollowCoverUVRect(uv, texPx, *boxAR, *at)
			}
			return CoverUVRect(uv, texPx, *boxAR)
		}
		return uv
	}
	cover := func(uv [4]float32, at *[2]float32) [4]float32 {
		return coverFor(uv, at, coverBoxAR)
	}

	fillTilt := follow && (zoomCamera > 0 || !regions.IsIdentityRotation(zoomRotation))
	focus := p.Focus
	if fillTilt && zoomCamera > 0 {
		focus = zoomAim
	}
	cutRef := cover(ScreenSourceRect(uMax, vMax, activeCrop, p.Zoom, focus), followAt(sourceT))
	cutRefPrev := coverFor(ScreenSourceRect(uMax, vMax, activeCrop, pp.Zoom, focus), followAt(sourceTPrev), prevCoverBoxAR)
	cropCut := ScreenSourceRect(uMax, vMax, activeCrop, 1, p.Focus)
	var flatCut [4]float32
	if follow {
		flatCut = cropCut
	} else {
		flatCut = cover(cropCut, nil)
	}
	cut := flatCut
	if fillTilt {
		cut = cutRef
	}
	windowCut := cover(cropCut, followAt(sourceT))
	shown := func(i int) float32 {
		return (cropCut[i+2] - cropCut[i]) / maxF(windowCut[i+2]-windowCut[i], 1e-6)
	}
	screenUnit := ScreenUnitPx([2]float32{sBase[2] * rw * shown(0), sBase[3] * rh * shown(1)}, paddingScale)

	var impact [3]float32
	var press float32
	if sc != nil && parallaxTrack != nil && sc.Cursor.ClickImpact {
		impact, press = ClickImpactAt(sc, cfg, &lp, parallaxTrack, sourceT, cut, [2]float32{uMax, vMax})
	}
	flatPress := press * (1 - regions.TiltGate(zoomTilt)) * (1 - zoomCamera)
	pressed := func(b [4]float32) [4]float32 {
		k := 1 / (1 - camera.Press*flatPress)
		return [4]float32{
			b[0] + b[2]*(1-k)*0.5,
			b[1] + b[3]*(1-k)*0.5,
			b[2] * k,
			b[3] * k,
		}
	}
	pose := func(weight float32, aim, orbit [2]float32, zoomVal float32) camera.CameraPose {
		if fillTilt {
			return camera.CameraPose{
				Weight: weight,
				Aim:    [2]float32{0.5, 0.5},
				Orbit:  FocusInCut(uMax, vMax, activeCrop, orbit, cropCut),
				Zoom:   1,
				Press:  press,
			}
		}
		return camera.CameraPose{
			Weight: weight,
			Aim:    FocusInCut(uMax, vMax, activeCrop, aim, cut),
			Orbit:  FocusInCut(uMax, vMax, activeCrop, orbit, cut),
			Zoom:   zoomVal,
			Press:  press,
		}
	}
	var camPtr *camera.CameraPose
	if zoomCamera > 0 {
		c := pose(zoomCamera, zoomAim, zoomOrbit, p.Zoom)
		camPtr = &c
	}
	var camPrevPtr *camera.CameraPose
	if zoomCameraPrev > 0 {
		c := pose(zoomCameraPrev, zoomAimPrev, zoomOrbitPrev, pp.Zoom)
		camPrevPtr = &c
	}
	var focusPlane [2]float32
	if camPtr != nil {
		if fillTilt {
			focusPlane = FocusInCut(uMax, vMax, activeCrop, zoomOrbit, cut)
		} else {
			focusPlane = camPtr.Orbit
		}
	} else {
		focusPlane = FocusInCut(uMax, vMax, activeCrop, p.Focus, cut)
	}
	sDst := pressed(RemapBox(sBase, cutRef, cut))
	cutNorm := [4]float32{
		cutRef[0] / maxF(uMax, 1e-6),
		cutRef[1] / maxF(vMax, 1e-6),
		cutRef[2] / maxF(uMax, 1e-6),
		cutRef[3] / maxF(vMax, 1e-6),
	}
	zoomRotationDyn := zoom.DynamicTilt(sourceT, parallaxTrack, cutNorm, zoomTilt, impact)
	sDstPrev := pressed(RemapBox(sBasePrev, cutRefPrev, cut))

	var wDst, wDstPrev [4]float32
	if appWebcamRect != nil {
		wDst = scaleAnchored(p.Webcam.Dst, webcamSizeScale)
		wDstPrev = scaleAnchored(pp.Webcam.Dst, webcamSizeScalePrev)
	} else {
		wDst = fitCamAspect(scaleCornerBR(p.Webcam.Dst, webcamSizeScale))
		wDstPrev = fitCamAspect(scaleCornerBR(pp.Webcam.Dst, webcamSizeScalePrev))
	}
	fullscreenDst := func(dst [4]float32, progress float32) [4]float32 {
		if progress <= 0 {
			return dst
		}
		l := func(a, b float32) float32 { return a + (b-a)*progress }
		return [4]float32{l(dst[0], 0), l(dst[1], 0), l(dst[2], 1), l(dst[3], 1)}
	}
	wNominalMin := minF(wDst[2]*rw, wDst[3]*rh)
	wDst = fullscreenDst(wDst, camProgress)
	wDstPrev = fullscreenDst(wDstPrev, camProgressPrev)
	frameMinPx := minF(rw, rh)
	sPx := [2]float32{sDst[2] * rw, sDst[3] * rh}

	var appScreenRadiusFrac *float32
	if sampled != nil {
		appScreenRadiusFrac = sampled.Layout.ScreenRadiusFrac
	} else if sc != nil {
		appScreenRadiusFrac = sc.Layout.ScreenRadiusFrac
	}
	var sceneRoundnessFrac *float32
	if sc != nil {
		sceneRoundnessFrac = &sc.Effects.RoundnessFrac
	}
	radiusFor := func(sPx [2]float32, appRadius *float32) float32 {
		if !cfg.Rounded {
			return 0
		}
		if frameKind != scene.FrameNone {
			t := float32(0)
			if sc != nil {
				t = RoundnessSliderPosition(sc)
			}
			return t * FrameRoundnessCap(frameKind) * FrameUnitPx(sPx, [2]float32{rw, rh})
		}
		if appRadius != nil {
			return *appRadius * minF(sPx[0], sPx[1])
		}
		if sceneRoundnessFrac != nil {
			return *sceneRoundnessFrac * screenUnit
		}
		return p.Screen.Radius * lp.RadiusScale
	}
	outerRadiusOf := func(sPx [2]float32) float32 {
		target := radiusFor(sPx, appScreenRadiusFrac)
		if sampled != nil && sampled.FromLayout != nil {
			initial := radiusFor(sPx, sampled.FromLayout.ScreenRadiusFrac)
			return initial + (target-initial)*sampled.Progress
		}
		return target
	}
	sRadius := ScreenCornerRadiusPx(outerRadiusOf(sPx), sPx)

	var screenMask *ScreenMask
	if screenCover && !fillTilt {
		slotPx := [2]float32{sBase[2] * rw, sBase[3] * rh}
		coverMix := float32(1)
		if !keepScreenClip && sampled != nil {
			coverMix = sampled.ScreenCoverMix
		}
		slotRadius := ScreenCornerRadiusPx(outerRadiusOf(slotPx), slotPx)
		var rect [4]float32
		var radius float32
		if coverMix >= 1 {
			rect, radius = sBase, slotRadius
		} else if coverMix <= 0 {
			rect, radius = sDst, sRadius
		} else {
			rect, radius = Lerp4(sDst, sBase, coverMix), lerpF32(sRadius, slotRadius, coverMix)
		}
		screenMask = &ScreenMask{
			Rect:      rect,
			RadiusPx:  radius,
			SquareTop: frameKind == scene.FrameWindow,
		}
	}
	fPx, fRadius := sPx, sRadius
	if screenMask != nil {
		fPx = [2]float32{screenMask.Rect[2] * rw, screenMask.Rect[3] * rh}
		fRadius = screenMask.RadiusPx
	}
	var windowFrame *WindowFrame
	if frameMargins != nil {
		margins := *frameMargins
		l := margins[0] * fPx[0]
		t := margins[1] * fPx[1]
		b := margins[3] * fPx[1]
		top := ConcentricRadius(fRadius, l, t)
		if frameKind == scene.FrameWindow {
			top = ConcentricRadius(fRadius, l, b)
		}
		var radius [2]float32
		if shell, ok := DeviceShellRadius(frameKind); ok {
			u := FrameUnitPx(fPx, [2]float32{rw, rh})
			radius = [2]float32{shell[0] * u, shell[1] * u}
		} else {
			radius = [2]float32{top, ConcentricRadius(fRadius, l, b)}
		}
		windowFrame = &WindowFrame{Kind: frameKind, Dark: frameDark, Margins: margins, Radius: radius}
	}
	wPx := [2]float32{wDst[2] * rw, wDst[3] * rh}
	var appWebcamRadiusFrac *float32
	if sampled != nil {
		appWebcamRadiusFrac = sampled.Layout.WebcamRadiusFrac
	} else if sc != nil {
		appWebcamRadiusFrac = sc.Layout.WebcamRadiusFrac
	}
	radiusFactor := float32(0.12)
	switch lp.WebcamShape {
	case 1:
		radiusFactor = 0.5
	case 3:
		radiusFactor = 0.3
	}
	if appWebcamRadiusFrac != nil {
		radiusFactor = *appWebcamRadiusFrac
	}
	wRadius := shapeFade * wNominalMin * radiusFactor

	showScreen := false
	if !lp.HasWebcam {
		showScreen = true
	} else if camProgress < 1 {
		if sampled != nil {
			showScreen = sampled.Preset != "camera-only" || sampled.Progress < 1
		} else {
			showScreen = scenePreset == nil || *scenePreset != "camera-only"
		}
	}
	webcamShadowBase := float32(1)
	if sampled != nil {
		webcamShadowBase = sampled.WebcamShadow
	} else if scenePreset != nil {
		switch *scenePreset {
		case "dual-frame", "vertical-stack", "camera-only":
			webcamShadowBase = 0
		}
	}
	shadowSetting := float32(0.6)
	if sc != nil && sc.Effects.WebcamShadow != nil {
		shadowSetting = *sc.Effects.WebcamShadow
	}
	webcamShadow := webcamShadowBase * clamp(shadowSetting, 0, 1) / 0.6

	programmeT := frame / FPS
	if input.ProgrammeTime != nil {
		programmeT = *input.ProgrammeTime
	}
	return FrameGeometry{
		ScenePreset:      scenePreset,
		ShowScreen:       showScreen,
		WebcamShadow:     webcamShadow,
		MbTaps:           mbTaps,
		MbAmount:         mbAmount,
		SourceT:          sourceT,
		ProgrammeT:       programmeT,
		ZoomRotation:     zoomRotation,
		ZoomRotationDyn:  zoomRotationDyn,
		Camera:           camPtr,
		ZoomRotationPrev: zoomRotationPrev,
		CameraPrev:       camPrevPtr,
		PaddingScale:     paddingScale,
		Cut:              cut,
		ContentCut:       flatCut,
		FillTilt:         fillTilt,
		FocusPlane:       focusPlane,
		DepthOfField:     sc != nil && sc.Effects.DepthOfField,
		SDst:             sDst,
		SDstPrev:         sDstPrev,
		SAnn:             sBase,
		SRadius:          sRadius,
		FrameMinPx:       frameMinPx,
		ScreenUnitPx:     screenUnit,
		WDst:             wDst,
		WDstPrev:         wDstPrev,
		WPx:              wPx,
		WRadius:          wRadius,
		ShapeFade:        shapeFade,
		WindowFrame:      windowFrame,
		ScreenMask:       screenMask,
		ScreenTurn:       screenTurn,
		ScreenUVMax:      [2]float32{uMax, vMax},
	}
}
