//go:build !windows

package shell

import (
	"errors"

	"derslik/internal/config"
)

func applyUpdate(config.Options) error {
	return errors.New("Güncelleme yalnızca Windows'ta kurulur.")
}

func startUpdateTask() error { return errors.New("Güncelleme yalnızca Windows'ta kurulur.") }

func startElevated(string) error { return errors.New("Güncelleme yalnızca Windows'ta kurulur.") }
