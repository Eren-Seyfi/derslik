//go:build !windows

package shell

import "unsafe"

func messageBox(string)   {}
func confirm(string) bool { return true }

// Only Windows separates administrators from the same user without their rights.
func elevated() bool              { return true }
func runElevated(...string) error { return nil }

func hiddenFromCapture(unsafe.Pointer) bool { return true }
