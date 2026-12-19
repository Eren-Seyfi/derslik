package capture

import (
	"errors"
	"image"

	"github.com/kbinani/screenshot"

	"derslik/internal/cursor"
)

type screen struct{ cursor func(*image.RGBA) }

// New captures the real screen, with the mouse cursor.
func New() Capturer { return screen{cursor.Draw} }

// NewTeacher shows the mouse cursor in red, so that a class can follow it.
func NewTeacher() Capturer { return screen{cursor.DrawRed} }

func (s screen) Capture() (*image.RGBA, error) {
	for i := range screenshot.NumActiveDisplays() {
		// Windows places the primary display at the origin.
		if b := screenshot.GetDisplayBounds(i); b.Min == (image.Point{}) && !b.Empty() {
			img, err := screenshot.CaptureRect(b)
			if err == nil {
				s.cursor(img)
			}
			return img, err
		}
	}
	return nil, errors.New("birincil ekran bulunamadı")
}
