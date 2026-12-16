// Package capture reads the screen and turns it into JPEG frames. Nothing here
// touches the disk.
package capture

import (
	"bytes"
	"image"
	"image/jpeg"

	"golang.org/x/image/draw"
)

// Quality is the JPEG quality of every frame.
const Quality = 70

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

func (e *Encoder) Encode(src *image.RGBA, maxW, maxH int) (data []byte, w, h int, err error) {
	b := src.Bounds()
	w, h = Fit(b.Dx(), b.Dy(), maxW, maxH)
	img := src
	if w != b.Dx() || h != b.Dy() {
		size := image.Rect(0, 0, w, h)
		if e.scaled == nil || e.scaled.Rect != size {
			e.scaled = image.NewRGBA(size)
		}
		// BiLinear averages all source pixels, so small text stays readable.
		draw.BiLinear.Scale(e.scaled, size, src, b, draw.Src, nil)
		img = e.scaled
	}
	var out bytes.Buffer
	if err := jpeg.Encode(&out, img, &jpeg.Options{Quality: Quality}); err != nil {
		return nil, 0, 0, err
	}
	return out.Bytes(), w, h, nil
}
