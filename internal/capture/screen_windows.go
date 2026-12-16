package capture

import (
	"errors"
	"image"

	"github.com/kbinani/screenshot"
)

type screen struct{}

// New captures the real screen.
func New() Capturer { return screen{} }

func (screen) Capture() (*image.RGBA, error) {
	for i := range screenshot.NumActiveDisplays() {
		// Windows places the primary display at the origin.
		if b := screenshot.GetDisplayBounds(i); b.Min == (image.Point{}) && !b.Empty() {
			return screenshot.CaptureRect(b)
		}
	}
	return nil, errors.New("birincil ekran bulunamadı")
}
