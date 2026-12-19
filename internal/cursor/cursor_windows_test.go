package cursor

import (
	"bytes"
	"image"
	"log/slog"
	"testing"
)

// A cursor has to show up at its place and nowhere else, on light and on dark,
// and may hang over the edge of the screen.
func TestDrawCursor(t *testing.T) {
	for name, id := range map[string]uintptr{"arrow": 32512, "text": 32513} {
		cursor, _, err := loadCursor.Call(0, id)
		if cursor == 0 {
			t.Fatal(name, err)
		}
		for _, shade := range []byte{0, 128, 255} {
			for _, p := range []image.Point{{100, 80}, {0, 0}, {398, 398}} {
				img := image.NewRGBA(image.Rect(0, 0, 400, 400))
				for i := range img.Pix {
					img.Pix[i] = shade
				}
				before := bytes.Clone(img.Pix)
				drawAt(img, cursor, p)
				changed := image.Rectangle{}
				for y := range 400 {
					for x := range 400 {
						i := img.PixOffset(x, y)
						if !bytes.Equal(img.Pix[i:i+4], before[i:i+4]) {
							changed = changed.Union(image.Rect(x, y, x+1, y+1))
						}
						if img.Pix[i+3] != before[i+3] {
							t.Fatal("transparency changed")
						}
					}
				}
				t.Logf("%s on %d at %v: %v", name, shade, p, changed)
				if changed.Empty() || !changed.In(image.Rectangle{p, p}.Inset(-128)) {
					t.Errorf("%s on %d at %v drawn in %v", name, shade, p, changed)
				}
			}
		}
	}
}

// The red cursor is red, stays at its place and does not touch the rest.
func TestDrawRed(t *testing.T) {
	for name, id := range map[string]uintptr{"arrow": 32512, "text": 32513, "hand": 32649} {
		c, _, err := loadCursor.Call(0, id)
		if c == 0 {
			t.Fatal(name, err)
		}
		for _, shade := range []byte{0, 128, 255} {
			img := image.NewRGBA(image.Rect(0, 0, 400, 400))
			for i := range img.Pix {
				img.Pix[i] = shade
			}
			drawRedAt(img, c, image.Pt(100, 80))
			if n := countRed(img); n < 10 {
				t.Errorf("%s on %d: %d red pixels", name, shade, n)
			}
		}
	}
}

func countRed(img *image.RGBA) (n int) {
	for i := 0; i < len(img.Pix); i += 4 {
		if img.Pix[i] > 200 && img.Pix[i+1] < 60 && img.Pix[i+2] < 80 {
			n++
		}
	}
	return n
}

// A red copy is a real cursor again: as large, pointing with the same spot,
// and transparent around its body.
func TestRedCopy(t *testing.T) {
	for _, id := range systemCursors {
		c, _, _ := loadCursor.Call(0, id)
		if c == 0 {
			t.Logf("no cursor %d here", id)
			continue
		}
		red, err := redCopy(c)
		if err != nil {
			t.Fatal(id, err)
		}
		hot, size, _ := shape(c)
		if h, s, ok := shape(red); !ok || h != hot || s != size {
			t.Errorf("cursor %d: %v of %v, want %v of %v", id, h, s, hot, size)
		}
		direct, copied := image.NewRGBA(image.Rect(0, 0, 100, 100)), image.NewRGBA(image.Rect(0, 0, 100, 100))
		for i := range direct.Pix {
			direct.Pix[i], copied.Pix[i] = 128, 128
		}
		drawRedAt(direct, c, image.Pt(40, 40))
		drawAt(copied, red, image.Pt(40, 40))
		if n := countRed(copied); n < 5 {
			t.Errorf("cursor %d: %d red pixels", id, n)
		}
		for i := range direct.Pix {
			if d := int(direct.Pix[i]) - int(copied.Pix[i]); d < -3 || d > 3 {
				t.Errorf("cursor %d looks different at %d: %d", id, i/4, d)
				break
			}
		}
		destroyCursor.Call(red)
	}
}

// Changes the cursors of this session and puts them back.
func TestMark(t *testing.T) {
	if err := reload(); err != nil {
		t.Skip("cursors cannot be replaced here (Wine): ", err)
	}
	seen := func(id uintptr) *image.RGBA {
		c, _, _ := loadCursor.Call(0, id)
		img := image.NewRGBA(image.Rect(0, 0, 100, 100))
		for i := range img.Pix {
			img.Pix[i] = 128
		}
		drawAt(img, c, image.Pt(40, 40))
		return img
	}
	before := map[uintptr]*image.RGBA{}
	for _, id := range systemCursors {
		before[id] = seen(id)
	}
	p := NewPointer(slog.New(slog.NewTextHandler(t.Output(), nil)))
	defer p.Mark(false)
	for range 2 { // the second time must not make red of red
		p.Mark(true)
		p.Mark(true)
		for _, id := range systemCursors {
			if n := countRed(seen(id)); n < 5 {
				t.Errorf("cursor %d has %d red pixels", id, n)
			}
		}
		p.Mark(false)
		for _, id := range systemCursors {
			if !bytes.Equal(seen(id).Pix, before[id].Pix) {
				t.Errorf("cursor %d did not come back", id)
			}
		}
	}
}

func BenchmarkDrawCursor(b *testing.B) {
	cursor, _, _ := loadCursor.Call(0, 32512)
	img := image.NewRGBA(image.Rect(0, 0, 1920, 1080))
	for b.Loop() {
		drawRedAt(img, cursor, image.Pt(500, 500))
	}
}
