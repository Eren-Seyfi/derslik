package release

import (
	"crypto"
	"crypto/ed25519"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// The files published on GitHub are also described the way Wails v3's updater
// expects (https://wails.io/guides/updater/): a SHA256SUMS file and a signed
// Wails Update Manifest. The programs themselves still find their update by
// its name (see internal/online); these are for anybody checking a download.

// Manifest is a Wails Update Manifest, schemaVersion 1.
type Manifest struct {
	SchemaVersion int        `json:"schemaVersion"`
	Version       string     `json:"version"`
	Notes         string     `json:"notes,omitempty"`
	PublishedAt   string     `json:"publishedAt"`
	Artifacts     []Artifact `json:"artifacts"`
}

// Artifact is one file of a Manifest. Digest and Signature are standard base64.
type Artifact struct {
	URL           string `json:"url"`
	Platform      string `json:"platform"`
	Arch          string `json:"arch"`
	Filename      string `json:"filename"`
	Size          int64  `json:"size"`
	DigestAlgo    string `json:"digestAlgo"`
	Digest        string `json:"digest"`
	SignatureAlgo string `json:"signatureAlgo"`
	Signature     string `json:"signature"`
}

// MakeManifest describes files, in the order given, as downloadable from
// urlPrefix + their name. Every file is signed with key: ed25519ph over its
// SHA-512 digest, as the release key signs update files. Only Windows (amd64)
// files are published.
func MakeManifest(version, notes, urlPrefix string, at time.Time, key ed25519.PrivateKey, files ...string) (Manifest, error) {
	switch {
	case len(files) == 0:
		return Manifest{}, errors.New("dosya yok")
	case !Valid(version):
		return Manifest{}, fmt.Errorf("sürüm %q x.y.z değil", version)
	case !strings.HasPrefix(urlPrefix, "https://"):
		return Manifest{}, errors.New("adres https ile başlamalı")
	case len(key) != ed25519.PrivateKeySize:
		return Manifest{}, errors.New("yayın anahtarı yok")
	}
	m := Manifest{SchemaVersion: 1, Version: version, Notes: notes, PublishedAt: at.UTC().Format(time.RFC3339)}
	for _, f := range files {
		digest, size, err := digestOf(f, sha512.New())
		if err != nil {
			return Manifest{}, err
		}
		sig, err := key.Sign(nil, digest, &ed25519.Options{Hash: crypto.SHA512})
		if err != nil {
			return Manifest{}, err
		}
		name := filepath.Base(f)
		m.Artifacts = append(m.Artifacts, Artifact{
			URL: urlPrefix + name, Platform: "windows", Arch: "amd64", Filename: name, Size: size,
			DigestAlgo: "sha512", Digest: base64.StdEncoding.EncodeToString(digest),
			SignatureAlgo: "ed25519ph", Signature: base64.StdEncoding.EncodeToString(sig),
		})
	}
	return m, nil
}

// Checksums is the SHA256SUMS of files, in the order given: the lines
// sha256sum writes and sha256sum -c reads.
func Checksums(files ...string) (string, error) {
	var b strings.Builder
	for _, f := range files {
		digest, _, err := digestOf(f, sha256.New())
		if err != nil {
			return "", err
		}
		fmt.Fprintf(&b, "%s  %s\n", hex.EncodeToString(digest), filepath.Base(f))
	}
	return b.String(), nil
}

func digestOf(path string, h hash.Hash) ([]byte, int64, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, 0, err
	}
	defer f.Close()
	size, err := io.Copy(h, f)
	if err != nil {
		return nil, 0, err
	}
	return h.Sum(nil), size, nil
}
