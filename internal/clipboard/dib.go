package clipboard

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/png"
)

// PNGToDIB converts a PNG into a CF_DIB payload (BITMAPINFOHEADER + 32-bit BGRA, bottom-up).
func PNGToDIB(pngBytes []byte) ([]byte, error) {
	img, err := png.Decode(bytes.NewReader(pngBytes))
	if err != nil {
		return nil, err
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= 0 || h <= 0 {
		return nil, fmt.Errorf("empty image")
	}
	const headerSize = 40
	pix := make([]byte, headerSize+w*h*4)
	binary.LittleEndian.PutUint32(pix[0:], headerSize)
	binary.LittleEndian.PutUint32(pix[4:], uint32(w))
	binary.LittleEndian.PutUint32(pix[8:], uint32(h)) // positive = bottom-up
	binary.LittleEndian.PutUint16(pix[12:], 1)
	binary.LittleEndian.PutUint16(pix[14:], 32)
	binary.LittleEndian.PutUint32(pix[16:], 0) // BI_RGB
	binary.LittleEndian.PutUint32(pix[20:], uint32(w*h*4))
	rgba := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			rgba.Set(x, y, img.At(b.Min.X+x, b.Min.Y+y))
		}
	}
	off := headerSize
	for y := h - 1; y >= 0; y-- {
		for x := 0; x < w; x++ {
			i := rgba.PixOffset(x, y)
			pix[off+0] = rgba.Pix[i+2] // B
			pix[off+1] = rgba.Pix[i+1] // G
			pix[off+2] = rgba.Pix[i+0] // R
			pix[off+3] = rgba.Pix[i+3] // A
			off += 4
		}
	}
	return pix, nil
}
