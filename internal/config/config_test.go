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

// A plain build is the released program; the Makefile sets BuildMode from .env.
// SINIF_WANT_MODE lets a run built with -ldflags check that the flag arrived.
func TestBuildMode(t *testing.T) {
	want := os.Getenv("SINIF_WANT_MODE")
	if want == "" {
		want = "production"
	}
	if BuildMode != want {
		t.Fatalf("BuildMode %q, want %q", BuildMode, want)
	}
	if Development() != (want == "development" || DevBuild) {
		t.Fatalf("Development() = %v", Development())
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

func TestPortable(t *testing.T) {
	var o Options
	if err := o.portable(RoleStudent, func() bool { return false }); err != nil {
		t.Fatal(err)
	}
	if !o.Portable || o.Role != RoleStudent || o.DataDir == "" {
		t.Fatalf("got %+v", o)
	}
	o = Options{}
	if err := o.portable(RoleTeacher, func() bool { return true }); err == nil {
		t.Fatal("must not run beside an installed copy")
	}
	o = Options{Prepare: true}
	if err := o.portable(RoleStudent, func() bool { return false }); err == nil {
		t.Fatal("--prepare needs setup")
	}
	o = Options{ApplyUpdate: true}
	if err := o.portable(RoleStudent, func() bool { return false }); err == nil {
		t.Fatal("--apply-update needs setup")
	}
}

// The update task installs on both kinds of computer; the pairing steps belong
// to students only.
func TestRoleOnlyFlags(t *testing.T) {
	if err := checkRoleFlags(Options{Role: RoleTeacher, ApplyUpdate: true}); err != nil {
		t.Fatalf("--apply-update on a teacher: %v", err)
	}
	for _, o := range []Options{{Pair: true}, {Prepare: true}, {SavePairing: "x"}} {
		o.Role = RoleTeacher
		if checkRoleFlags(o) == nil {
			t.Errorf("teacher accepted %+v", o)
		}
		o.Role = RoleStudent
		if err := checkRoleFlags(o); err != nil {
			t.Errorf("student refused %+v: %v", o, err)
		}
	}
}
