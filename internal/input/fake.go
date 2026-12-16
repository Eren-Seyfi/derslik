//go:build !windows

package input

import "log/slog"

// Fake logs events instead of injecting them. It is not part of any Windows
// build: real key presses are never logged.
type Fake struct{ Log *slog.Logger }

// New returns the logging driver: only Windows has a real one.
func New(log *slog.Logger) Injector { return Fake{log} }

func (f Fake) Move(x, y float64) error {
	f.Log.Info("input: move", "x", x, "y", y)
	return nil
}
func (f Fake) Button(b int, down bool) error {
	f.Log.Info("input: button", "button", b, "down", down)
	return nil
}
func (f Fake) Wheel(dx, dy int) error {
	f.Log.Info("input: wheel", "dx", dx, "dy", dy)
	return nil
}
func (f Fake) Key(c uint16, down bool) error {
	f.Log.Info("input: key", "code", c, "down", down)
	return nil
}
