package textplate

// BlockRect is a CoreGraphics-style rect: origin at bottom-left, y up.
type BlockRect struct {
	Origin [2]float32
	Size   [2]float32
}

// CTAlignment maps CSS alignment to CTTextAlignment (0 left, 1 right, 2 center).
func CTAlignment(align string) uint8 {
	switch align {
	case "left":
		return 0
	case "right":
		return 1
	default:
		return 2
	}
}

func clampF32(v, lo, hi float32) float32 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func minF32(a, b float32) float32 {
	if a < b {
		return a
	}
	return b
}

func maxF32(a, b float32) float32 {
	if a > b {
		return a
	}
	return b
}

// BlockLayout computes the CoreText frame and fitted background plate rects in a
// box, given measured text dimensions. CoreGraphics coordinates: origin bottom-left.
func BlockLayout(boxW, boxH, textW, textH float32, align uint8, valign string, hasPlate bool, fontPx float32) (frame, plate BlockRect) {
	padX, padY := Padding(fontPx)
	availW := LayoutWidth(boxW, fontPx)
	const guard float32 = 1.0
	anchorPad := float32(0)
	if hasPlate {
		anchorPad = padY
	}
	slackY := maxF32(boxH-textH, 0)
	var top float32
	switch valign {
	case "top", "start":
		top = anchorPad
	case "bottom", "end":
		top = slackY - anchorPad
	default:
		top = slackY * 0.5
	}
	top = clampF32(top, 0, slackY)
	frameX := (boxW - availW) * 0.5
	frame = BlockRect{
		Origin: [2]float32{frameX, boxH - top - textH - guard},
		Size:   [2]float32{availW, textH + guard},
	}
	plateW := minF32(textW+padX*2, boxW)
	plateH := minF32(textH+padY*2, boxH)
	slackX := maxF32(boxW-plateW, 0)
	var plateX float32
	switch align {
	case 0:
		plateX = frameX - padX
	case 1:
		plateX = frameX + availW + padX - plateW
	default:
		plateX = slackX * 0.5
	}
	plateX = clampF32(plateX, 0, slackX)
	plateY := clampF32(boxH-top-textH-padY, 0, maxF32(boxH-plateH, 0))
	plate = BlockRect{
		Origin: [2]float32{plateX, plateY},
		Size:   [2]float32{plateW, plateH},
	}
	return frame, plate
}
