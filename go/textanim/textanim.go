// Package textanim ports crates/compositor/src/text_anim.rs: annotation text
// entrance/exit animations. Same durations, easings and amplitudes as
// src/lib/annotationTextAnimation.ts (the DOM preview).
package textanim

import (
	"math"
	"unicode"
)

// AnimationReferenceHeight is the height the px offsets below are expressed
// at: callers scale them to the output, exactly like the font size.
const AnimationReferenceHeight float32 = 1080.0

// TextAnimationDurationMs is the entrance duration.
const TextAnimationDurationMs float32 = 700.0

// TextExitDurationMs is the automatic exit duration: the same curve played
// backwards and faster.
const TextExitDurationMs float32 = 300.0

// State is the animation state after some elapsed time.
type State struct {
	Opacity    float32
	Scale      float32
	TranslateX float32
	TranslateY float32
	// Horizontal fraction of the block revealed (typewriter, by text direction). 1 = all visible.
	Reveal float32
}

// Idle is the "nothing to animate" state — also used for an unknown or absent animation.
func Idle() State {
	return State{Opacity: 1, Scale: 1, Reveal: 1}
}

func clamp01(v float32) float32 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func easeOutCubic(v float32) float32 {
	t := clamp01(v)
	u := 1 - t
	return 1 - u*u*u
}

func easeOutBack(v float32) float32 {
	t := clamp01(v)
	const c1 float32 = 1.70158
	const c3 float32 = c1 + 1.0
	u := t - 1.0
	return 1.0 + c3*u*u*u + c1*u*u
}

func ramp(t, length float32) float32 {
	if length > 0 {
		return clamp01(t / length)
	}
	return 1.0
}

// TextAnimationState returns the state of animation at elapsedMs into an
// annotation whose total duration is regionMs.
//
// Entrance lasts TextAnimationDurationMs and exit lasts TextExitDurationMs,
// replaying the same curve backwards. A region shorter than both splits its
// time between them proportionally so the text reaches full state at the
// seam instead of being cut mid-entrance. "pulse" is an emphasis, not an
// entrance: it has no exit.
func TextAnimationState(animation string, elapsedMs, regionMs float32) State {
	name := animation
	if name == "" {
		name = "none"
	}
	if name == "none" {
		return Idle()
	}
	if regionMs < 0 {
		regionMs = 0
	}
	clampElapsed := func(v float32) float32 {
		if v < 0 {
			return 0
		}
		return v
	}
	var progress float32
	if name == "pulse" {
		progress = ramp(clampElapsed(elapsedMs), TextAnimationDurationMs)
	} else {
		share := min32(regionMs/(TextAnimationDurationMs+TextExitDurationMs), 1.0)
		enter := ramp(clampElapsed(elapsedMs), TextAnimationDurationMs*share)
		exit := ramp(regionMs-elapsedMs, TextExitDurationMs*share)
		progress = min32(enter, exit)
	}
	eased := easeOutCubic(progress)
	idle := Idle()
	switch name {
	case "fade":
		idle.Opacity = eased
		return idle
	case "rise":
		idle.Opacity = eased
		idle.TranslateY = (1.0 - eased) * 18.0
		return idle
	case "pop":
		idle.Opacity = eased
		idle.Scale = max32(easeOutBack(progress), 0.72)
		return idle
	case "slide-left":
		idle.Opacity = eased
		idle.TranslateX = (1.0 - eased) * -28.0
		return idle
	case "typewriter":
		idle.Reveal = progress
		return idle
	case "pulse":
		idle.Scale = 1.0 + float32(math.Sin(float64(progress*math.Pi)))*0.06
		return idle
	default:
		// An unknown name (a project newer than this binary) shows the text
		// as-is rather than hiding it.
		return Idle()
	}
}

// IsRTLText resolves the base direction from the first strong character
// (UAX #9 P2/P3). Isolated text does not determine direction; text without a
// strong character reveals left-to-right.
func IsRTLText(s string) bool {
	runes := []rune(s)
	for i := 0; i < len(runes); i++ {
		r := runes[i]
		// Skip isolated runs: LRI/RLI/FSI up to their matching PDI.
		if r == '\u2066' || r == '\u2067' || r == '\u2068' {
			depth := 1
			for i++; i < len(runes) && depth > 0; i++ {
				if runes[i] == '\u2066' || runes[i] == '\u2067' || runes[i] == '\u2068' {
					depth++
				} else if runes[i] == '\u2069' {
					depth--
				}
			}
			i--
			continue
		}
		if isSkipped(r) {
			continue
		}
		if isRTLStrong(r) {
			return true
		}
		if unicode.IsLetter(r) {
			return false
		}
		// Non-ASCII digits outside the Arabic-Indic blocks have bidi class L
		// (e.g. Devanagari digits), unlike ASCII digits (EN) or Arabic-Indic
		// digits (AN), which are not strong.
		if unicode.IsDigit(r) {
			asciiDigit := r >= '0' && r <= '9'
			arabicIndicDigit := (r >= 0x0660 && r <= 0x0669) || (r >= 0x06F0 && r <= 0x06F9)
			if !asciiDigit && !arabicIndicDigit {
				return false
			}
		}
	}
	return false
}

func isSkipped(r rune) bool {
	// BOM, zero-width and bidi formatting controls, isolate terminators.
	switch {
	case r == '\uFEFF', r >= '\u200B' && r <= '\u200F', r >= '\u202A' && r <= '\u202E',
		r >= '\u2060' && r <= '\u206F':
		return true
	}
	return unicode.Is(unicode.Mn, r) || unicode.Is(unicode.Me, r)
}

func isRTLStrong(r rune) bool {
	if unicode.Is(unicode.Hebrew, r) || unicode.Is(unicode.Arabic, r) {
		return true
	}
	// Other RTL scripts that may appear in annotation text.
	return r >= 0x0700 && r <= 0x074F || // Syriac
		r >= 0x0780 && r <= 0x07BF || // Thaana
		r >= 0x07C0 && r <= 0x07FF || // NKo
		r >= 0x1E900 && r <= 0x1E95F // Adlam
}

// RevealQuad computes (dst, src) rectangles for horizontal typewriter reveal,
// where dst is [x, y, w, h] and src is UV endpoints [u0, v0, u1, v1],
// revealing left to right for LTR and right to left for RTL.
func RevealQuad(ax, ay, aw, ah, reveal float32, isRTL bool) (dst, src [4]float32) {
	r := clamp01(reveal)
	if isRTL && r < 1.0 {
		offset := 1.0 - r
		return [4]float32{ax + aw*offset, ay, aw * r, ah},
			[4]float32{offset, 0.0, 1.0, 1.0}
	}
	return [4]float32{ax, ay, aw * r, ah},
		[4]float32{0.0, 0.0, r, 1.0}
}

func min32(a, b float32) float32 {
	if a < b {
		return a
	}
	return b
}

func max32(a, b float32) float32 {
	if a > b {
		return a
	}
	return b
}
