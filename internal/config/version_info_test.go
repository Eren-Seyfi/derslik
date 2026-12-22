package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// The version resources written into sinif.exe and the setup come from these
// files. They are edited by hand on every release, so they must follow Version,
// and they name the publisher so Windows and antivirus programs can see who
// made the program.
func TestVersionInfoFiles(t *testing.T) {
	for _, name := range []string{"info.json", "kurulum.json"} {
		data, err := os.ReadFile(filepath.Join("..", "..", "build", name))
		if err != nil {
			t.Fatal(err)
		}
		var f struct {
			Fixed struct {
				FileVersion string `json:"file_version"`
			} `json:"fixed"`
			Info map[string]map[string]string `json:"info"`
		}
		if err := json.Unmarshal(data, &f); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if f.Fixed.FileVersion != Version {
			t.Errorf("%s: file_version %q, want %q", name, f.Fixed.FileVersion, Version)
		}
		strs := f.Info["0000"]
		for _, key := range []string{"ProductVersion", "FileVersion"} {
			if strs[key] != Version {
				t.Errorf("%s: %s %q, want %q", name, key, strs[key], Version)
			}
		}
		for _, key := range []string{"FileDescription", "ProductName", "CompanyName", "LegalCopyright", "InternalName", "OriginalFilename"} {
			if strs[key] == "" {
				t.Errorf("%s: %s is empty", name, key)
			}
		}
	}
}
