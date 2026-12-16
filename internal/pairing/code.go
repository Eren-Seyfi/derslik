// Package pairing turns a short code typed by a person into two stored
// certificate fingerprints.
package pairing

import (
	"crypto/rand"
	"crypto/subtle"
	"errors"
	"fmt"
	"log/slog"
	"strings"
)

// alphabet leaves out 0, O, 1 and I. Its 32 symbols divide 256 evenly, so
// picking one from a random byte is unbiased.
const alphabet = "23456789ABCDEFGHJKLMNPQRSTUVWXYZ"

const (
	prefixLen = 2
	secretLen = 4
)

var ErrBadCode = errors.New("kod 6 karakter olmalı; 0, O, 1 ve I kullanılmaz")

// Code is the pairing code. Prefix is public; secret must never reach the
// network, a log or the disk.
type Code struct {
	Prefix string
	secret Secret
}

// Secret hides itself from every kind of printing and encoding. The value sits
// behind a pointer because fmt ignores Format on unexported fields: printing a
// struct that contains a Secret then shows an address, not the characters.
type Secret struct{ value *string }

const hidden = "[gizli]"

func (Secret) Format(f fmt.State, _ rune)   { f.Write([]byte(hidden)) }
func (Secret) LogValue() slog.Value         { return slog.StringValue(hidden) }
func (Secret) MarshalText() ([]byte, error) { return []byte(hidden), nil }

func makeCode(s string) Code {
	secret := s[prefixLen:]
	return Code{s[:prefixLen], Secret{&secret}}
}

func (c Code) equal(o Code) bool {
	return c.Prefix == o.Prefix && subtle.ConstantTimeCompare([]byte(*c.secret.value), []byte(*o.secret.value)) == 1
}

func newCode() Code {
	b := make([]byte, prefixLen+secretLen)
	rand.Read(b)
	for i := range b {
		b[i] = alphabet[int(b[i])%len(alphabet)]
	}
	return makeCode(string(b))
}

// ParseCode reads what a teacher typed: any case, with or without dash.
func ParseCode(s string) (Code, error) {
	s = strings.Map(func(r rune) rune {
		if r == '-' || r == ' ' || r == '\t' {
			return -1
		}
		return r
	}, strings.ToUpper(s))
	if len(s) != prefixLen+secretLen {
		return Code{}, ErrBadCode
	}
	for _, r := range s {
		if !strings.ContainsRune(alphabet, r) {
			return Code{}, ErrBadCode
		}
	}
	return makeCode(s), nil
}

// Display is for the --pair screen only: "K7M-4XP".
func (c Code) Display() string {
	v := *c.secret.value
	return c.Prefix + v[:1] + "-" + v[1:]
}
