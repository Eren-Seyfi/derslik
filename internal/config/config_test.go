package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDeveloperFlagsFollowBuild(t *testing.T) {
	o, err := Parse([]string{"--role=teacher", "--data-dir=" + t.TempDir()})
	if DevBuild {
		if err != nil || o.Role != RoleTeacher {
			t.Fatalf("dev build: %+v, %v", o, err)
		}
		if _, err := Parse([]string{"--pair", "--role=teacher", "--data-dir=" + t.TempDir()}); err == nil {
			t.Fatal("teacher must not run --pair")
		}
		return
	}
	if err == nil {
		t.Fatal("release build accepted developer flags")
	}
}

func TestReadRole(t *testing.T) {
	path := filepath.Join(t.TempDir(), "role.json")
	if _, err := readRole(path); err == nil {
		t.Fatal("missing role file must be an error")
	}
	os.WriteFile(path, []byte(`{"role":"student"}`), 0o600)
	if r, err := readRole(path); err != nil || r != RoleStudent {
		t.Fatalf("got %q, %v", r, err)
	}
	os.WriteFile(path, []byte(`{`), 0o600)
	if _, err := readRole(path); err == nil {
		t.Fatal("broken role file must be an error")
	}
}

func TestUnknownFlagIsRejected(t *testing.T) {
	if _, err := Parse([]string{"--skip-verify"}); err == nil {
		t.Fatal("unknown flag accepted")
	}
}
