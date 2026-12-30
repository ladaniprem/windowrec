package scene

import (
	"bytes"
	"encoding/json"
	"fmt"
)

// ShaderEffectTarget is what a shader effect transforms.
type ShaderEffectTarget string

const (
	TargetImage ShaderEffectTarget = "image"
	TargetText  ShaderEffectTarget = "text"
	TargetBoth  ShaderEffectTarget = "both"
)

// ShaderParamType is the declared type of a shader parameter.
type ShaderParamType string

const (
	ParamNumber ShaderParamType = "number"
	ParamToggle ShaderParamType = "toggle"
	ParamColor  ShaderParamType = "color"
	ParamPoint  ShaderParamType = "point"
)

// SizeAlign returns (size, alignment) in bytes under WGSL uniform rules.
func (t ShaderParamType) SizeAlign() (int, int) {
	switch t {
	case ParamColor:
		return 16, 16
	case ParamPoint:
		return 8, 8
	default:
		return 4, 4
	}
}

// WGSL returns the WGSL type name for the parameter.
func (t ShaderParamType) WGSL() string {
	switch t {
	case ParamColor:
		return "vec4<f32>"
	case ParamPoint:
		return "vec2<f32>"
	default:
		return "f32"
	}
}

// ShaderParamDecl is one declared shader parameter.
type ShaderParamDecl struct {
	Name string          `json:"name"`
	Type ShaderParamType `json:"type"`
}

// ShaderParamValue is a number or a 2/4-float vector (serde untagged).
type ShaderParamValue struct {
	Scalar   float32
	Vector   []float32
	IsVector bool
}

// UnmarshalJSON accepts either a scalar or an array of floats.
func (v *ShaderParamValue) UnmarshalJSON(raw []byte) error {
	raw = bytes.TrimSpace(raw)
	if len(raw) > 0 && raw[0] == '[' {
		var arr []float32
		if err := json.Unmarshal(raw, &arr); err != nil {
			return err
		}
		v.Vector, v.IsVector = arr, true
		return nil
	}
	var f float32
	if err := json.Unmarshal(raw, &f); err != nil {
		return err
	}
	v.Scalar = f
	return nil
}

// Floats returns the value as components.
func (v ShaderParamValue) Floats() []float32 {
	if v.IsVector {
		return append([]float32{}, v.Vector...)
	}
	return []float32{v.Scalar}
}

// ShaderKeyframe is one keyframe of an animated parameter.
type ShaderKeyframe struct {
	AtSec  float32          `json:"atSec"`
	Value  ShaderParamValue `json:"value"`
	Bezier *[4]float32      `json:"bezier"`
	Spring *float32         `json:"spring"`
	Hold   bool             `json:"hold"`
}

// SceneShaderEffect is a shader-effect region fragment.
type SceneShaderEffect struct {
	ClipIndex         *int                        `json:"clipIndex"`
	StartSec          float64                     `json:"startSec"`
	EndSec            float64                     `json:"endSec"`
	ProgrammeStartSec *float64                    `json:"programmeStartSec"`
	ProgrammeEndSec   *float64                    `json:"programmeEndSec"`
	Target            ShaderEffectTarget          `json:"target"`
	Contract          uint32                      `json:"contract"`
	Code              string                      `json:"code"`
	Params            []ShaderParamDecl           `json:"params"`
	Values            map[string]ShaderParamValue `json:"values"`
	Animate           map[string][]ShaderKeyframe `json:"animate"`
	Image             *string                     `json:"image"`
}

// MarshalJSON ensures a default contract 1 when omitted, matching serde's default.
func (e *SceneShaderEffect) UnmarshalJSON(raw []byte) error {
	type alias SceneShaderEffect
	tmp := alias{Contract: 1, Target: TargetImage}
	if err := json.Unmarshal(raw, &tmp); err != nil {
		return err
	}
	*e = SceneShaderEffect(tmp)
	if e.Target == "" {
		e.Target = TargetImage
	}
	return nil
}

func (e SceneShaderEffect) String() string {
	return fmt.Sprintf("effect(%s, %.2f-%.2f)", e.Target, e.StartSec, e.EndSec)
}
