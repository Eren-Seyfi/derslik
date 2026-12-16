// Package student is everything the student computer does: pairing, staying
// connected to its teacher, and showing its screen while the indicator is up.
package student

import (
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

// Store is the student data directory. In normal mode it is only read.
type Store struct{ Dir string }

func (s Store) identityPath() string { return filepath.Join(s.Dir, "identity.json") }
func (s Store) pairingPath() string  { return filepath.Join(s.Dir, "pairing.json") }

// Prepare creates the directory and repairs its permissions. Needs administrator rights.
func (s Store) Prepare() error {
	return acl.Dir(s.Dir, s.identityPath(), s.pairingPath())
}

// CreateIdentity loads the identity, making one if there is none. Needs
// administrator rights.
func (s Store) CreateIdentity() (*identity.Identity, error) {
	id, err := identity.LoadOrCreateMachine(s.identityPath())
	if err != nil {
		return nil, err
	}
	return id, acl.File(s.identityPath())
}

func (s Store) Identity() (*identity.Identity, error) { return identity.LoadMachine(s.identityPath()) }

// Pairing returns nil without an error if this computer is not paired.
func (s Store) Pairing() (*Record, error) {
	var r Record
	err := config.ReadJSON(s.pairingPath(), &r)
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

func (s Store) SavePairing(r Record) error {
	if err := config.WriteJSON(s.pairingPath(), r); err != nil {
		return err
	}
	return acl.File(s.pairingPath())
}

// stamp changes whenever the pairing file is replaced.
func (s Store) stamp() string {
	fi, err := os.Stat(s.pairingPath())
	if err != nil {
		return ""
	}
	return fi.ModTime().String()
}
