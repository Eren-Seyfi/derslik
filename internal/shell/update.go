package shell

import (
	"derslik/internal/config"
	"derslik/internal/release"
)

// releaseMode is the kind of update file this build takes.
func releaseMode() string {
	if config.Development() {
		return release.ModeDevelopment
	}
	return release.ModeProduction
}
