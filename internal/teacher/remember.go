package teacher

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/wailsapp/wails/v3/pkg/application"

	"derslik/internal/identity"
)

// The password is asked once on each computer: the identity is then kept as the
// student keeps its own, protected by Windows for this computer only (DPAPI).
// Whoever opens the program on this computer can teach without a password,
// until Lock. The vault stays as it is, so the password still opens it, and
// backups still ask for it.

func (s *Service) rememberPath() string { return filepath.Join(s.cfg.Dir, "remembered.json") }

// remember keeps the opened identity. Failing only means the password is
// asked next time.
func (s *Service) remember(id *identity.Identity) {
	if err := identity.SaveMachine(s.rememberPath(), id); err != nil {
		s.cfg.Log.Warn("öğretmen kimliği hatırlanamadı", "hata", err)
	}
}

func (s *Service) forget() error {
	if err := os.Remove(s.rememberPath()); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// Resume opens the remembered identity, if it belongs to this computer's vault.
// Anything else is dropped and the password is asked.
//
//wails:ignore
func (s *Service) Resume() error {
	s.login.Lock()
	defer s.login.Unlock()
	if _, err := s.open(); err == nil {
		return nil
	}
	id, err := identity.LoadMachine(s.rememberPath())
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err == nil {
		var vault identity.Fingerprint
		if vault, err = identity.VaultFingerprint(s.identityPath()); err == nil && vault != id.Fingerprint() {
			err = errors.New("başka bir öğretmen kimliğine ait")
		}
	}
	if err != nil {
		s.cfg.Log.Warn("hatırlanan öğretmen kimliği kullanılmadı", "hata", err)
		return s.forget()
	}
	return s.start(id)
}

// ServiceStartup opens the remembered identity when the program starts.
//
//wails:ignore
func (s *Service) ServiceStartup(context.Context, application.ServiceOptions) error {
	if err := s.Resume(); err != nil {
		s.cfg.Log.Warn("öğretmen kimliği açılamadı", "hata", err)
	}
	return nil
}

// Lock closes the program behind the password again, and forgets it on this
// computer until it is typed next time. The lesson, the broadcast, control and
// student locks end as when the program closes.
func (s *Service) Lock() error {
	s.login.Lock()
	defer s.login.Unlock()
	s.mu.Lock()
	srv := s.server
	s.server = nil
	s.mu.Unlock()
	err := s.forget()
	if srv != nil {
		srv.Close()
	}
	s.cfg.OnChange()
	return err
}
