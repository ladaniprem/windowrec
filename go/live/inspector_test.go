package live

import "testing"

func TestInspectorParamsDefaultsAndSetters(t *testing.T) {
	p := DefaultInspectorParams()
	if p.BgBlur != 0 || p.BgColor != ([4]float32{0.1, 0.11, 0.14, 1}) || p.ShadowScale != 1 ||
		p.RadiusScale != 1 || p.MblurTaps != 8 || p.Padding != 0 || p.WebcamSizeScale != 1 ||
		p.WebcamMirror || p.WebcamShape != 3 || !p.CursorShow || p.CursorSizeScale != 1 ||
		p.CursorBounceScale != 1 || p.CursorSmoothing != 0 || p.CursorMotionBlur != 0 ||
		p.CursorModel3d || p.CursorAutoHide {
		t.Errorf("defaults wrong: %+v", p)
	}
	p.SetParamBool("webcamMirror", true)
	p.SetParamBool("cursorShow", false)
	p.SetParamBool("cursorAutoHide", true)
	p.SetParamBool("cursorModel3d", true)
	p.SetParamBool("unknown", true)
	if !p.WebcamMirror || p.CursorShow || !p.CursorAutoHide || !p.CursorModel3d {
		t.Errorf("bool setters = %+v", p)
	}
	p.SetParamNum("shadow", -3)
	p.SetParamNum("roundness", 2.5)
	p.SetParamNum("motionBlur", 0.5)
	p.SetParamNum("padding", 2)
	p.SetParamNum("backgroundBlur", -1)
	p.SetParamNum("webcamSize", 0.01)
	p.SetParamNum("cursorSize", -1)
	p.SetParamNum("cursorClickBounce", 3)
	p.SetParamNum("cursorSmoothing", 2)
	p.SetParamNum("cursorMotionBlur", -2)
	p.SetParamNum("unknown", 99)
	if p.ShadowScale != 0 || p.RadiusScale != 2.5 || p.MblurTaps != 9 || p.Padding != 1 ||
		p.BgBlur != 0 || p.WebcamSizeScale != 0.05 || p.CursorSizeScale != 0 ||
		p.CursorBounceScale != 3 || p.CursorSmoothing != 1 || p.CursorMotionBlur != 0 {
		t.Errorf("num setters = %+v", p)
	}
	p.SetParamStr("backgroundColor", " #ff0080 ")
	if p.BgColor != ([4]float32{1, 0, 128.0 / 255, 1}) {
		t.Errorf("bg color = %v", p.BgColor)
	}
	before := p.BgColor
	p.SetParamStr("backgroundColor", "nope")
	if p.BgColor != before {
		t.Error("invalid color must not change bg color")
	}
	p.SetParamStr("webcamShape", "circle")
	if p.WebcamShape != 1 {
		t.Errorf("webcam shape = %d want 1", p.WebcamShape)
	}
	p.SetParamStr("unknown", "x")
}
