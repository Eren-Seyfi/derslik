package setup

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"derslik/internal/config"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"derslik/internal/protocol"
	"derslik/internal/release"
)

type signer struct {
	pub  ed25519.PublicKey
	priv ed25519.PrivateKey
}

func newSigner(t *testing.T) signer {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return signer{pub, priv}
}

var setupBytes = bytes.Repeat([]byte("MZ kurulum "), 5000)

func (s signer) file(t *testing.T, path, version, mode string) {
	var b bytes.Buffer
	h := release.Header{Version: version, Mode: mode, Size: int64(len(setupBytes))}
	if err := release.Write(&b, h, bytes.NewReader(setupBytes), s.priv); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, b.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

func stageDirs(t *testing.T) (staged, work string) {
	dir := t.TempDir()
	work = filepath.Join(dir, "guncelleme")
	if err := os.Mkdir(work, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "gelen"), 0o755); err != nil {
		t.Fatal(err)
	}
	return filepath.Join(dir, "gelen", "gelen.sinifguncelleme"), work
}

func entries(t *testing.T, dir string) []string {
	t.Helper()
	list, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range list {
		out = append(out, e.Name())
	}
	return out
}

func TestStageGood(t *testing.T) {
	s := newSigner(t)
	staged, work := stageDirs(t)
	s.file(t, staged, "0.10.0", release.ModeProduction)
	h, exe, err := Stage(staged, work, s.pub, "0.9.4", release.ModeProduction)
	if err != nil {
		t.Fatal(err)
	}
	if h.Version != "0.10.0" || exe != filepath.Join(work, InstallerName) {
		t.Fatalf("%+v %s", h, exe)
	}
	if got, err := os.ReadFile(exe); err != nil || !bytes.Equal(got, setupBytes) {
		t.Fatalf("installer differs: %v", err)
	}
	if _, err := os.Lstat(staged); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("the staged file stayed")
	}
	if n := entries(t, work); len(n) != 1 {
		t.Fatalf("work holds %v", n)
	}
}

func TestStageRefuses(t *testing.T) {
	other := newSigner(t)
	for name, make := range map[string]func(s signer, staged string){
		"other key":   func(s signer, staged string) { other.file(t, staged, "0.10.0", release.ModeProduction) },
		"older":       func(s signer, staged string) { s.file(t, staged, "0.9.0", release.ModeProduction) },
		"same":        func(s signer, staged string) { s.file(t, staged, "0.9.4", release.ModeProduction) },
		"development": func(s signer, staged string) { s.file(t, staged, "0.10.0", release.ModeDevelopment) },
		"unsigned": func(s signer, staged string) {
			s.file(t, staged, "0.10.0", release.ModeProduction)
			b, _ := os.ReadFile(staged)
			b[len(b)-1] ^= 1
			os.WriteFile(staged, b, 0o644)
		},
		"too big": func(s signer, staged string) {
			f, err := os.Create(staged)
			if err != nil {
				t.Fatal(err)
			}
			f.Truncate(release.MaxSize + 1) // sparse
			f.Close()
		},
		"empty":   func(s signer, staged string) { os.WriteFile(staged, nil, 0o644) },
		"folder":  func(s signer, staged string) { os.Mkdir(staged, 0o755) },
		"missing": func(signer, string) {},
	} {
		s := newSigner(t)
		staged, work := stageDirs(t)
		make(s, staged)
		h, _, err := Stage(staged, work, s.pub, "0.9.4", release.ModeProduction)
		if err == nil {
			t.Errorf("%s: staged", name)
		}
		// Only a signed file tells its version.
		if signed := name == "older" || name == "same" || name == "development"; signed != (h.Version != "") {
			t.Errorf("%s: header %+v", name, h)
		}
		if _, err := os.Lstat(staged); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("%s: the staged file stayed", name)
		}
		if n := entries(t, work); len(n) != 0 {
			t.Errorf("%s: work holds %v", name, n)
		}
	}
}

// A link could make SYSTEM read what the user may not; it is not followed.
func TestStageRefusesLink(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("links need a privilege on Windows")
	}
	s := newSigner(t)
	staged, work := stageDirs(t)
	target := filepath.Join(t.TempDir(), "gizli")
	s.file(t, target, "0.10.0", release.ModeProduction)
	if err := os.Symlink(target, staged); err != nil {
		t.Fatal(err)
	}
	if _, _, err := Stage(staged, work, s.pub, "0.9.4", release.ModeProduction); err == nil {
		t.Fatal("followed a link")
	}
	if _, err := os.Stat(target); err != nil {
		t.Fatal("removed the link's target")
	}
	if _, err := os.Lstat(staged); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("the link stayed")
	}
	if n := entries(t, work); len(n) != 0 {
		t.Fatalf("work holds %v", n)
	}
}

// What was left from an earlier update does not get in the way.
func TestStageReplacesOld(t *testing.T) {
	s := newSigner(t)
	staged, work := stageDirs(t)
	os.WriteFile(filepath.Join(work, InstallerName), []byte("eski"), 0o644)
	s.file(t, staged, "0.10.0", release.ModeProduction)
	_, exe, err := Stage(staged, work, s.pub, "0.9.4", release.ModeProduction)
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(exe); !bytes.Equal(got, setupBytes) {
		t.Fatal("old installer kept")
	}
}

func TestWriteResult(t *testing.T) {
	path := filepath.Join(t.TempDir(), "son-guncelleme.json")
	if err := WriteResult(path, "0.10.0", errors.New("Disk\ndolu")); err != nil {
		t.Fatal(err)
	}
	var o protocol.UpdateOutcome
	b, _ := os.ReadFile(path)
	if err := json.Unmarshal(b, &o); err != nil || o.Version != "0.10.0" || o.Error != "Disk dolu" || o.At.IsZero() || !o.Valid() {
		t.Fatalf("%s: %v", b, err)
	}
	if err := WriteResult(path, "0.10.0", nil); err != nil {
		t.Fatal(err)
	}
	o = protocol.UpdateOutcome{}
	b, _ = os.ReadFile(path)
	if json.Unmarshal(b, &o); o.Error != "" || !o.Valid() {
		t.Fatalf("%s", b)
	}
}

func TestUpdatePaths(t *testing.T) {
	data := t.TempDir()
	inbox, result, reopen := updatePaths(data, config.RoleStudent)
	if inbox != filepath.Join(data, "student", config.UpdateInboxDir, config.StagedUpdate) || result != filepath.Join(data, "student", config.UpdateResult) || reopen {
		t.Errorf("student: %s %s %v", inbox, result, reopen)
	}
	inbox, result, reopen = updatePaths(data, config.RoleTeacher)
	// The teacher folder is everybody's: the result goes where only administrators write.
	if inbox != filepath.Join(data, "teacher", config.UpdateInboxDir, config.StagedUpdate) || result != filepath.Join(data, config.UpdateResult) || !reopen {
		t.Errorf("teacher: %s %s %v", inbox, result, reopen)
	}
}
