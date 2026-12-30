package main

/*
#include <stdlib.h>
*/
import "C"

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unsafe"
)

var loopBound = regexp.MustCompile(`for\s*\([^;]*;[^;]*<\s*([0-9]+)`)
var frameRead = regexp.MustCompile(`\bframe\s*\(`)

// stripComments removes // and /* */ comments and string literals for basic
// structural checks and cost scanning.
func stripWgsl(src string) string {
	var out strings.Builder
	runes := []rune(src)
	for i := 0; i < len(runes); {
		if i+1 < len(runes) && runes[i] == '/' && runes[i+1] == '/' {
			for i < len(runes) && runes[i] != '\n' {
				i++
			}
			continue
		}
		if i+1 < len(runes) && runes[i] == '/' && runes[i+1] == '*' {
			i += 2
			for i+1 < len(runes) && !(runes[i] == '*' && runes[i+1] == '/') {
				i++
			}
			if i+1 < len(runes) {
				i += 2
			}
			continue
		}
		if runes[i] == '"' {
			out.WriteRune(' ')
			i++
			for i < len(runes) && runes[i] != '"' {
				i++
			}
			if i < len(runes) {
				i++
			}
			continue
		}
		out.WriteRune(runes[i])
		i++
	}
	return out.String()
}

func checkShaderStatic(code, paramsJSON string, image bool) (errMsg, tier string, reads, iterations float64) {
	clean := stripWgsl(code)
	trimmed := strings.TrimSpace(clean)
	if trimmed == "" {
		return "shader effect is empty", "", 0, 0
	}
	// Balanced delimiter check (line/column of first imbalance).
	var stack []rune
	line, col := 1, 0
	for _, r := range clean {
		if r == '\n' {
			line++
			col = 0
			continue
		}
		col++
		if r == '{' || r == '(' || r == '[' {
			stack = append(stack, r)
		} else if r == '}' || r == ')' || r == ']' {
			if len(stack) == 0 {
				return fmt.Sprintf("unexpected '%c' at %d:%d", r, line, col), "", 0, 0
			}
			open := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			ok := (open == '{' && r == '}') || (open == '(' && r == ')') || (open == '[' && r == ']')
			if !ok {
				return fmt.Sprintf("mismatched '%c' at %d:%d", r, line, col), "", 0, 0
			}
		}
	}
	if len(stack) > 0 {
		return "unclosed delimiter in shader effect", "", 0, 0
	}
	if !strings.Contains(clean, "@fragment") || !regexp.MustCompile(`fn\s+frame\s*\(`).MatchString(clean) {
		return "effect must define @fragment fn frame(...) -> vec4<f32>", "", 0, 0
	}
	if !image && strings.Contains(clean, "image(") {
		return "`image` is unknown: this effect does not declare an image", "", 0, 0
	}
	// Validate that declared params reference sane types/names.
	if strings.TrimSpace(paramsJSON) != "" {
		var params []struct {
			Name string `json:"name"`
			Type string `json:"type"`
		}
		if err := json.Unmarshal([]byte(paramsJSON), &params); err != nil {
			return "invalid params declaration: " + err.Error(), "", 0, 0
		}
		for _, p := range params {
			if !regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`).MatchString(p.Name) {
				return "invalid parameter name: " + p.Name, "", 0, 0
			}
			switch p.Type {
			case "number", "color", "vec2", "vec3", "vec4", "bool":
			default:
				return "unknown parameter type: " + p.Type, "", 0, 0
			}
		}
	}
	feat := frameRead.FindAllString(clean, -1)
	reads = float64(len(feat))
	mul := 1.0
	bounds := loopBound.FindAllStringSubmatch(clean, -1)
	for _, m := range bounds {
		n, err := strconv.Atoi(m[1])
		if err == nil && n > 0 {
			mul *= float64(n)
			iterations += float64(n)
		}
	}
	if reads == 0 {
		reads = 1
	}
	reads *= mul
	switch {
	case reads <= 8:
		tier = "light"
	case reads <= 32:
		tier = "medium"
	case reads <= 128:
		tier = "heavy"
	default:
		tier = "very-heavy"
	}
	return "", tier, reads, iterations
}

//export WindowrecCheckShaderEffect
func WindowrecCheckShaderEffect(code, paramsJSON *C.char, image C.int) *C.char {
	c := ""
	p := ""
	if code != nil {
		c = C.GoString(code)
	}
	if paramsJSON != nil {
		p = C.GoString(paramsJSON)
	}
	errMsg, tier, reads, iterations := checkShaderStatic(c, p, image != 0)
	errMsg = strings.ReplaceAll(errMsg, "\n", " ")
	out := fmt.Sprintf("err=%s\ntier=%s\nreads=%g\niterations=%g\n", errMsg, tier, reads, iterations)
	return C.CString(out)
}

//export WindowrecFreeString
func WindowrecFreeString(p *C.char) {
	C.free(unsafe.Pointer(p))
}
