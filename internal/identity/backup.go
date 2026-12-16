package identity

import (
	"encoding/json"
	"errors"
	"unicode/utf8"

	"golang.org/x/crypto/argon2"
	"golang.org/x/crypto/chacha20poly1305"
)

const backupFormat = "sinif-yedek-v1"

var ErrBadBackup = errors.New("yedek dosyası bozuk veya bu programa ait değil")

// backupFile shows nothing but how to derive the key.
type backupFile struct {
	Format string    `json:"format"`
	KDF    kdfParams `json:"kdf"`
	Nonce  []byte    `json:"nonce"`
	Data   []byte    `json:"data"`
}

type backupContent struct {
	Certificate []byte          `json:"certificate"`
	Seed        []byte          `json:"seed"`
	Extra       json.RawMessage `json:"extra"`
}

func (f backupFile) aad() []byte {
	b, err := json.Marshal([]any{f.Format, f.KDF})
	if err != nil {
		panic(err) // only plain values inside
	}
	return b
}

// SealBackup encrypts the identity and extra with a password of their own.
func SealBackup(id *Identity, extra any, password string) ([]byte, error) {
	if utf8.RuneCountInString(password) < MinPassword {
		return nil, ErrWeakPassword
	}
	raw, err := json.Marshal(extra)
	if err != nil {
		return nil, err
	}
	plain, err := json.Marshal(backupContent{id.cert.Certificate[0], id.seed(), raw})
	if err != nil {
		return nil, err
	}
	f := backupFile{Format: backupFormat, KDF: defaultKDF, Nonce: randomBytes(chacha20poly1305.NonceSizeX)}
	f.KDF.Salt = randomBytes(16)
	aead, err := chacha20poly1305.NewX(f.KDF.derive(password))
	if err != nil {
		return nil, err
	}
	f.Data = aead.Seal(nil, f.Nonce, plain, f.aad())
	return json.Marshal(f)
}

// OpenBackup reads what SealBackup wrote and fills extra. It returns
// ErrWrongPassword if the password does not match.
func OpenBackup(data []byte, extra any, password string) (*Identity, error) {
	var f backupFile
	if json.Unmarshal(data, &f) != nil || f.Format != backupFormat || !f.KDF.valid() || len(f.Nonce) != chacha20poly1305.NonceSizeX {
		return nil, ErrBadBackup
	}
	aead, err := chacha20poly1305.NewX(f.KDF.derive(password))
	if err != nil {
		return nil, err
	}
	plain, err := aead.Open(nil, f.Nonce, f.Data, f.aad())
	if err != nil {
		return nil, ErrWrongPassword
	}
	var c backupContent
	if json.Unmarshal(plain, &c) != nil || json.Unmarshal(c.Extra, extra) != nil {
		return nil, ErrBadBackup
	}
	return fromSeed(c.Certificate, c.Seed)
}

func (k kdfParams) derive(password string) []byte {
	return argon2.IDKey([]byte(password), k.Salt, k.Time, k.MemoryKB, k.Threads, chacha20poly1305.KeySize)
}
