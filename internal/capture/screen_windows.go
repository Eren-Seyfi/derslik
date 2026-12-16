package capture

import (
	"errors"
	"image"

	"github.com/kbinani/screenshot"
)

type screen struct{}

// New captures the real screen, with the mouse cursor.
func New() Capturer { return screen{} }

func (screen) Capture() (*image.RGBA, error) {
	for i := range screenshot.NumActiveDisplays() {
		// Windows places the primary display at the origin.
		if b := screenshot.GetDisplayBounds(i); b.Min == (image.Point{}) && !b.Empty() {
			img, err := screenshot.CaptureRect(b)
			if err == nil {
				drawCursor(img)
			}
			return img, err
		}
	}
	return nil, errors.New("birincil ekran bulunamadı")
}
