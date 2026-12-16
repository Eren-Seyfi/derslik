//go:build !windows

package capture

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"sync/atomic"
	"time"

	"golang.org/x/image/font"
	"golang.org/x/image/font/basicfont"
	"golang.org/x/image/math/fixed"
)

// Fake draws a moving pattern with a counter and a clock.
type Fake struct {
	w, h  int
	count atomic.Int64
}

func NewFake(w, h int) *Fake { return &Fake{w: w, h: h} }

func (f *Fake) Capture() (*image.RGBA, error) {
	n := int(f.count.Add(1))
	img := image.NewRGBA(image.Rect(0, 0, f.w, f.h))
	colors := []color.RGBA{{38, 84, 124, 255}, {239, 71, 111, 255}, {255, 209, 102, 255}, {6, 214, 160, 255}}
	band := f.w / len(colors)
	for i, c := range colors {
		draw.Draw(img, image.Rect(i*band, 0, (i+1)*band, f.h), image.NewUniform(c), image.Point{}, draw.Src)
	}
	x := n * 40 % f.w
	draw.Draw(img, image.Rect(x, 0, x+20, f.h), image.White, image.Point{}, draw.Src)

	// basicfont is tiny, so draw it small and enlarge.
	label := image.NewRGBA(image.Rect(0, 0, 150, 20))
	draw.Draw(label, label.Rect, image.Black, image.Point{}, draw.Src)
	d := font.Drawer{Dst: label, Src: image.White, Face: basicfont.Face7x13, Dot: fixed.P(6, 14)}
	d.DrawString(fmt.Sprintf("#%d %s", n, time.Now().Format("15:04:05")))
	scale := max(1, f.w/300)
	for py := range 20 * scale {
		for px := range 150 * scale {
			img.Set(f.w/4+px, f.h/2+py, label.At(px/scale, py/scale))
		}
	}
	return img, nil
}
