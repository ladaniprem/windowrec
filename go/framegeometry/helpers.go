package framegeometry

import (
	"math"
	"strconv"
	"strings"

	"windowrec.local/compositor/scene"
)

const (
	OutW                   = 1920
	OutH                   = 1080
	FPS                    = 60.0
	ShadowTuningRefPx      = 1080.0
	WindowFrameBarFrac     = 0.04
	WindowFrameLineFrac    = 0.0012
	DevBezelLaptop         = 0.0356
	DevBezelLaptopBottom   = 0.0409
	DevBezelMonitor        = 0.0178
	DevBezelPhone          = 0.014
	DevRim                 = 0.0053
	RoundnessSliderMaxPx   = 64.0
	WallpaperMotionPeriodS = 120.0
)

// DecodeDataURI decodes a base64 data URI, ignoring non-alphabet chars.
func DecodeDataURI(uri string) []byte {
	rest, ok := strings.CutPrefix(uri, "data:")
	if !ok {
		return nil
	}
	comma := strings.Index(rest, ",")
	if comma < 0 || !strings.Contains(rest[:comma], "base64") {
		return nil
	}
	payload := rest[comma+1:]
	sextet := func(c byte) (uint32, bool) {
		switch {
		case c >= 'A' && c <= 'Z':
			return uint32(c - 'A'), true
		case c >= 'a' && c <= 'z':
			return uint32(c-'a') + 26, true
		case c >= '0' && c <= '9':
			return uint32(c-'0') + 52, true
		case c == '+':
			return 62, true
		case c == '/':
			return 63, true
		default:
			return 0, false
		}
	}
	out := make([]byte, 0, len(payload)/4*3)
	var acc, bits uint32
	for i := 0; i < len(payload); i++ {
		v, ok := sextet(payload[i])
		if !ok {
			continue
		}
		acc = (acc << 6) | v
		bits += 6
		if bits >= 8 {
			bits -= 8
			out = append(out, byte(acc>>bits))
		}
	}
	return out
}

// ParseHex parses CSS hex (#rgb/#rrggbb) and rgb()/rgba() colors into RGBA 0..1.
func ParseHex(s string) ([4]float32, bool) {
	trimmed := strings.TrimSpace(s)
	if strings.EqualFold(trimmed, "transparent") {
		return [4]float32{0, 0, 0, 0}, true
	}
	if inner, ok := StripColorFn(trimmed, "rgba"); ok {
		return ParseRGBComponents(inner)
	}
	if inner, ok := StripColorFn(trimmed, "rgb"); ok {
		return ParseRGBComponents(inner)
	}
	h := strings.TrimLeft(trimmed, "#")
	for i := 0; i < len(h); i++ {
		if h[i] >= 0x80 {
			return [4]float32{}, false
		}
	}
	var r, g, b uint64
	switch len(h) {
	case 3:
		vals := make([]uint64, 3)
		for i := 0; i < 3; i++ {
			v, err := strconv.ParseUint(h[i:i+1], 16, 8)
			if err != nil {
				return [4]float32{}, false
			}
			vals[i] = v * 17
		}
		r, g, b = vals[0], vals[1], vals[2]
	case 6:
		var err error
		if r, err = strconv.ParseUint(h[0:2], 16, 8); err != nil {
			return [4]float32{}, false
		}
		if g, err = strconv.ParseUint(h[2:4], 16, 8); err != nil {
			return [4]float32{}, false
		}
		if b, err = strconv.ParseUint(h[4:6], 16, 8); err != nil {
			return [4]float32{}, false
		}
	default:
		return [4]float32{}, false
	}
	return [4]float32{float32(r) / 255, float32(g) / 255, float32(b) / 255, 1}, true
}

// StripColorFn returns the trimmed contents of fn(...), or ok=false.
func StripColorFn(s, name string) (string, bool) {
	if len(s) < len(name) || !strings.EqualFold(s[:len(name)], name) {
		return "", false
	}
	after := s[len(name):]
	if !strings.HasPrefix(after, "(") || !strings.HasSuffix(after, ")") {
		return "", false
	}
	inner := strings.TrimSpace(after[1 : len(after)-1])
	if inner == "" {
		return "", false
	}
	return inner, true
}

// ParseRGBComponents parses "r, g, b" or "r, g, b, a".
func ParseRGBComponents(s string) ([4]float32, bool) {
	parts := strings.Split(s, ",")
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
	}
	var rgb []string
	alpha := float32(1)
	switch len(parts) {
	case 3:
		rgb = parts
	case 4:
		a, ok := ParseColorChannel(parts[3], 1)
		if !ok {
			return [4]float32{}, false
		}
		rgb, alpha = parts[:3], a
	default:
		return [4]float32{}, false
	}
	var out [4]float32
	for i := 0; i < 3; i++ {
		v, ok := ParseColorChannel(rgb[i], 255)
		if !ok {
			return [4]float32{}, false
		}
		out[i] = v
	}
	out[3] = alpha
	return out, true
}

// ParseColorChannel parses a 0..max channel and normalizes it.
func ParseColorChannel(raw string, max float32) (float32, bool) {
	n, err := strconv.ParseFloat(strings.TrimSpace(raw), 32)
	if err != nil {
		return 0, false
	}
	f := float32(n)
	if math.IsNaN(float64(f)) || math.IsInf(float64(f), 0) || f < 0 || f > max {
		return 0, false
	}
	return f / max, true
}

func clamp(v, lo, hi float32) float32 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func finiteOr(v, fallback float32) float32 {
	if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
		return fallback
	}
	return v
}

// NormalizedCrop returns the crop as [x0,y0,x1,y1] fractions, or full image.
func NormalizedCrop(crop *scene.SceneCrop) [4]float32 {
	if crop == nil {
		return [4]float32{0, 0, 1, 1}
	}
	if math.IsNaN(float64(crop.X)) || math.IsNaN(float64(crop.Y)) ||
		math.IsNaN(float64(crop.Width)) || math.IsNaN(float64(crop.Height)) ||
		math.IsInf(float64(crop.X), 0) || math.IsInf(float64(crop.Y), 0) ||
		math.IsInf(float64(crop.Width), 0) || math.IsInf(float64(crop.Height), 0) {
		return [4]float32{0, 0, 1, 1}
	}
	x0 := clamp(crop.X, 0, 1)
	y0 := clamp(crop.Y, 0, 1)
	x1 := clamp(crop.X+crop.Width, x0, 1)
	y1 := clamp(crop.Y+crop.Height, y0, 1)
	if x1 > x0 && y1 > y0 {
		return [4]float32{x0, y0, x1, y1}
	}
	return [4]float32{0, 0, 1, 1}
}

// ScreenSourceRect is the source rect after crop then zoom, in texture UV.
func ScreenSourceRect(uMax, vMax float32, crop *scene.SceneCrop, zoom float32, focus [2]float32) [4]float32 {
	n := NormalizedCrop(crop)
	x0, y0, x1, y1 := n[0], n[1], n[2], n[3]
	cu0, cv0, cu1, cv1 := x0*uMax, y0*vMax, x1*uMax, y1*vMax
	cw, ch := cu1-cu0, cv1-cv0
	if math.IsNaN(float64(zoom)) || math.IsInf(float64(zoom), 0) || zoom < 1 {
		zoom = 1
	}
	fx := clamp(finiteOr(focus[0], 0.5), 0, 1)
	fy := clamp(finiteOr(focus[1], 0.5), 0, 1)
	hu, hv := cw/(2*zoom), ch/(2*zoom)
	su0 := clamp(cu0+fx*cw-hu, cu0, float32(math.Max(float64(cu1-2*hu), float64(cu0))))
	sv0 := clamp(cv0+fy*ch-hv, cv0, float32(math.Max(float64(cv1-2*hv), float64(cv0))))
	return [4]float32{su0, sv0, su0 + 2*hu, sv0 + 2*hv}
}

// RemapBox maps cut through the cutRef -> base mapping (zoom-out box correction, #179).
func RemapBox(base, cutRef, cut [4]float32) [4]float32 {
	rw := cutRef[2] - cutRef[0]
	rh := cutRef[3] - cutRef[1]
	if !(rw > 1e-6 && rh > 1e-6) {
		return base
	}
	return [4]float32{
		base[0] + base[2]*(cut[0]-cutRef[0])/rw,
		base[1] + base[3]*(cut[1]-cutRef[1])/rh,
		base[2] * (cut[2] - cut[0]) / rw,
		base[3] * (cut[3] - cut[1]) / rh,
	}
}

// FocusInCut maps the zoom focus into drawn cut coordinates 0..1.
func FocusInCut(uMax, vMax float32, crop *scene.SceneCrop, focus [2]float32, cut [4]float32) [2]float32 {
	full := ScreenSourceRect(uMax, vMax, crop, 1, [2]float32{0.5, 0.5})
	u := full[0] + clamp(finiteOr(focus[0], 0.5), 0, 1)*(full[2]-full[0])
	v := full[1] + clamp(finiteOr(focus[1], 0.5), 0, 1)*(full[3]-full[1])
	local := func(x, a, b float32) float32 {
		if b-a > 1e-6 {
			return clamp((x-a)/(b-a), 0, 1)
		}
		return 0.5
	}
	return [2]float32{local(u, cut[0], cut[2]), local(v, cut[1], cut[3])}
}

// CoverCropUV returns the centered source sub-rect (UV) covering boxAR without stretching.
func CoverCropUV(visible, tex [2]float32, boxAR float32) [4]float32 {
	camW, camH := math.Max(float64(visible[0]), 1), math.Max(float64(visible[1]), 1)
	texW, texH := math.Max(float64(tex[0]), 1), math.Max(float64(tex[1]), 1)
	full := [4]float32{0, 0, float32(camW / texW), float32(camH / texH)}
	return CoverUVRect(full, tex, boxAR)
}

// WebcamSourceRect applies the user crop then a centered cover crop.
func WebcamSourceRect(visible, tex [2]float32, crop *scene.SceneCrop, boxAR float32) [4]float32 {
	uMax := float32(math.Max(float64(visible[0]), 1) / math.Max(float64(tex[0]), 1))
	vMax := float32(math.Max(float64(visible[1]), 1) / math.Max(float64(tex[1]), 1))
	return CoverUVRect(ScreenSourceRect(uMax, vMax, crop, 1, [2]float32{0.5, 0.5}), tex, boxAR)
}

// CoverUVRect shrinks a source UV rect around its center to cover boxAR.
func CoverUVRect(uv [4]float32, tex [2]float32, boxAR float32) [4]float32 {
	texW, texH := float32(math.Max(float64(tex[0]), 1)), float32(math.Max(float64(tex[1]), 1))
	wUV := float32(math.Max(float64(uv[2]-uv[0]), 1e-6))
	hUV := float32(math.Max(float64(uv[3]-uv[1]), 1e-6))
	wPx, hPx := wUV*texW, hUV*texH
	curAR := wPx / hPx
	if math.IsNaN(float64(boxAR)) || math.IsInf(float64(boxAR), 0) || boxAR <= 0 {
		boxAR = curAR
	}
	var newWPx, newHPx float32
	if boxAR >= curAR {
		newWPx, newHPx = wPx, wPx/boxAR
	} else {
		newWPx, newHPx = hPx*boxAR, hPx
	}
	newW, newH := newWPx/texW, newHPx/texH
	cx, cy := uv[0]+wUV*0.5, uv[1]+hUV*0.5
	return [4]float32{cx - newW*0.5, cy - newH*0.5, cx + newW*0.5, cy + newH*0.5}
}

// FollowCoverUVRect is CoverUVRect positioned around at (UV), clamped to uv.
func FollowCoverUVRect(uv [4]float32, tex [2]float32, boxAR float32, at [2]float32) [4]float32 {
	c := CoverUVRect(uv, tex, boxAR)
	hw, hh := 0.5*(c[2]-c[0]), 0.5*(c[3]-c[1])
	cx := math.Min(math.Max(float64(at[0]), float64(uv[0]+hw)), float64(uv[2]-hw))
	cy := math.Min(math.Max(float64(at[1]), float64(uv[1]+hh)), float64(uv[3]-hh))
	return [4]float32{float32(cx) - hw, float32(cy) - hh, float32(cx) + hw, float32(cy) + hh}
}

// DofPyramidLevels caps the pyramid at 5 levels and the source size.
func DofPyramidLevels(w, h uint32) uint32 {
	m := w
	if h > m {
		m = h
	}
	if m < 1 {
		m = 1
	}
	bits := uint32(0)
	for x := m; x > 0; x >>= 1 {
		bits++
	}
	return uint32(math.Min(5, float64(bits)))
}

// BackgroundBlurSteps maps amount 0..1 to (levels, spread) or ok=false at 0.
func BackgroundBlurSteps(amount float32) (int, float32, bool) {
	const radiusAtFull = 2.0 * 8.0 * 2.2
	if !(amount > 0.001) {
		return 0, 0, false
	}
	radius := float32(math.Min(float64(amount), 1)) * radiusAtFull
	var levels int
	switch {
	case radius <= 4:
		levels = 1
	case radius <= 12:
		levels = 2
	default:
		levels = 3
	}
	return levels, radius / float32(uint32(1)<<uint(levels)), true
}

// FrameUnitPx is the frame unit around a screen box.
func FrameUnitPx(sPx, renderPx [2]float32) float32 {
	rw := float32(math.Max(float64(renderPx[0]), 1))
	rh := float32(math.Max(float64(renderPx[1]), 1))
	return float32(math.Max(float64(sPx[0]/rw), float64(sPx[1]/rh))) * float32(math.Min(float64(rw), float64(rh)))
}

// ConcentricRadius is the outer radius concentric to inner radius r under borders bx/by.
func ConcentricRadius(r, bx, by float32) float32 {
	return float32(math.Max(float64(r), 0) + 0.5*float64(bx+by))
}

// RoundnessSliderPosition reads roundnessFrac as a 0..1 slider position.
func RoundnessSliderPosition(s *scene.Scene) float32 {
	return clamp(s.Effects.RoundnessFrac*ShadowTuningRefPx/RoundnessSliderMaxPx, 0, 1)
}

// ScreenUnitPx is the screen unit: content min side divided by padding scale.
func ScreenUnitPx(contentPx [2]float32, paddingScale float32) float32 {
	return float32(math.Min(float64(contentPx[0]), float64(contentPx[1])) / math.Max(float64(paddingScale), 1e-3))
}

// FrameRoundnessCap is the roundness range end per frame kind.
func FrameRoundnessCap(kind scene.SceneFrame) float32 {
	switch kind {
	case scene.FrameWindow, scene.FrameWindowLight, scene.FrameWindowDark:
		return 0.035
	case scene.FrameLaptop, scene.FrameMonitor:
		return 0.04
	case scene.FramePhone:
		return 0.08
	default:
		return 0
	}
}

// DeviceShellRadius is the fixed shell radii [top, bottom] in frame units, if any.
func DeviceShellRadius(kind scene.SceneFrame) ([2]float32, bool) {
	switch kind {
	case scene.FrameLaptop:
		return [2]float32{0.046, 0.0074}, true
	case scene.FrameMonitor:
		return [2]float32{0.0109, 0.0109}, true
	default:
		return [2]float32{}, false
	}
}

// DeviceBodyMargins is the body bezel [left, top, right, bottom] in frame units.
func DeviceBodyMargins(kind scene.SceneFrame) [4]float32 {
	var s, b float32
	switch kind {
	case scene.FrameLaptop:
		s, b = DevBezelLaptop, DevBezelLaptopBottom
	case scene.FramePhone:
		s, b = DevBezelPhone, DevBezelPhone
	case scene.FrameMonitor:
		s, b = DevBezelMonitor, DevBezelMonitor
	default:
		return [4]float32{}
	}
	return [4]float32{s + DevRim, s + DevRim, s + DevRim, b + DevRim}
}

// ScreenCornerRadiusPx bounds the screen corner radius to half the short side.
func ScreenCornerRadiusPx(r float32, sPx [2]float32) float32 {
	return float32(math.Max(float64(math.Min(float64(r), 0.5*math.Min(float64(sPx[0]), float64(sPx[1])))), 0))
}

// WindowFrameMargins is the flat window chrome margins in fractions of screen size.
func WindowFrameMargins(sPx [2]float32, u float32) [4]float32 {
	bar, line := WindowFrameBarFrac*u, WindowFrameLineFrac*u
	sw := float32(math.Max(float64(sPx[0]), 1))
	sh := float32(math.Max(float64(sPx[1]), 1))
	return [4]float32{line / sw, bar / sh, line / sw, line / sh}
}

// DeviceFrameMargins is the device body margins in fractions of screen size.
func DeviceFrameMargins(kind scene.SceneFrame, sPx [2]float32, u float32) [4]float32 {
	sw := float32(math.Max(float64(sPx[0]), 1))
	sh := float32(math.Max(float64(sPx[1]), 1))
	m := DeviceBodyMargins(kind)
	return [4]float32{m[0] * u / sw, m[1] * u / sh, m[2] * u / sw, m[3] * u / sh}
}

// AnnotationDstIn maps an annotation box inside anchor.
func AnnotationDstIn(anchor [4]float32, x, y, w, h float32) [4]float32 {
	return [4]float32{anchor[0] + x*anchor[2], anchor[1] + y*anchor[3], w * anchor[2], h * anchor[3]}
}

// WebcamIsReal reports a real webcam source (non-empty and distinct from screen).
func WebcamIsReal(webcamPath, screenPath string) bool {
	return strings.TrimSpace(webcamPath) != "" && !strings.EqualFold(webcamPath, screenPath)
}

// WebcamShapeCode maps shape names to webcam_shape codes (0/1/2/3).
func WebcamShapeCode(shape string) uint32 {
	switch shape {
	case "rectangle":
		return 0
	case "circle":
		return 1
	case "square":
		return 2
	default:
		return 3
	}
}
