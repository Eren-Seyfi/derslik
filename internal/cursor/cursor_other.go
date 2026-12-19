//go:build !windows

package cursor

import "log/slog"

// Pointer only logs: no other system has cursors to replace.
type Pointer struct{ Log *slog.Logger }

func NewPointer(log *slog.Logger) Pointer { return Pointer{log} }

func (p Pointer) Mark(on bool) { p.Log.Info("cursor", "red", on) }
