package gif

// FrameJob is one frame for an encoder worker: its pixels, the rectangle it
// redraws, and the palette to map it to.
type FrameJob struct {
	Index      uint64
	RGBA       []byte
	Rect       Rect
	Draw       []bool // nil for the first frame (drawn whole and opaque)
	PaletteRGB []byte
}

// EncodedFrame is a frame in output order.
type EncodedFrame struct {
	Index uint64
	Image *EncodedImage
}

// FrameEncoder reuses its scratch buffers across encoded frames.
type FrameEncoder struct {
	Width    uint32
	Dither   bool
	rectRGBA []byte
	indices  []byte
	errCur   []float32
	errNext  []float32
}

// NewFrameEncoder allocates the reusable scratch buffers.
func NewFrameEncoder(width, height uint32, dither bool) *FrameEncoder {
	n := int(width) * int(height)
	return &FrameEncoder{
		Width:    width,
		Dither:   dither,
		rectRGBA: make([]byte, 0, n*4),
		indices:  make([]byte, n),
		errCur:   make([]float32, int(width)*3),
		errNext:  make([]float32, int(width)*3),
	}
}

// Encode maps the job's changed rectangle to indices and LZW-compresses it.
func (e *FrameEncoder) Encode(job FrameJob) EncodedFrame {
	r := job.Rect
	stride, x0, y0 := int(e.Width), int(r.Left), int(r.Top)
	w, h := int(r.Width), int(r.Height)
	e.rectRGBA = e.rectRGBA[:0]
	for y := y0; y < y0+h; y++ {
		start := (y*stride + x0) * 4
		e.rectRGBA = append(e.rectRGBA, job.RGBA[start:start+w*4]...)
	}
	indices := e.indices[:w*h]
	if e.Dither {
		MapToIndicesDithered(job.PaletteRGB, e.rectRGBA, r.Width, r.Height,
			e.errCur[:w*3], e.errNext[:w*3], indices, job.Draw)
	} else {
		MapToIndices(job.PaletteRGB, e.rectRGBA, indices)
	}
	if job.Draw != nil {
		for i, drawn := range job.Draw {
			if !drawn && i < len(indices) {
				indices[i] = TransparentIndex
			}
		}
	}
	var lzw []byte
	LzwCompress(indices, 8, &lzw)
	image := EncodedImage{
		Lzw:         lzw,
		PaletteRGB:  job.PaletteRGB,
		Rect:        r,
		Transparent: job.Draw != nil,
	}
	return EncodedFrame{Index: job.Index, Image: &image}
}
