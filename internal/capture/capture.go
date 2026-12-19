// Package capture reads the screen and turns it into JPEG or PNG pictures.
// Nothing here touches the disk.
package capture

import (
	"bytes"
	"image"
	"image/jpeg"
	"image/png"

	"golang.org/x/image/draw"
)

// JPEG quality of watched screens.
const (
	QualityGrid = 70
	QualityFull = 88 // the enlarged student, whose text should be readable
)

// Capturer returns the current picture of the primary screen.
type Capturer interface {
	Capture() (*image.RGBA, error)
}

// Fit returns the largest size with the same shape that fits the limits. It
// never enlarges.
func Fit(w, h, maxW, maxH int) (int, int) {
	if w <= maxW && h <= maxH {
		return w, h
	}
	if w*maxH > h*maxW { // too wide
		return maxW, max(1, h*maxW/w)
	}
	return max(1, w*maxH/h), maxH
}

// Encoder scales and compresses frames, reusing its buffer between calls.
type Encoder struct{ scaled *image.RGBA }

// Encode makes a JPEG.
func (e *Encoder) Encode(src *image.RGBA, maxW, maxH, quality int) (data []byte, w, h int, err error) {
	img := e.scale(src, maxW, maxH)
	var out bytes.Buffer
	if err := jpeg.Encode(&out, img, &jpeg.Options{Quality: quality}); err != nil {
		return nil, 0, 0, err
	}
	return out.Bytes(), img.Rect.Dx(), img.Rect.Dy(), nil
}

// Lossless makes a PNG: every pixel as it is, so even coloured text is sharp.
// Text and windows come out about as small as a good JPEG, photographs do not.
func (e *Encoder) Lossless(src *image.RGBA, maxW, maxH int) (data []byte, w, h int, err error) {
	img := e.scale(src, maxW, maxH)
	var out bytes.Buffer
	if err := (&png.Encoder{CompressionLevel: png.BestSpeed}).Encode(&out, img); err != nil {
		return nil, 0, 0, err
	}
	return out.Bytes(), img.Rect.Dx(), img.Rect.Dy(), nil
}

func (e *Encoder) scale(src *image.RGBA, maxW, maxH int) *image.RGBA {
	b := src.Bounds()
	w, h := Fit(b.Dx(), b.Dy(), maxW, maxH)
	if w == b.Dx() && h == b.Dy() {
		return src
	}
	size := image.Rect(0, 0, w, h)
	if e.scaled == nil || e.scaled.Rect != size {
		e.scaled = image.NewRGBA(size)
	}
	// BiLinear averages all source pixels, so small text stays readable.
	draw.BiLinear.Scale(e.scaled, size, src, b, draw.Src, nil)
	return e.scaled
}
