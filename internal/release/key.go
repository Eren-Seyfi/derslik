package release

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// PublicKey is the release key's public half in hexadecimal, set at build time
// from build/yayin.pub with -ldflags "-X derslik/internal/release.PublicKey=…".
// Without it the program takes no updates; nothing else changes.
var PublicKey string

// Key returns PublicKey, if it is one.
func Key() (ed25519.PublicKey, bool) {
	b, err := hex.DecodeString(PublicKey)
	if err != nil || len(b) != ed25519.PublicKeySize {
		return nil, false
	}
	return ed25519.PublicKey(b), true
}

// GenerateKey makes the release key at path and returns its public half. It
// never replaces a key: every computer trusts the one it was built with.
func GenerateKey(path string) (string, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return "", err
	}
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return "", err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		if errors.Is(err, os.ErrExist) {
			return "", fmt.Errorf("anahtar zaten var: %s", path)
		}
		return "", err
	}
	_, err = f.WriteString(hex.EncodeToString(priv.Seed()) + "\n")
	if err = errors.Join(err, f.Sync(), f.Close()); err != nil {
		os.Remove(path)
		return "", err
	}
	return hex.EncodeToString(pub), nil
}

// LoadKey reads a key made by GenerateKey.
func LoadKey(path string) (ed25519.PrivateKey, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	seed, err := hex.DecodeString(string(bytes.TrimSpace(b)))
	if err != nil || len(seed) != ed25519.SeedSize {
		return nil, fmt.Errorf("%s bir yayın anahtarı değil", path)
	}
	return ed25519.NewKeyFromSeed(seed), nil
}
