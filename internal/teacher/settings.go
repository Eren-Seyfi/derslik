package teacher

import (
	"path/filepath"

	"derslik/internal/config"
)

// settingsFile, in the teacher folder, holds what this computer's teachers
// chose. Every user may change it: it can only let a signed, newer version
// install by itself.
const settingsFile = "ayarlar.json"

// Settings are the same for every Windows account of this computer.
type Settings struct {
	AutoUpdate bool `json:"autoUpdate"` // install a new version from GitHub without asking
}

// loadSettings gives the zero value for a missing or broken file.
func loadSettings(dir string) Settings {
	var s Settings
	if config.ReadJSON(filepath.Join(dir, settingsFile), &s) != nil {
		return Settings{}
	}
	return s
}

func saveSettings(dir string, s Settings) error {
	return config.WriteJSON(filepath.Join(dir, settingsFile), s)
}
