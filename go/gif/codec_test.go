package gif

import (
	"bytes"
	"testing"
)

func lzwDecompress(data []byte, minCodeSize uint8) []byte {
	clearCode := uint16(1) << minCodeSize
	eoiCode := clearCode + 1
	codeSize := minCodeSize + 1
	fresh := func() [][]byte {
		d := make([][]byte, 0, clearCode+2)
		for i := uint16(0); i < clearCode; i++ {
			d = append(d, []byte{byte(i)})
		}
		d = append(d, nil, nil)
		return d
	}
	dict := fresh()
	var out []byte
	var prev int = -1
	bitpos := 0
	totalBits := len(data) * 8
	for {
		if bitpos+int(codeSize) > totalBits {
			panic("truncated LZW stream")
		}
		var code uint16
		for i := 0; i < int(codeSize); i++ {
			bit := (data[(bitpos+i)/8] >> uint((bitpos+i)%8)) & 1
			code |= uint16(bit) << uint(i)
		}
		bitpos += int(codeSize)
		if code == clearCode {
			dict = fresh()
			codeSize = minCodeSize + 1
			prev = -1
			continue
		}
		if code == eoiCode {
			break
		}
		var entry []byte
		if int(code) < len(dict) {
			entry = append([]byte{}, dict[code]...)
		} else {
			if prev < 0 {
				panic("first code after clear must be a literal")
			}
			entry = append([]byte{}, dict[prev]...)
			entry = append(entry, dict[prev][0])
		}
		if len(entry) == 0 {
			panic("empty entry")
		}
		out = append(out, entry...)
		if prev >= 0 && len(dict) < 4096 {
			ne := append([]byte{}, dict[prev]...)
			ne = append(ne, entry[0])
			dict = append(dict, ne)
			if codeSize < 12 && len(dict) == 1<<codeSize {
				codeSize++
			}
		}
		prev = int(code)
	}
	return out
}

func assertLZWRoundTrip(t *testing.T, name string, pixels []byte) {
	t.Helper()
	var compressed []byte
	LzwCompress(pixels, 8, &compressed)
	decoded := lzwDecompress(compressed, 8)
	if len(decoded) != len(pixels) {
		t.Fatalf("%s: decoded %d pixels, want %d", name, len(decoded), len(pixels))
	}
	for i := range pixels {
		if decoded[i] != pixels[i] {
			t.Fatalf("%s: first mismatch at %d: got %d want %d", name, i, decoded[i], pixels[i])
		}
	}
}

func TestLZWCodesAndRoundTrips(t *testing.T) {
	// Leading clear code (256, 9 bits LSB-first) occupies byte 0 and bit 0 of byte 1.
	pixels := make([]byte, 200)
	for i := range pixels {
		pixels[i] = byte(i % 4)
	}
	var out []byte
	LzwCompress(pixels, 8, &out)
	if len(out) == 0 || out[0] != 0x00 || out[1]&0x01 != 0x01 {
		t.Errorf("leading clear bits = % x", out[:2])
	}
	assertLZWRoundTrip(t, "short run", pixels)

	// Empty input still emits clear + EOI.
	var empty []byte
	LzwCompress(nil, 8, &empty)
	if len(empty) == 0 || len(lzwDecompress(empty, 8)) != 0 {
		t.Errorf("empty stream = % x", empty)
	}
	// Large gradient crosses the 9->10->11 bit boundary.
	gradient := make([]byte, 200_000)
	for i := range gradient {
		gradient[i] = byte((i / 97) % 251)
	}
	assertLZWRoundTrip(t, "gradient-ish", gradient)
	// Deterministic pseudo-noise fills the table and forces clears.
	noise := make([]byte, DefaultGifWidth*DefaultGifHeight)
	seed := uint32(0x12345678)
	for i := range noise {
		seed = seed*1664525 + 1013904223
		noise[i] = byte(seed >> 24)
	}
	assertLZWRoundTrip(t, "noise", noise)
	// Degenerate shapes.
	uniform := bytes.Repeat([]byte{42}, 100_000)
	assertLZWRoundTrip(t, "uniform", uniform)
	alternating := make([]byte, 50_000)
	for i := range alternating {
		alternating[i] = byte(i % 2)
	}
	assertLZWRoundTrip(t, "alternating", alternating)
	assertLZWRoundTrip(t, "single pixel", []byte{7})
}

func opaqueImage(lzw []byte, width, height uint32) EncodedImage {
	return EncodedImage{
		Lzw:        lzw,
		PaletteRGB: make([]byte, PaletteColors*3),
		Rect:       FullRect(width, height),
	}
}

func TestGifWriterHeaderTrailerAndFrame(t *testing.T) {
	if _, err := NewGifWriter(&bytes.Buffer{}, 0, 2); err == nil {
		t.Error("zero width must fail")
	}
	var buf bytes.Buffer
	gw, err := NewGifWriter(&buf, 2, 2)
	if err != nil {
		t.Fatal(err)
	}
	if err := gw.WriteHeader(); err != nil {
		t.Fatal(err)
	}
	if err := gw.WriteNetscapeLoop(0); err != nil {
		t.Fatal(err)
	}
	var lzw []byte
	LzwCompress([]byte{0, 0, 0, 0}, 8, &lzw)
	if err := gw.WriteFrame(opaqueImage(lzw, 2, 2), 10); err != nil {
		t.Fatal(err)
	}
	if err := gw.Finish(); err != nil {
		t.Fatal(err)
	}
	// Finish is idempotent; Close after Finish adds no second trailer.
	_ = gw.Finish()
	_ = gw.Close()
	b := buf.Bytes()
	if string(b[:6]) != "GIF89a" {
		t.Errorf("magic = %q", b[:6])
	}
	if b[6] != 2 || b[7] != 0 || b[8] != 2 || b[9] != 0 {
		t.Errorf("dimensions = % x", b[6:10])
	}
	if b[10] != 0b0_111_0_000 || b[11] != 0 || b[12] != 0 {
		t.Errorf("header packed/background = % x", b[10:13])
	}
	if !bytes.Equal(b[13:16], []byte{0x21, 0xFF, 0x0B}) || string(b[16:27]) != "NETSCAPE2.0" {
		t.Errorf("netscape block = % x %q", b[13:16], b[16:27])
	}
	if b[len(b)-1] != 0x3B || b[len(b)-2] == 0x3B {
		t.Errorf("trailer bytes = % x", b[len(b)-2:])
	}

	// Close without Finish still terminates once.
	var buf2 bytes.Buffer
	gw2, _ := NewGifWriter(&buf2, 2, 2)
	_ = gw2.WriteHeader()
	_ = gw2.Close()
	_ = gw2.Close()
	b2 := buf2.Bytes()
	if b2[len(b2)-1] != 0x3B || b2[len(b2)-2] == 0x3B {
		t.Errorf("closed writer trailer = % x", b2[len(b2)-2:])
	}
}

func TestWrittenFrameDecodesBackToIndices(t *testing.T) {
	const w, h = 64, 64
	indices := make([]byte, w*h)
	for i := range indices {
		indices[i] = byte((i/7 + i%13) % 251)
	}
	var buf bytes.Buffer
	gw, _ := NewGifWriter(&buf, w, h)
	_ = gw.WriteHeader()
	_ = gw.WriteNetscapeLoop(0)
	var lzw []byte
	LzwCompress(indices, 8, &lzw)
	if err := gw.WriteFrame(opaqueImage(lzw, w, h), 8); err != nil {
		t.Fatal(err)
	}
	_ = gw.Finish()
	b := buf.Bytes()
	img := bytes.IndexByte(b, 0x2C)
	if img < 0 {
		t.Fatal("no image descriptor")
	}
	p := img + 10 + PaletteColors*3
	if b[p] != 8 {
		t.Fatalf("lzw min code size = %d", b[p])
	}
	p++
	var payload []byte
	for b[p] != 0 {
		n := int(b[p])
		payload = append(payload, b[p+1:p+1+n]...)
		p += 1 + n
	}
	got := lzwDecompress(payload, 8)
	if !bytes.Equal(got, indices) {
		t.Errorf("decoded indices mismatch (len %d vs %d)", len(got), len(indices))
	}
}

func TestWriteSubBlocksChopsAt255(t *testing.T) {
	data := make([]byte, 600)
	for i := range data {
		data[i] = byte(i)
	}
	var buf bytes.Buffer
	if err := WriteSubBlocks(&buf, data); err != nil {
		t.Fatal(err)
	}
	// 255 + 255 + 90, each with a length byte.
	var out []byte
	for pos := 0; pos < len(data); {
		n := 255
		if len(data)-pos < n {
			n = len(data) - pos
		}
		// We know lengths here; verify by re-encoding below.
		_ = n
		break
	}
	_ = out
	// Walk the block chain.
	var decoded []byte
	raw := buf.Bytes()
	p := 0
	for p < len(raw) {
		n := int(raw[p])
		if n == 0 {
			t.Fatal("unexpected terminator")
		}
		decoded = append(decoded, raw[p+1:p+1+n]...)
		p += 1 + n
	}
	if !bytes.Equal(decoded, data) {
		t.Errorf("sub-block roundtrip failed: %d vs %d", len(decoded), len(data))
	}
	if raw[0] != 255 || raw[256] != 255 || raw[512] != 90 {
		t.Errorf("chunk lengths = %d,%d,%d want 255,255,90", raw[0], raw[256], raw[512])
	}
}

func TestDelayHoldMergesAndCarriesOverflow(t *testing.T) {
	img := func(n byte) *EncodedImage {
		im := opaqueImage([]byte{n}, 1, 1)
		return &im
	}
	h := &DelayHold{}
	if got := h.Push(img(1), 7); got != nil {
		t.Errorf("first image should be held, got %+v", got)
	}
	if got := h.Push(nil, 7); got != nil {
		t.Errorf("unchanged should merge, got %+v", got)
	}
	if got := h.Push(nil, 6); got != nil {
		t.Errorf("unchanged should merge, got %+v", got)
	}
	first := h.Push(img(2), 7)
	if first == nil || first.DelayCS != 20 || first.Image.Lzw[0] != 1 || first.Image.Rect != FullRect(1, 1) {
		t.Errorf("first emitted = %+v", first)
	}
	last := h.Finish()
	if last == nil || last.DelayCS != 7 || last.Image.Lzw[0] != 2 {
		t.Errorf("last held = %+v", last)
	}

	// Overflow past 65535 carries the rest on a transparent 1x1 image.
	h2 := &DelayHold{}
	if got := h2.Push(img(1), 60_000); got != nil {
		t.Error("first image held")
	}
	if got := h2.Push(nil, 5_000); got != nil {
		t.Error("merge under limit")
	}
	overflow := h2.Push(nil, 1_000)
	if overflow == nil || overflow.DelayCS != 65_000 || overflow.Image.Lzw[0] != 1 {
		t.Errorf("overflow emit = %+v", overflow)
	}
	carrier := h2.Finish()
	if carrier == nil || !carrier.Image.Transparent || carrier.Image.Rect != FullRect(1, 1) || carrier.DelayCS != 1_000 {
		t.Errorf("carrier = %+v", carrier)
	}
	decoded := lzwDecompress(carrier.Image.Lzw, 8)
	if len(decoded) != 1 || decoded[0] != TransparentIndex {
		t.Errorf("carrier pixels = %v want [%d]", decoded, TransparentIndex)
	}
}
