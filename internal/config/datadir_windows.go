package config

import (
	"path/filepath"

	"golang.org/x/sys/windows"
)

// defaultDataDir asks Windows instead of reading %ProgramData%: a standard user
// can change their own environment variables.
func defaultDataDir() (string, error) {
	base, err := windows.KnownFolderPath(windows.FOLDERID_ProgramData, 0)
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "Sinif"), nil
}
