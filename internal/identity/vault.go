package identity

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"unicode/utf8"

	"golang.org/x/crypto/chacha20poly1305"

	"derslik/internal/config"
)

// MinPassword is the shortest teacher password, in characters.
const MinPassword = 8

var (
	ErrWrongPassword = errors.New("parola yanlış")
	ErrWeakPassword  = fmt.Errorf("parola en az %d karakter olmalı", MinPassword)
)

// kdfParams are stored with the file so they can be raised later.
type kdfParams struct {
	Name     string `json:"name"`
	Time     uint32 `json:"time"`
	MemoryKB uint32 `json:"memoryKB"`
	Threads  uint8  `json:"threads"`
	Salt     []byte `json:"salt"`
}

// defaultKDF is the second recommended option of RFC 9106.
var defaultKDF = kdfParams{Name: "argon2id", Time: 3, MemoryKB: 64 << 10, Threads: 4}

// valid bounds what an edited file can make us compute.
func (k kdfParams) valid() bool {
	return k.Name == "argon2id" && k.Time >= 1 && k.Time <= 20 && k.MemoryKB >= 8<<10 &&
		k.MemoryKB <= 1<<20 && k.Threads >= 1 && k.Threads <= 16 && len(k.Salt) >= 16 && len(k.Salt) <= 64
}

type vaultFile struct {
	Certificate []byte    `json:"certificate"`
	KDF         kdfParams `json:"kdf"`
	Nonce       []byte    `json:"nonce"`
	Key         []byte    `json:"key"`
}

// aad binds the certificate and KDF settings to the encrypted key.
func (f vaultFile) aad() []byte {
	b, err := json.Marshal([]any{"sinif-teacher-vault-v1", f.Certificate, f.KDF})
	if err != nil {
		panic(err) // only plain values inside
	}
	return b
}

// SaveVault encrypts the teacher identity with a password.
func SaveVault(path string, id *Identity, password string) error {
	if utf8.RuneCountInString(password) < MinPassword {
		return ErrWeakPassword
	}
	f := vaultFile{Certificate: id.cert.Certificate[0], KDF: defaultKDF}
	f.KDF.Salt = randomBytes(16)
	f.Nonce = randomBytes(chacha20poly1305.NonceSizeX)
	aead, err := chacha20poly1305.NewX(f.KDF.derive(password))
	if err != nil {
		return err
	}
	f.Key = aead.Seal(nil, f.Nonce, id.seed(), f.aad())
	return config.WriteJSON(path, f)
}

// OpenVault returns ErrWrongPassword if the password does not match.
func OpenVault(path, password string) (*Identity, error) {
	var f vaultFile
	if err := config.ReadJSON(path, &f); err != nil {
		return nil, err
	}
	if !f.KDF.valid() || len(f.Nonce) != chacha20poly1305.NonceSizeX {
		return nil, errors.New("öğretmen kimlik dosyası bozuk")
	}
	aead, err := chacha20poly1305.NewX(f.KDF.derive(password))
	if err != nil {
		return nil, err
	}
	seed, err := aead.Open(nil, f.Nonce, f.Key, f.aad())
	if err != nil {
		return nil, ErrWrongPassword
	}
	return fromSeed(f.Certificate, seed)
}

func randomBytes(n int) []byte {
	b := make([]byte, n)
	rand.Read(b) // never fails; aborts the program if the system has no randomness
	return b
}

// VaultFingerprint reads whose key a vault holds, without the password.
func VaultFingerprint(path string) (Fingerprint, error) {
	var f vaultFile
	if err := config.ReadJSON(path, &f); err != nil {
		return Fingerprint{}, err
	}
	if len(f.Certificate) == 0 {
		return Fingerprint{}, errors.New("öğretmen kimlik dosyası bozuk")
	}
	return sha256.Sum256(f.Certificate), nil
}
