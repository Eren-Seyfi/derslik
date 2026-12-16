// Package input injects mouse and keyboard events on the student computer. No
// protocol message reaches it yet; remote control arrives in stage 3.
package input

// Injector takes positions as 0..1 of the screen, so DPI scaling and different
// resolutions do not matter to the sender.
type Injector interface {
	Move(x, y float64) error
	Button(button int, down bool) error
	Wheel(delta int) error
	Key(code uint16, down bool) error
	// ReleaseAll lets go of everything still held down.
	ReleaseAll() error
}
