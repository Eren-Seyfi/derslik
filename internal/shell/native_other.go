//go:build !windows

package shell

func messageBox(string) {}

func ensureElevated() (bool, error) { return false, nil }
