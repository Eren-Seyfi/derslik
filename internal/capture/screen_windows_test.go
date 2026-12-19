package capture

import (
	"image"
	"testing"
)

func TestCapture(t *testing.T) {
	img, err := New().Capture()
	if err != nil {
		t.Skip("no desktop: ", err)
	}
	if img.Rect.Empty() || img.Rect.Min != (image.Point{}) {
		t.Fatal(img.Rect)
	}
}
