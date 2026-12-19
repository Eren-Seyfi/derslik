// Package student is everything the student computer does: pairing, staying
// connected to its teacher, and showing its screen while the indicator is up.
package student

import (
	"encoding/json"
	"errors"
	"io/fs"
	"net/netip"
	"os"
	"path/filepath"
	"time"

	"derslik/internal/acl"
	"derslik/internal/config"
	"derslik/internal/identity"
)

// Record is the one teacher this computer belongs to.
type Record struct {
	Teacher     identity.Fingerprint `json:"teacher"`
	TeacherName string               `json:"teacherName"`
	Address     netip.Addr           `json:"address,omitzero"` // typed by hand; replaces broadcast
	PairedAt    time.Time            `json:"pairedAt"`
}

// Store is the student data directory. In normal mode it is only read, except
// for the first teacher, see SaveFirst. A portable store belongs to the Windows
// user and is written without administrator rights or permissions of its own.
type Store struct {
	Dir      string
	Portable bool
}

func (s Store) identityPath() string { return filepath.Join(s.Dir, "identity.json") }
func (s Store) pairingPath() string  { return filepath.Join(s.Dir, "pairing.json") }
func (s Store) firstPath() string {
	return filepath.Join(s.Dir, config.FirstPairingDir, "pairing.json")
}

// Prepare creates the directory and repairs its permissions. Needs administrator rights.
func (s Store) Prepare() error {
	if s.Portable {
		return os.MkdirAll(s.Dir, 0o700)
	}
	if err := acl.Dir(s.Dir, s.identityPath(), s.pairingPath()); err != nil {
		return err
	}
	return acl.FirstDir(filepath.Dir(s.firstPath()))
}

// CreateIdentity loads the identity, making one if there is none. Needs
// administrator rights.
func (s Store) CreateIdentity() (*identity.Identity, error) {
	id, err := identity.LoadOrCreateMachine(s.identityPath())
	if err != nil || s.Portable {
		return id, err
	}
	return id, acl.File(s.identityPath())
}

func (s Store) Identity() (*identity.Identity, error) { return identity.LoadMachine(s.identityPath()) }

// Pairing returns nil without an error if this computer is not paired. What an
// administrator stored counts more than the first teacher.
func (s Store) Pairing() (*Record, error) {
	r, err := readRecord(s.pairingPath())
	if r == nil && err == nil {
		r, err = readRecord(s.firstPath())
	}
	return r, err
}

func readRecord(path string) (*Record, error) {
	var r Record
	err := config.ReadJSON(path, &r)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if r.Teacher.IsZero() {
		return nil, errors.New("eşleşme kaydı bozuk")
	}
	return &r, nil
}

// SaveFirst stores the first teacher of this computer. It needs no
// administrator, because it can only happen once: the file cannot be replaced,
// see acl.FirstDir.
func (s Store) SaveFirst(r Record) error {
	data, err := json.Marshal(r)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(s.firstPath(), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	return errors.Join(err, f.Sync(), f.Close())
}

// SavePairing stores any teacher. Needs administrator rights unless portable.
func (s Store) SavePairing(r Record) error {
	if err := config.WriteJSON(s.pairingPath(), r); err != nil || s.Portable {
		return err
	}
	return acl.File(s.pairingPath())
}

// stamp changes whenever the teacher does.
func (s Store) stamp() (stamp string) {
	for _, path := range []string{s.pairingPath(), s.firstPath()} {
		if fi, err := os.Stat(path); err == nil {
			stamp += path + fi.ModTime().String()
		}
	}
	return stamp
}
