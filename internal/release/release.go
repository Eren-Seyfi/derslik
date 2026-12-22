// Package release makes and checks update files. An update file is a setup
// program with its version, signed with the release key that only the
// developer holds. Nothing else may decide that a program runs with
// administrator rights on a student computer: not the teacher's key, not the
// teacher's password, not the network.
package release

import (
	"bytes"
	"crypto"
	"crypto/ed25519"
	"crypto/sha512"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
)

const (
	// MaxSize is the largest update file. Updates carry no WebView2.
	MaxSize int64 = 256 << 20
	// Extension is the suffix of update files.
	Extension = ".sinifguncelleme"

	magic     = "SINIFGUN"
	maxHeader = 1024
	sigSize   = ed25519.SignatureSize
	prefix    = len(magic) + 4
)

// Build modes, as in config.BuildMode.
const (
	ModeProduction  = "production"
	ModeDevelopment = "development"
)

var (
	ErrFormat    = errors.New("Bu bir güncelleme dosyası değil ya da dosya bozuk.")
	ErrSignature = errors.New("Güncelleme dosyasının imzası geçersiz. Dosyayı yalnızca programı geliştirenden alın.")
	ErrNotNewer  = errors.New("Bu sürüm, kurulu olandan yeni değil.")
	ErrMode      = errors.New("Bu dosya geliştirme sürümü; okullarda kullanılan programa kurulamaz.")
)

// Header describes the setup program inside an update file.
type Header struct {
	Version string `json:"version"`
	Mode    string `json:"mode"`
	Size    int64  `json:"size"` // of the setup program
}

// Newer reports whether version a is later than b. Both must be x.y.z with
// plain decimal numbers; anything else is newer than nothing.
func Newer(a, b string) bool {
	x, okA := parse(a)
	y, okB := parse(b)
	if !okA || !okB {
		return false
	}
	for i := range x {
		if x[i] != y[i] {
			return x[i] > y[i]
		}
	}
	return false
}

// Valid reports whether v is a version Newer understands.
func Valid(v string) bool { _, ok := parse(v); return ok }

func parse(v string) (out [3]int, ok bool) {
	parts := strings.Split(v, ".")
	if len(parts) != 3 {
		return out, false
	}
	for i, p := range parts {
		if p == "" || len(p) > 6 || (len(p) > 1 && p[0] == '0') || strings.TrimLeft(p, "0123456789") != "" {
			return out, false
		}
		out[i], _ = strconv.Atoi(p)
	}
	return out, true
}

func sigOptions() *ed25519.Options { return &ed25519.Options{Hash: crypto.SHA512} }

// Write makes an update file of h and the setup program. h.Size must be the
// program's size.
func Write(w io.Writer, h Header, installer io.Reader, key ed25519.PrivateKey) error {
	if !Valid(h.Version) || (h.Mode != ModeProduction && h.Mode != ModeDevelopment) || h.Size <= 0 {
		return fmt.Errorf("geçersiz başlık: %+v", h)
	}
	head, err := json.Marshal(h)
	if err != nil {
		return err
	}
	if len(head) > maxHeader || int64(prefix+len(head)+sigSize)+h.Size > MaxSize {
		return fmt.Errorf("dosya çok büyük")
	}
	sum := sha512.New()
	out := io.MultiWriter(w, sum)
	var start bytes.Buffer
	start.WriteString(magic)
	binary.Write(&start, binary.BigEndian, uint32(len(head)))
	start.Write(head)
	if _, err := out.Write(start.Bytes()); err != nil {
		return err
	}
	n, err := io.Copy(out, io.LimitReader(installer, h.Size+1))
	if err != nil {
		return err
	}
	if n != h.Size {
		return fmt.Errorf("kurulum dosyası %d bayt, başlık %d diyor", n, h.Size)
	}
	sig, err := key.Sign(nil, sum.Sum(nil), sigOptions())
	if err != nil {
		return err
	}
	_, err = w.Write(sig)
	return err
}

// Verify checks an update file of size bytes and returns its header and the
// setup program in it. Nothing in the file counts until the signature does:
// on any error the header is empty.
func Verify(r io.ReaderAt, size int64, key ed25519.PublicKey) (Header, *io.SectionReader, error) {
	var h Header
	if size > MaxSize || size < int64(prefix+sigSize) {
		return Header{}, nil, ErrFormat
	}
	start := make([]byte, prefix)
	if _, err := r.ReadAt(start, 0); err != nil || string(start[:len(magic)]) != magic {
		return Header{}, nil, ErrFormat
	}
	n := int64(binary.BigEndian.Uint32(start[len(magic):]))
	if n == 0 || n > maxHeader || int64(prefix)+n+sigSize > size {
		return Header{}, nil, ErrFormat
	}
	head := make([]byte, n)
	if _, err := r.ReadAt(head, int64(prefix)); err != nil || json.Unmarshal(head, &h) != nil {
		return Header{}, nil, ErrFormat
	}
	body := int64(prefix) + n
	if h.Size <= 0 || body+h.Size+sigSize != size || !Valid(h.Version) {
		return Header{}, nil, ErrFormat
	}
	sum := sha512.New()
	if _, err := io.Copy(sum, io.NewSectionReader(r, 0, size-sigSize)); err != nil {
		return Header{}, nil, ErrFormat
	}
	sig := make([]byte, sigSize)
	if _, err := r.ReadAt(sig, size-sigSize); err != nil {
		return Header{}, nil, ErrFormat
	}
	if len(key) != ed25519.PublicKeySize || ed25519.VerifyWithOptions(key, sum.Sum(nil), sig, sigOptions()) != nil {
		return Header{}, nil, ErrSignature
	}
	return h, io.NewSectionReader(r, body, h.Size), nil
}

// Check says whether a verified file may be installed over version installed
// in a program built in mode.
func Check(h Header, installed, mode string) error {
	switch {
	case h.Mode != ModeProduction && h.Mode != ModeDevelopment:
		return ErrMode
	case h.Mode == ModeDevelopment && mode != ModeDevelopment:
		return ErrMode
	case !Newer(h.Version, installed):
		return ErrNotNewer
	}
	return nil
}
