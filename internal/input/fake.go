//go:build !windows

package input

import "log/slog"

// Fake logs events instead of injecting them. Development only.
type Fake struct{ Log *slog.Logger }

var _ Injector = Fake{}

func (f Fake) Move(x, y float64) error { f.Log.Info("input: move", "x", x, "y", y); return nil }
func (f Fake) Button(b int, down bool) error {
	f.Log.Info("input: button", "button", b, "down", down)
	return nil
}
func (f Fake) Wheel(d int) error { f.Log.Info("input: wheel", "delta", d); return nil }
func (f Fake) Key(c uint16, down bool) error {
	f.Log.Info("input: key", "code", c, "down", down)
	return nil
}
func (f Fake) ReleaseAll() error { f.Log.Info("input: release all"); return nil }
