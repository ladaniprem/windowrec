package gif

import (
	"errors"
	"io"
)

// EncodedImage is one GIF image: LZW payload, local palette and placement.
type EncodedImage struct {
	Lzw         []byte
	PaletteRGB  []byte
	Rect        Rect
	Transparent bool
}

// UnchangedImage is one transparent pixel that carries only a delay.
func UnchangedImage(paletteRGB []byte) EncodedImage {
	var lzw []byte
	LzwCompress([]byte{TransparentIndex}, 8, &lzw)
	return EncodedImage{
		Lzw:         lzw,
		PaletteRGB:  paletteRGB,
		Rect:        FullRect(1, 1),
		Transparent: true,
	}
}

// HeldDelay is an image plus the delay it gathered.
type HeldDelay struct {
	Image   EncodedImage
	DelayCS uint16
}

// DelayHold holds the last image so delays from unchanged frames merge into it.
type DelayHold struct {
	held *HeldDelay
}

// Push takes the next output frame (nil when it changed nothing) with its delay,
// returning the previous image once its delay is complete.
func (d *DelayHold) Push(image *EncodedImage, delayCS uint16) *HeldDelay {
	if image == nil {
		if d.held == nil {
			return nil
		}
		if sum := uint32(d.held.DelayCS) + uint32(delayCS); sum <= 65535 {
			d.held.DelayCS = uint16(sum)
			return nil
		}
		// Longest GIF delay reached: emit the held image and carry the rest on a
		// transparent 1x1 pixel.
		old := *d.held
		carrier := UnchangedImage(append([]byte{}, old.Image.PaletteRGB...))
		d.held = &HeldDelay{Image: carrier, DelayCS: delayCS}
		return &old
	}
	old := d.held
	copied := *image
	d.held = &HeldDelay{Image: copied, DelayCS: delayCS}
	return old
}

// Finish returns the last image with all delays it gathered.
func (d *DelayHold) Finish() *HeldDelay {
	return d.held
}

// GifWriter writes GIF89a bytes: header, optional Netscape loop, frames, trailer.
type GifWriter struct {
	w        io.Writer
	width    uint16
	height   uint16
	finished bool
}

// NewGifWriter validates dimensions and prepares a writer.
func NewGifWriter(w io.Writer, width, height uint16) (*GifWriter, error) {
	if width == 0 || height == 0 {
		return nil, errors.New("gif: dimensions must be > 0")
	}
	return &GifWriter{w: w, width: width, height: height}, nil
}

// WriteHeader writes GIF89a + Logical Screen Descriptor (no global colour table).
func (g *GifWriter) WriteHeader() error {
	if _, err := g.w.Write([]byte("GIF89a")); err != nil {
		return err
	}
	var hdr [7]byte
	hdr[0] = byte(g.width)
	hdr[1] = byte(g.width >> 8)
	hdr[2] = byte(g.height)
	hdr[3] = byte(g.height >> 8)
	hdr[4] = 0b0_111_0_000
	if _, err := g.w.Write(hdr[:]); err != nil {
		return err
	}
	return nil
}

// WriteNetscapeLoop writes the Netscape 2.0 application extension loop block.
func (g *GifWriter) WriteNetscapeLoop(loopCount uint16) error {
	var buf []byte
	buf = append(buf, 0x21, 0xFF, 0x0B)
	buf = append(buf, "NETSCAPE2.0"...)
	buf = append(buf, 0x03, 0x01, byte(loopCount), byte(loopCount>>8), 0x00)
	_, err := g.w.Write(buf)
	return err
}

// WriteFrame writes the Graphics Control Extension, Image Descriptor, local
// colour table and LZW sub-blocks for one image.
func (g *GifWriter) WriteFrame(image EncodedImage, delayCS uint16) error {
	transparentFlag := byte(0)
	transparentIndex := byte(0)
	if image.Transparent {
		transparentFlag = 1
		transparentIndex = TransparentIndex
	}
	gce := []byte{
		0x21, 0xF9, 0x04,
		0b000_001_0_0 | transparentFlag,
		byte(delayCS), byte(delayCS >> 8),
		transparentIndex,
		0x00,
	}
	if _, err := g.w.Write(gce); err != nil {
		return err
	}
	desc := []byte{
		0x2C,
		byte(image.Rect.Left), byte(image.Rect.Left >> 8),
		byte(image.Rect.Top), byte(image.Rect.Top >> 8),
		byte(image.Rect.Width), byte(image.Rect.Width >> 8),
		byte(image.Rect.Height), byte(image.Rect.Height >> 8),
		0b1_0_0_00_111,
	}
	if _, err := g.w.Write(desc); err != nil {
		return err
	}
	if _, err := g.w.Write(image.PaletteRGB); err != nil {
		return err
	}
	if _, err := g.w.Write([]byte{8}); err != nil {
		return err
	}
	if err := WriteSubBlocks(g.w, image.Lzw); err != nil {
		return err
	}
	_, err := g.w.Write([]byte{0x00})
	return err
}

// Finish writes the trailer once and flushes if the writer supports it.
func (g *GifWriter) Finish() error {
	if g.finished {
		return nil
	}
	g.finished = true
	if _, err := g.w.Write([]byte{0x3B}); err != nil {
		return err
	}
	if f, ok := g.w.(interface{ Flush() error }); ok {
		return f.Flush()
	}
	return nil
}

// Close writes the trailer when finish was not called (Go equivalent of Drop).
func (g *GifWriter) Close() error {
	return g.Finish()
}

// WriteSubBlocks writes data as GIF sub-blocks (<=255 bytes each), without the
// terminating 0x00 (callers write that after the image data).
func WriteSubBlocks(w io.Writer, data []byte) error {
	for pos := 0; pos < len(data); {
		chunk := len(data) - pos
		if chunk > 255 {
			chunk = 255
		}
		if _, err := w.Write([]byte{byte(chunk)}); err != nil {
			return err
		}
		if _, err := w.Write(data[pos : pos+chunk]); err != nil {
			return err
		}
		pos += chunk
	}
	return nil
}

// LzwCompress appends the GIF89a LZW variant of indices at minCodeSize to out.
func LzwCompress(indices []byte, minCodeSize uint8, out *[]byte) {
	clearCode := uint16(1) << minCodeSize
	eoiCode := clearCode + 1
	initialCodeSize := minCodeSize + 1

	table := make(map[uint32]uint16)
	codeSize := initialCodeSize
	nextCode := eoiCode + 1
	var bitBuffer uint32
	var bitsInBuffer uint8

	emit := func(code uint16) {
		bitBuffer |= uint32(code) << bitsInBuffer
		bitsInBuffer += codeSize
		for bitsInBuffer >= 8 {
			*out = append(*out, byte(bitBuffer&0xFF))
			bitBuffer >>= 8
			bitsInBuffer -= 8
		}
	}

	emit(clearCode)
	if len(indices) == 0 {
		emit(eoiCode)
		if bitsInBuffer > 0 {
			*out = append(*out, byte(bitBuffer))
		}
		return
	}
	prefix := uint16(indices[0])
	for _, k := range indices[1:] {
		key := uint32(prefix)<<8 | uint32(k)
		if code, ok := table[key]; ok {
			prefix = code
			continue
		}
		emit(prefix)
		if nextCode <= 4095 {
			table[key] = nextCode
			nextCode++
			// Bump one entry after the table outgrows the code size: the
			// decoder's table lags the encoder's by one entry.
			if codeSize < 12 && nextCode == (uint16(1)<<codeSize)+1 {
				codeSize++
			}
		} else {
			emit(clearCode)
			clear(table)
			codeSize = initialCodeSize
			nextCode = eoiCode + 1
		}
		prefix = uint16(k)
	}
	emit(prefix)
	emit(eoiCode)
	if bitsInBuffer > 0 {
		*out = append(*out, byte(bitBuffer))
	}
}
