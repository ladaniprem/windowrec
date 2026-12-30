package shaderfx

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func writePNG(t *testing.T, img image.Image) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "fx.png")
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLoadFxImagePremultipliesAndCapsSide(t *testing.T) {
	// 2x2: first pixel semi-transparent, others opaque.
	img := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	img.SetNRGBA(0, 0, color.NRGBA{R: 200, G: 100, B: 50, A: 128})
	img.SetNRGBA(1, 0, color.NRGBA{R: 10, G: 20, B: 30, A: 255})
	img.SetNRGBA(0, 1, color.NRGBA{R: 255, G: 255, B: 255, A: 0})
	img.SetNRGBA(1, 1, color.NRGBA{R: 1, G: 2, B: 3, A: 4})
	fx, err := LoadFxImage(writePNG(t, img))
	if err != nil {
		t.Fatal(err)
	}
	if fx.Width != 2 || fx.Height != 2 || len(fx.RGBA) != 16 {
		t.Fatalf("loaded shape = %dx%d len=%d", fx.Width, fx.Height, len(fx.RGBA))
	}
	// Premultiply: (c*a+127)/255.
	if fx.RGBA[0] != 100 || fx.RGBA[1] != 50 || fx.RGBA[2] != 25 || fx.RGBA[3] != 128 {
		t.Errorf("premultiplied pixel = %v want [100 50 25 128]", fx.RGBA[:4])
	}
	if fx.RGBA[4] != 10 || fx.RGBA[5] != 20 || fx.RGBA[6] != 30 || fx.RGBA[7] != 255 {
		t.Errorf("opaque pixel = %v", fx.RGBA[4:8])
	}
	if fx.RGBA[8] != 0 || fx.RGBA[9] != 0 || fx.RGBA[10] != 0 || fx.RGBA[11] != 0 {
		t.Errorf("transparent pixel = %v", fx.RGBA[8:12])
	}

	// Long side > 4096 gets scaled down to 4096 keeping aspect (5000x2 -> 4096x1? Rounded side max(1)).
	wide := image.NewNRGBA(image.Rect(0, 0, 5000, 2))
	for x := 0; x < 5000; x++ {
		wide.SetNRGBA(x, 0, color.NRGBA{R: 80, G: 120, B: 160, A: 255})
		wide.SetNRGBA(x, 1, color.NRGBA{R: 80, G: 120, B: 160, A: 255})
	}
	fxWide, err := LoadFxImage(writePNG(t, wide))
	if err != nil {
		t.Fatal(err)
	}
	if fxWide.Width != MaxImageSide || fxWide.Height != 1 {
		t.Errorf("capped dims = %dx%d want 4096x1", fxWide.Width, fxWide.Height)
	}
	if len(fxWide.RGBA) != int(fxWide.Width*fxWide.Height*4) {
		t.Errorf("capped rgba len = %d", len(fxWide.RGBA))
	}
	if fxWide.RGBA[0] != 80 || fxWide.RGBA[1] != 120 || fxWide.RGBA[2] != 160 || fxWide.RGBA[3] != 255 {
		t.Errorf("downscaled flat colour = %v", fxWide.RGBA[:4])
	}
	if _, err := LoadFxImage(filepath.Join(t.TempDir(), "missing.png")); err == nil {
		t.Error("missing file must error")
	}
	bad := filepath.Join(t.TempDir(), "bad.png")
	_ = os.WriteFile(bad, []byte("not an image"), 0o644)
	if _, err := LoadFxImage(bad); err == nil {
		t.Error("invalid image must error")
	}
}

func TestApplyOrientationAndExifParsing(t *testing.T) {
	// 2x1 row: A=[1,0,0,255], B=[2,0,0,255].
	src := []byte{1, 0, 0, 255, 2, 0, 0, 255}
	// Orientation 6 (90 CW): output 1x2 column A then B.
	out, w, h := applyOrientation(src, 2, 1, 6)
	if w != 1 || h != 2 || out[0] != 1 || out[4] != 2 {
		t.Errorf("orientation 6 = %dx%d %v", w, h, out)
	}
	// Orientation 8 (90 CCW): 1x2 column B then A.
	out, w, h = applyOrientation(src, 2, 1, 8)
	if w != 1 || h != 2 || out[0] != 2 || out[4] != 1 {
		t.Errorf("orientation 8 = %dx%d %v", w, h, out)
	}
	// Orientation 3 (180): row B then A.
	out, w, h = applyOrientation(src, 2, 1, 3)
	if w != 2 || h != 1 || out[0] != 2 || out[4] != 1 {
		t.Errorf("orientation 3 = %dx%d %v", w, h, out)
	}
	// Orientation 2 (mirror H) and 4 (mirror V).
	out, _, _ = applyOrientation(src, 2, 1, 2)
	if out[0] != 2 || out[4] != 1 {
		t.Errorf("orientation 2 = %v", out)
	}
	out, _, _ = applyOrientation(src, 2, 1, 4)
	if out[0] != 1 || out[4] != 2 {
		t.Errorf("orientation 4 = %v", out)
	}
	// Invalid orientation is identity.
	out, w, h = applyOrientation(src, 2, 1, 9)
	if w != 2 || h != 1 || out[0] != 1 || out[4] != 2 {
		t.Errorf("invalid orientation = %v", out)
	}

	// Build a minimal little-endian EXIF APP1 carrying Orientation=6.
	var app1 bytes.Buffer
	app1.Write([]byte{0xFF, 0xE1})
	var seg bytes.Buffer
	seg.WriteString("Exif\x00\x00")
	tiff := new(bytes.Buffer)
	tiff.WriteString("II")
	_ = binary.Write(tiff, binary.LittleEndian, uint16(42))
	_ = binary.Write(tiff, binary.LittleEndian, uint32(8))
	_ = binary.Write(tiff, binary.LittleEndian, uint16(1)) // one entry
	_ = binary.Write(tiff, binary.LittleEndian, uint16(0x0112))
	_ = binary.Write(tiff, binary.LittleEndian, uint16(3)) // SHORT
	_ = binary.Write(tiff, binary.LittleEndian, uint32(1))
	_ = binary.Write(tiff, binary.LittleEndian, uint16(6))
	_ = binary.Write(tiff, binary.LittleEndian, uint16(0))
	_ = binary.Write(tiff, binary.LittleEndian, uint32(0)) // next IFD
	seg.Write(tiff.Bytes())
	_ = binary.Write(&app1, binary.BigEndian, uint16(seg.Len()+2))
	app1.Write(seg.Bytes())
	jpeg := append([]byte{0xFF, 0xD8}, app1.Bytes()...)
	jpeg = append(jpeg, 0xFF, 0xD9)
	if o, ok := jpegExifOrientation(jpeg); !ok || o != 6 {
		t.Errorf("exif orientation = %d ok=%v want 6", o, ok)
	}
	if _, ok := jpegExifOrientation([]byte("PNG")); ok {
		t.Error("non-JPEG must have no EXIF")
	}
	// Big-endian parser path via parseExifOrientation directly.
	be := new(bytes.Buffer)
	be.WriteString("MM")
	_ = binary.Write(be, binary.BigEndian, uint16(42))
	_ = binary.Write(be, binary.BigEndian, uint32(8))
	_ = binary.Write(be, binary.BigEndian, uint16(1))
	_ = binary.Write(be, binary.BigEndian, uint16(0x0112))
	_ = binary.Write(be, binary.BigEndian, uint16(3))
	_ = binary.Write(be, binary.BigEndian, uint32(1))
	_ = binary.Write(be, binary.BigEndian, uint16(8))
	_ = binary.Write(be, binary.BigEndian, uint16(0))
	_ = binary.Write(be, binary.BigEndian, uint32(0))
	if o, ok := parseExifOrientation(be.Bytes()); !ok || o != 8 {
		t.Errorf("big-endian exif = %d ok=%v want 8", o, ok)
	}
}
