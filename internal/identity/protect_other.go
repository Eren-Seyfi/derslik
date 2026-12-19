//go:build !windows

package identity

import (
	"bytes"
	"crypto/sha256"
	"errors"
)

// Development only: on Linux the 0600 file mode is the protection.
const (
	machineProtection = "file-mode"
	userProtection    = "file-mode-user"
)

func protect(b []byte) ([]byte, error)   { return b, nil }
func unprotect(b []byte) ([]byte, error) { return b, nil }

// The binding is checked as DPAPI's entropy would be, so tests see the same.
func protectUser(b, binding []byte) ([]byte, error) {
	sum := sha256.Sum256(binding)
	return append(sum[:], b...), nil
}

func unprotectUser(b, binding []byte) ([]byte, error) {
	sum := sha256.Sum256(binding)
	if len(b) < len(sum) || !bytes.Equal(b[:len(sum)], sum[:]) {
		return nil, errors.New("bağlama uyuşmuyor")
	}
	return b[len(sum):], nil
}
