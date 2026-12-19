// Package cursor draws the mouse cursor into pictures, and makes a red one for
// the teacher's mouse.
package cursor

import "image"

// side is that of the largest cursor Windows offers.
const side = 256

var (
	red  = [3]int{232, 17, 35}
	edge = [3]int{255, 255, 255}
)

// recolour makes a red cursor with a white edge. It takes the cursor drawn on
// black and on white, four bytes per pixel: what differs is transparent, and
// what is darker on white inverts the screen, as text cursors do.
func recolour(onBlack, onWhite []byte) *image.NRGBA {
	out := image.NewNRGBA(image.Rect(0, 0, side, side))
	light := make([]int, side*side)
	bright, dark := 0, 0
	for i := range light {
		b := (int(onBlack[i*4]) + int(onBlack[i*4+1]) + int(onBlack[i*4+2])) / 3
		w := (int(onWhite[i*4]) + int(onWhite[i*4+1]) + int(onWhite[i*4+2])) / 3
		alpha := 255
		if w < b {
			light[i] = 255
		} else if alpha = 255 - (w - b); alpha > 0 {
			light[i] = min(b*255/alpha, 255)
		}
		out.Pix[i*4+3] = byte(alpha)
		if alpha >= 128 {
			if light[i] >= 128 {
				bright++
			} else {
				dark++
			}
		}
	}
	for i, l := range light {
		if dark > bright { // a black cursor: its body turns red, too
			l = 255 - l
		}
		l = min(l*2, 255) // coloured parts, such as the busy ring, count as body
		for c := range 3 {
			out.Pix[i*4+c] = byte((red[c]*l + edge[c]*(255-l)) / 255)
		}
	}
	return out
}

// compose draws the cursor onto img with its top left corner at p.
func compose(img *image.RGBA, cursor *image.NRGBA, p image.Point) {
	r := cursor.Rect.Add(p).Intersect(img.Rect)
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			from, to := cursor.PixOffset(x-p.X, y-p.Y), img.PixOffset(x, y)
			a := int(cursor.Pix[from+3])
			for c := range 3 {
				img.Pix[to+c] = byte((int(cursor.Pix[from+c])*a + int(img.Pix[to+c])*(255-a)) / 255)
			}
		}
	}
}
