package cursor

import (
	"image"
	"image/color"
	"testing"
)

func TestRecolour(t *testing.T) {
	// One pixel each: nothing, white body, black outline, half transparent
	// outline, an inverting one, and a second body pixel for the majority.
	black := make([]byte, side*side*4)
	white := make([]byte, side*side*4)
	for i := range white {
		white[i] = 255
	}
	set := func(i int, b, w byte) {
		for c := range 3 {
			black[i*4+c], white[i*4+c] = b, w
		}
	}
	set(1, 255, 255)
	set(2, 0, 0)
	set(3, 0, 127)
	set(4, 255, 0)
	set(5, 255, 255)
	out := recolour(black, white)
	body := color.NRGBA{232, 17, 35, 255}
	for i, want := range map[int]color.NRGBA{1: body, 2: {255, 255, 255, 255}, 3: {255, 255, 255, 128}, 4: body, 5: body} {
		if got := out.NRGBAAt(i, 0); got != want {
			t.Errorf("pixel %d: %v, want %v", i, got, want)
		}
	}
	if out.NRGBAAt(0, 0).A != 0 {
		t.Error("background drawn")
	}

	// A black cursor gets a red body as well.
	set(1, 0, 0)
	set(2, 255, 255)
	set(4, 0, 0)
	set(5, 0, 0)
	if got := recolour(black, white).NRGBAAt(1, 0); got != body {
		t.Errorf("black cursor: %v", got)
	}
}

func TestComposeAtTheEdge(t *testing.T) {
	c := image.NewNRGBA(image.Rect(0, 0, side, side))
	for i := range c.Pix {
		c.Pix[i] = 255
	}
	for _, p := range []image.Point{{-200, -200}, {30, 30}, {-1000, 0}, {1000, 1000}} {
		compose(image.NewRGBA(image.Rect(0, 0, 40, 40)), c, p) // must not panic
	}
}
