package release

import (
	"crypto"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func writeFiles(t *testing.T, files map[string]string) (dir string) {
	t.Helper()
	dir = t.TempDir()
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// The manifest is the Wails Update Manifest: what wails3 updater verify and
// the endpoint provider read.
func TestManifestSignsEachFile(t *testing.T) {
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	dir := writeFiles(t, map[string]string{"Sinif-Kurulum-0.12.0-windows-amd64.exe": "kurulum", "Sinif-0.12.0.sinifguncelleme": "güncelleme"})
	at := time.Date(2026, 12, 22, 10, 30, 0, 0, time.UTC)
	m, err := MakeManifest("0.12.0", "Yenilikler", "https://github.com/a/b/releases/download/v0.12.0/", at, priv,
		filepath.Join(dir, "Sinif-Kurulum-0.12.0-windows-amd64.exe"), filepath.Join(dir, "Sinif-0.12.0.sinifguncelleme"))
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(m)
	var wire struct {
		SchemaVersion int    `json:"schemaVersion"`
		Version       string `json:"version"`
		Notes         string `json:"notes"`
		PublishedAt   string `json:"publishedAt"`
		Artifacts     []struct {
			URL, Platform, Arch, Filename, DigestAlgo, Digest, SignatureAlgo, Signature string
			Size                                                                        int64
		} `json:"artifacts"`
	}
	if err := json.Unmarshal(b, &wire); err != nil {
		t.Fatal(err)
	}
	if wire.SchemaVersion != 1 || wire.Version != "0.12.0" || wire.Notes != "Yenilikler" || wire.PublishedAt != "2026-12-22T10:30:00Z" || len(wire.Artifacts) != 2 {
		t.Fatalf("%s", b)
	}
	// In the order given: the first one matching the platform wins.
	for i, body := range []string{"kurulum", "güncelleme"} {
		a := wire.Artifacts[i]
		name := []string{"Sinif-Kurulum-0.12.0-windows-amd64.exe", "Sinif-0.12.0.sinifguncelleme"}[i]
		if a.Filename != name || a.URL != "https://github.com/a/b/releases/download/v0.12.0/"+name ||
			a.Platform != "windows" || a.Arch != "amd64" || a.Size != int64(len(body)) {
			t.Fatalf("%d: %+v", i, a)
		}
		sum := sha512.Sum512([]byte(body))
		if a.DigestAlgo != "sha512" || a.Digest != base64.StdEncoding.EncodeToString(sum[:]) || a.SignatureAlgo != "ed25519ph" {
			t.Fatalf("%d: %+v", i, a)
		}
		sig, _ := base64.StdEncoding.DecodeString(a.Signature)
		if err := ed25519.VerifyWithOptions(pub, sum[:], sig, &ed25519.Options{Hash: crypto.SHA512}); err != nil {
			t.Fatalf("%d: %v", i, err)
		}
	}
}

func TestManifestWithoutNotes(t *testing.T) {
	_, priv, _ := ed25519.GenerateKey(rand.Reader)
	dir := writeFiles(t, map[string]string{"a.exe": "a"})
	m, err := MakeManifest("0.12.0", "", "https://x/", time.Now(), priv, filepath.Join(dir, "a.exe"))
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := json.Marshal(m); strings.Contains(string(b), `"notes"`) {
		t.Fatalf("%s", b)
	}
}

func TestManifestRefuses(t *testing.T) {
	_, priv, _ := ed25519.GenerateKey(rand.Reader)
	dir := writeFiles(t, map[string]string{"a.exe": "a"})
	file := filepath.Join(dir, "a.exe")
	for name, err := range map[string]error{
		"no files":    func() error { _, err := MakeManifest("0.12.0", "", "https://x/", time.Now(), priv); return err }(),
		"bad version": func() error { _, err := MakeManifest("v0.12", "", "https://x/", time.Now(), priv, file); return err }(),
		"plain http":  func() error { _, err := MakeManifest("0.12.0", "", "http://x/", time.Now(), priv, file); return err }(),
		"no key":      func() error { _, err := MakeManifest("0.12.0", "", "https://x/", time.Now(), nil, file); return err }(),
		"missing": func() error {
			_, err := MakeManifest("0.12.0", "", "https://x/", time.Now(), priv, file+"x")
			return err
		}(),
	} {
		if err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

// SHA256SUMS is what sha256sum writes and sha256sum -c reads.
func TestChecksums(t *testing.T) {
	dir := writeFiles(t, map[string]string{"b.exe": "b", "a.exe": "a"})
	got, err := Checksums(filepath.Join(dir, "b.exe"), filepath.Join(dir, "a.exe"))
	if err != nil {
		t.Fatal(err)
	}
	line := func(name, body string) string {
		s := sha256.Sum256([]byte(body))
		return hex.EncodeToString(s[:]) + "  " + name + "\n"
	}
	if got != line("b.exe", "b")+line("a.exe", "a") {
		t.Fatalf("%q", got)
	}
}
