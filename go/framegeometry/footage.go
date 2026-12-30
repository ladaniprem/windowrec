package framegeometry

// FootageQuad is the projected screen quad in output uv coordinates.
type FootageQuad struct {
	Corners    [4][2]float32 // TL, TR, BR, BL
	Projective bool
}
