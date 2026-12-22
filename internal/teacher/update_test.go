package teacher

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"derslik/internal/release"
)

// updateKit makes update files signed with a key of its own.
type updateKit struct {
	t    *testing.T
	pub  ed25519.PublicKey
	priv ed25519.PrivateKey
}

func newUpdateKit(t *testing.T) updateKit {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return updateKit{t, pub, priv}
}

func (k updateKit) file(version, mode string) string {
	installer := []byte("kurulum " + version)
	var b bytes.Buffer
	if err := release.Write(&b, release.Header{Version: version, Mode: mode, Size: int64(len(installer))}, bytes.NewReader(installer), k.priv); err != nil {
		k.t.Fatal(err)
	}
	path := filepath.Join(k.t.TempDir(), "Sinif-"+version+release.Extension)
	if err := os.WriteFile(path, b.Bytes(), 0o644); err != nil {
		k.t.Fatal(err)
	}
	return path
}

func TestChooseUpdate(t *testing.T) {
	k := newUpdateKit(t)
	dir := filepath.Join(t.TempDir(), "guncelleme")
	const own = "0.10.0"

	u, err := chooseUpdate(dir, k.file(own, release.ModeProduction), k.pub, release.ModeProduction, own)
	if err != nil || u.h.Version != own {
		t.Fatalf("own version: %+v, %v", u, err)
	}
	garbage := filepath.Join(t.TempDir(), "x"+release.Extension)
	os.WriteFile(garbage, []byte("MZ başka bir şey"), 0o644)
	other := newUpdateKit(t)
	for name, c := range map[string]struct {
		path, mode string
		want       error
	}{
		"garbage":     {garbage, release.ModeProduction, release.ErrFormat},
		"other key":   {other.file("0.11.0", release.ModeProduction), release.ModeProduction, release.ErrSignature},
		"older":       {k.file("0.9.4", release.ModeProduction), release.ModeProduction, release.ErrNotNewer},
		"development": {k.file("0.11.0", release.ModeDevelopment), release.ModeProduction, release.ErrMode},
		"missing":     {filepath.Join(t.TempDir(), "yok"), release.ModeProduction, os.ErrNotExist},
	} {
		if _, err := chooseUpdate(dir, c.path, k.pub, c.mode, own); !errors.Is(err, c.want) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := chooseUpdate(dir, k.file("0.11.0", release.ModeProduction), nil, release.ModeProduction, own); err == nil {
		t.Error("accepted without a release key")
	}
	// The good file is still there after all of that.
	if u := loadUpdate(dir, k.pub, release.ModeProduction, own); u == nil || u.h.Version != own {
		t.Fatalf("kept %+v", u)
	}

	newer, err := chooseUpdate(dir, k.file("0.11.0", release.ModeProduction), k.pub, release.ModeProduction, own)
	if err != nil || newer.h.Version != "0.11.0" {
		t.Fatalf("newer: %+v, %v", newer, err)
	}
	if names, _ := os.ReadDir(dir); len(names) != 1 {
		t.Fatalf("older file kept: %v", names)
	}
	if u := loadUpdate(dir, k.pub, release.ModeProduction, own); u == nil || u.h.Version != "0.11.0" {
		t.Fatalf("after a restart: %+v", u)
	}
	// After the update the file is the one this computer runs; one that has
	// fallen behind is dropped.
	if u := loadUpdate(dir, k.pub, release.ModeProduction, "0.12.0"); u != nil {
		t.Fatalf("old file kept: %+v", u)
	}
	if u := loadUpdate(dir, other.pub, release.ModeProduction, own); u != nil {
		t.Fatalf("file of another key: %+v", u)
	}
}

func TestUpdateInstaller(t *testing.T) {
	k := newUpdateKit(t)
	u, err := chooseUpdate(t.TempDir(), k.file("0.11.0", release.ModeProduction), k.pub, release.ModeProduction, "0.10.0")
	if err != nil {
		t.Fatal(err)
	}
	exe, cleanup, err := u.installer(k.pub)
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	if b, _ := os.ReadFile(exe); string(b) != "kurulum 0.11.0" || filepath.Base(exe) != "SinifKurulum.exe" {
		t.Fatalf("%s: %q", exe, b)
	}
}

// Every user may write the teacher folder. Only the program's own files go,
// and never through a link that leads elsewhere.
func TestChooseUpdateRemovesOnlyItsOwn(t *testing.T) {
	k := newUpdateKit(t)
	const own = "0.10.0"
	dir := filepath.Join(t.TempDir(), "guncelleme")
	os.MkdirAll(filepath.Join(dir, "klasor"), 0o755)
	os.WriteFile(filepath.Join(dir, "notlar.txt"), []byte("x"), 0o644)
	if _, err := chooseUpdate(dir, k.file(own, release.ModeProduction), k.pub, release.ModeProduction, own); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"klasor", "notlar.txt", "Sinif-" + own + release.Extension} {
		if _, err := os.Lstat(filepath.Join(dir, name)); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}

	if runtime.GOOS == "windows" {
		return // links need a privilege there
	}
	elsewhere := t.TempDir()
	victim := filepath.Join(elsewhere, "Sinif-0.9.0"+release.Extension)
	os.WriteFile(victim, []byte("x"), 0o644)
	linked := filepath.Join(t.TempDir(), "guncelleme")
	if err := os.Symlink(elsewhere, linked); err != nil {
		t.Fatal(err)
	}
	if _, err := chooseUpdate(linked, k.file(own, release.ModeProduction), k.pub, release.ModeProduction, own); err == nil {
		t.Fatal("wrote through a link")
	}
	if loadUpdate(linked, k.pub, release.ModeProduction, own) != nil {
		t.Fatal("read through a link")
	}
	if _, err := os.Stat(victim); err != nil {
		t.Fatal("removed through a link")
	}
}
