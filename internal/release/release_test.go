package release

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestNewer(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{
		{"0.10.0", "0.9.4", true},
		{"1.0.0", "0.99.99", true},
		{"0.9.5", "0.9.4", true},
		{"0.9.4", "0.9.4", false},
		{"0.9.3", "0.9.4", false},
		{"1.0", "0.9.4", false},
		{"x", "0.1.0", false},
		{"0.1.0", "x", false},
		{"0.10.0", "", false},
		{"01.0.0", "0.9.0", false},
		{"-1.0.0", "0.9.0", false},
	} {
		if got := Newer(c.a, c.b); got != c.want {
			t.Errorf("Newer(%q, %q) = %v", c.a, c.b, got)
		}
	}
}

func keys(t *testing.T) (ed25519.PublicKey, ed25519.PrivateKey) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return pub, priv
}

func pack(t *testing.T, h Header, installer []byte, priv ed25519.PrivateKey) []byte {
	var b bytes.Buffer
	h.Size = int64(len(installer))
	if err := Write(&b, h, bytes.NewReader(installer), priv); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

var program = bytes.Repeat([]byte("MZ kurulum "), 5000)

func TestRoundTrip(t *testing.T) {
	pub, priv := keys(t)
	data := pack(t, Header{Version: "0.10.0", Mode: "production"}, program, priv)
	h, body, err := Verify(bytes.NewReader(data), int64(len(data)), pub)
	if err != nil {
		t.Fatal(err)
	}
	if h.Version != "0.10.0" || h.Mode != "production" || h.Size != int64(len(program)) {
		t.Fatalf("header %+v", h)
	}
	got := make([]byte, body.Size())
	if _, err := body.ReadAt(got, 0); err != nil || !bytes.Equal(got, program) {
		t.Fatalf("installer differs: %v", err)
	}
}

func TestTampered(t *testing.T) {
	pub, priv := keys(t)
	data := pack(t, Header{Version: "0.10.0", Mode: "production"}, program, priv)
	for _, at := range []int{0, 9, 14, len(data) / 2, len(data) - 70, len(data) - 1} {
		bad := bytes.Clone(data)
		bad[at] ^= 1
		if _, _, err := Verify(bytes.NewReader(bad), int64(len(bad)), pub); !errors.Is(err, ErrSignature) && !errors.Is(err, ErrFormat) {
			t.Errorf("byte %d changed: %v", at, err)
		}
	}
	other, _ := keys(t)
	// Nothing of an unsigned file is believed, not even its version.
	if h, _, err := Verify(bytes.NewReader(data), int64(len(data)), other); !errors.Is(err, ErrSignature) || h != (Header{}) {
		t.Errorf("other key: %+v, %v", h, err)
	}
	for _, n := range []int{0, 5, 20, len(data) - 64, len(data) - 1} {
		if _, _, err := Verify(bytes.NewReader(data[:n]), int64(n), pub); !errors.Is(err, ErrFormat) && !errors.Is(err, ErrSignature) {
			t.Errorf("cut at %d: %v", n, err)
		}
	}
	if _, _, err := Verify(failing{}, MaxSize+1, pub); !errors.Is(err, ErrFormat) {
		t.Errorf("too big: %v", err)
	}
	if _, _, err := Verify(bytes.NewReader(data), int64(len(data)), nil); !errors.Is(err, ErrSignature) {
		t.Errorf("no key: %v", err)
	}
}

// failing proves that a file over the limit is not read at all.
type failing struct{}

func (failing) ReadAt([]byte, int64) (int, error) { panic("read") }

func TestCheck(t *testing.T) {
	prod := Header{Version: "0.10.0", Mode: "production"}
	dev := Header{Version: "0.10.0", Mode: "development"}
	if err := Check(prod, "0.9.4", "production"); err != nil {
		t.Error(err)
	}
	if err := Check(prod, "0.10.0", "production"); !errors.Is(err, ErrNotNewer) {
		t.Errorf("same version: %v", err)
	}
	if err := Check(Header{Version: "0.9.0", Mode: "production"}, "0.9.4", "production"); !errors.Is(err, ErrNotNewer) {
		t.Errorf("older: %v", err)
	}
	if err := Check(dev, "0.9.4", "production"); !errors.Is(err, ErrMode) {
		t.Errorf("development on production: %v", err)
	}
	if err := Check(prod, "0.9.4", "development"); err != nil {
		t.Errorf("production on development: %v", err)
	}
	if err := Check(Header{Version: "0.10.0", Mode: "?"}, "0.9.4", "development"); !errors.Is(err, ErrMode) {
		t.Errorf("unknown mode: %v", err)
	}
}

func TestGenerateKey(t *testing.T) {
	path := filepath.Join(t.TempDir(), "yeni", "yayin-anahtari")
	pubText, err := GenerateKey(path)
	if err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(path)
	// Windows has no such permission bits; the key is made on Linux.
	if fi, _ := os.Stat(path); runtime.GOOS != "windows" && fi.Mode().Perm() != 0o600 {
		t.Errorf("mode %v", fi.Mode())
	}
	if _, err := GenerateKey(path); err == nil {
		t.Fatal("key replaced")
	}
	if after, _ := os.ReadFile(path); !bytes.Equal(before, after) {
		t.Fatal("key file changed")
	}
	priv, err := LoadKey(path)
	if err != nil {
		t.Fatal(err)
	}
	PublicKey = pubText
	t.Cleanup(func() { PublicKey = "" })
	pub, ok := Key()
	if !ok {
		t.Fatal("public key not read")
	}
	data := pack(t, Header{Version: "1.2.3", Mode: "production"}, program, priv)
	if _, _, err := Verify(bytes.NewReader(data), int64(len(data)), pub); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"", "zz", pubText[:10]} {
		PublicKey = bad
		if _, ok := Key(); ok {
			t.Errorf("key %q accepted", bad)
		}
	}
}
