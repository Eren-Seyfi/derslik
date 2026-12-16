package capture

import (
	"bytes"
	"image"
	"testing"
)

// A cursor has to show up at its place and nowhere else, on light and on dark,
// and may hang over the edge of the screen.
func TestDrawCursor(t *testing.T) {
	load := user32.NewProc("LoadCursorW")
	for name, id := range map[string]uintptr{"arrow": 32512, "text": 32513} {
		cursor, _, err := load.Call(0, id)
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
				drawCursorAt(img, cursor, p)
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

func TestCapture(t *testing.T) {
	img, err := New().Capture()
	if err != nil {
		t.Skip("no desktop: ", err)
	}
	if img.Rect.Empty() || img.Rect.Min != (image.Point{}) {
		t.Fatal(img.Rect)
	}
}

func BenchmarkDrawCursor(b *testing.B) {
	cursor, _, _ := user32.NewProc("LoadCursorW").Call(0, 32512)
	img := image.NewRGBA(image.Rect(0, 0, 1920, 1080))
	for b.Loop() {
		drawCursorAt(img, cursor, image.Pt(500, 500))
	}
}
