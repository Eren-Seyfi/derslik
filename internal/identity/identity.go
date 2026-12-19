// Package identity owns this computer's key and certificate, and the only TLS
// configurations the application uses.
package identity

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"math/big"
	"time"

	"derslik/internal/config"
)

// Fingerprint is the SHA-256 of a certificate. It is how devices are told apart.
type Fingerprint [sha256.Size]byte

func (f Fingerprint) String() string { return hex.EncodeToString(f[:]) }
func (f Fingerprint) Short() string  { return f.String()[:12] }

// Display is for people who compare two screens.
func (f Fingerprint) Display() string {
	s := f.String()
	return s[:4] + " " + s[4:8] + " " + s[8:12] + " " + s[12:16]
}
func (f Fingerprint) IsZero() bool { return f == Fingerprint{} }

func (f Fingerprint) MarshalText() ([]byte, error) { return []byte(f.String()), nil }
func (f *Fingerprint) UnmarshalText(b []byte) error {
	raw, err := hex.DecodeString(string(b))
	if err != nil || len(raw) != len(f) {
		return errors.New("geçersiz parmak izi")
	}
	copy(f[:], raw)
	if f.IsZero() {
		return errors.New("boş parmak izi")
	}
	return nil
}

func ParseFingerprint(s string) (f Fingerprint, err error) { return f, f.UnmarshalText([]byte(s)) }

type Identity struct {
	cert tls.Certificate
	fp   Fingerprint
}

func (id *Identity) Fingerprint() Fingerprint { return id.fp }

// Generate creates a new key and self-signed certificate. The subject carries
// no computer name: names are not identity.
func Generate() (*Identity, error) {
	pub, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 120))
	if err != nil {
		return nil, err
	}
	tmpl := &x509.Certificate{
		SerialNumber: serial,
		Subject:      pkix.Name{CommonName: "sinif"},
		NotBefore:    time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC),
		NotAfter:     time.Date(2120, 1, 1, 0, 0, 0, 0, time.UTC),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth, x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, pub, key)
	if err != nil {
		return nil, err
	}
	return assemble(der, key)
}

func assemble(der []byte, key ed25519.PrivateKey) (*Identity, error) {
	leaf, err := x509.ParseCertificate(der)
	if err != nil {
		return nil, err
	}
	pub, ok := leaf.PublicKey.(ed25519.PublicKey)
	if !ok || len(key) != ed25519.PrivateKeySize || !pub.Equal(key.Public()) {
		return nil, errors.New("sertifika ve anahtar uyuşmuyor")
	}
	return &Identity{
		cert: tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key, Leaf: leaf},
		fp:   sha256.Sum256(der),
	}, nil
}

func (id *Identity) seed() []byte { return id.cert.PrivateKey.(ed25519.PrivateKey).Seed() }

func fromSeed(der, seed []byte) (*Identity, error) {
	if len(seed) != ed25519.SeedSize {
		return nil, errors.New("anahtar bozuk")
	}
	return assemble(der, ed25519.NewKeyFromSeed(seed))
}

// machineFile is an identity whose key is protected by the operating system,
// not by a password: the student's for the computer, or a teacher's for one
// Windows user.
type machineFile struct {
	Certificate []byte `json:"certificate"`
	Key         []byte `json:"key"`
	Protection  string `json:"protection"`
}

// LoadMachine reads an identity written by SaveMachine.
func LoadMachine(path string) (*Identity, error) {
	return load(path, machineProtection, unprotect)
}

func SaveMachine(path string, id *Identity) error {
	return save(path, id, machineProtection, protect)
}

// LoadUser reads an identity written by SaveUser with the same binding.
//
// Windows does not check on unprotect whether a blob was protected for the
// user or for the whole computer, so a file another user could write might be
// one they made. The path must be in a folder only this user can write, such as
// under %LOCALAPPDATA%.
func LoadUser(path string, binding []byte) (*Identity, error) {
	return load(path, userProtection, func(b []byte) ([]byte, error) { return unprotectUser(b, binding) })
}

// SaveUser keeps an identity that only the current Windows user can open, and
// only while binding stays the same.
func SaveUser(path string, id *Identity, binding []byte) error {
	return save(path, id, userProtection, func(b []byte) ([]byte, error) { return protectUser(b, binding) })
}

func load(path, protection string, open func([]byte) ([]byte, error)) (*Identity, error) {
	var f machineFile
	if err := config.ReadJSON(path, &f); err != nil {
		return nil, err
	}
	if f.Protection != protection {
		return nil, fmt.Errorf("anahtar koruması %q burada kullanılamaz", f.Protection)
	}
	seed, err := open(f.Key)
	if err != nil {
		return nil, fmt.Errorf("anahtar açılamadı: %w", err)
	}
	return fromSeed(f.Certificate, seed)
}

func save(path string, id *Identity, protection string, seal func([]byte) ([]byte, error)) error {
	key, err := seal(id.seed())
	if err != nil {
		return err
	}
	return config.WriteJSON(path, machineFile{id.cert.Certificate[0], key, protection})
}

// LoadOrCreateMachine creates an identity only if none exists. A damaged file
// is an error: replacing it silently would drop the pairing.
func LoadOrCreateMachine(path string) (*Identity, error) {
	id, err := LoadMachine(path)
	if !errors.Is(err, fs.ErrNotExist) {
		return id, err
	}
	if id, err = Generate(); err != nil {
		return nil, err
	}
	return id, SaveMachine(path, id)
}
