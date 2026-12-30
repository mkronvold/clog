package clipboard

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"testing"
)

func TestPNGToDIB(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 2, 1))
	img.Set(0, 0, color.RGBA{R: 10, G: 20, B: 30, A: 255})
	img.Set(1, 0, color.RGBA{R: 40, G: 50, B: 60, A: 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	dib, err := PNGToDIB(buf.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if binary.LittleEndian.Uint32(dib[4:]) != 2 || binary.LittleEndian.Uint32(dib[8:]) != 1 {
		t.Fatalf("size %d x %d", binary.LittleEndian.Uint32(dib[4:]), binary.LittleEndian.Uint32(dib[8:]))
	}
	// First pixel of a 1-row image is the left pixel, stored BGRA.
	if dib[40] != 30 || dib[41] != 20 || dib[42] != 10 {
		t.Fatalf("pixel %v", dib[40:44])
	}
}
