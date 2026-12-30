package live

import "windowrec.local/compositor/framegeometry"

// InspectorParams mirrors live.rs's live inspector parameters.
type InspectorParams struct {
	BgBlur            float32
	BgColor           [4]float32
	ShadowScale       float32
	RadiusScale       float32
	MblurTaps         uint32
	Padding           float32
	WebcamSizeScale   float32
	WebcamMirror      bool
	WebcamShape       uint32
	CursorShow        bool
	CursorSizeScale   float32
	CursorBounceScale float32
	CursorSmoothing   float32
	CursorMotionBlur  float32
	CursorModel3d     bool
	CursorAutoHide    bool
}

// DefaultInspectorParams returns the default inspector state.
func DefaultInspectorParams() InspectorParams {
	return InspectorParams{
		BgBlur:            0,
		BgColor:           [4]float32{0.10, 0.11, 0.14, 1.0},
		ShadowScale:       1,
		RadiusScale:       1,
		MblurTaps:         8,
		Padding:           0,
		WebcamSizeScale:   1,
		WebcamMirror:      false,
		WebcamShape:       3,
		CursorShow:        true,
		CursorSizeScale:   1,
		CursorBounceScale: 1,
		CursorSmoothing:   0,
		CursorMotionBlur:  0,
		CursorModel3d:     false,
		CursorAutoHide:    false,
	}
}

// SetParamBool updates a boolean inspector param; unknown keys are ignored.
func (p *InspectorParams) SetParamBool(key string, value bool) {
	switch key {
	case "webcamMirror":
		p.WebcamMirror = value
	case "cursorShow":
		p.CursorShow = value
	case "cursorAutoHide":
		p.CursorAutoHide = value
	case "cursorModel3d":
		p.CursorModel3d = value
	}
}

func clampF64(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// SetParamNum updates a slider inspector param with the Rust clamps/mapping.
func (p *InspectorParams) SetParamNum(key string, value float64) {
	v := float32(value)
	switch key {
	case "shadow":
		if v < 0 {
			v = 0
		}
		p.ShadowScale = v
	case "roundness":
		if v < 0 {
			v = 0
		}
		p.RadiusScale = v
	case "motionBlur":
		p.MblurTaps = uint32(roundF64(1.0 + clampF64(value, 0, 1)*15.0))
	case "padding":
		p.Padding = float32(clampF64(value, 0, 1))
	case "backgroundBlur":
		p.BgBlur = float32(clampF64(value, 0, 1))
	case "webcamSize":
		if v < 0.05 {
			v = 0.05
		}
		p.WebcamSizeScale = v
	case "cursorSize":
		if v < 0 {
			v = 0
		}
		p.CursorSizeScale = v
	case "cursorClickBounce":
		if v < 0 {
			v = 0
		}
		p.CursorBounceScale = v
	case "cursorSmoothing":
		p.CursorSmoothing = float32(clampF64(value, 0, 1))
	case "cursorMotionBlur":
		p.CursorMotionBlur = float32(clampF64(value, 0, 1))
	}
}

// SetParamStr updates a string-selection inspector param.
func (p *InspectorParams) SetParamStr(key, value string) {
	switch key {
	case "backgroundColor":
		if c, ok := ParseHexColor(value); ok {
			p.BgColor = c
		}
	case "webcamShape":
		p.WebcamShape = framegeometry.WebcamShapeCode(value)
	}
}

func roundF64(v float64) float64 {
	if v < 0 {
		return float64(int64(v - 0.5))
	}
	return float64(int64(v + 0.5))
}
