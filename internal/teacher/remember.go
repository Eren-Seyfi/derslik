package teacher

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/user"
	"path/filepath"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/application"

	"derslik/internal/config"
	"derslik/internal/identity"
)

// The password is asked once for each Windows user: the identity is then kept
// for that user alone, protected by Windows (user-scope DPAPI). Other users of
// the computer can neither open that file nor write one this user would
// accept, so they are asked for the password. The vault stays as it is, and
// backups still ask for the password. Lock forgets it for every user.

// legacyRemembered was readable by every user of the computer (0.9.1).
const legacyRemembered = "remembered.json"

// rememberPath is the current Windows user's file, or empty if the user cannot
// be told.
func (s *Service) rememberPath() string {
	u, err := user.Current()
	if err != nil || u.Uid == "" || strings.Trim(u.Uid, "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-") != "" {
		return ""
	}
	return filepath.Join(s.cfg.Dir, config.RememberedFile(u.Uid))
}

// remember keeps the opened identity. Failing only means the password is
// asked next time.
func (s *Service) remember(id *identity.Identity) {
	path := s.rememberPath()
	if path == "" {
		s.cfg.Log.Warn("öğretmen kimliği hatırlanamadı: kullanıcı belirlenemedi")
		return
	}
	if err := identity.SaveUser(path, id); err != nil {
		s.cfg.Log.Warn("öğretmen kimliği hatırlanamadı", "hata", err)
	}
}

// forget removes the remembered identity of every user.
func (s *Service) forget() error {
	paths, err := filepath.Glob(filepath.Join(s.cfg.Dir, config.RememberedPattern))
	if err != nil {
		return err
	}
	var errs []error
	for _, p := range append(paths, filepath.Join(s.cfg.Dir, legacyRemembered)) {
		if err := os.Remove(p); err != nil && !errors.Is(err, fs.ErrNotExist) {
			errs = append(errs, err)
		}
	}
	if err := errors.Join(errs...); err != nil {
		return fmt.Errorf("Hatırlanan parola silinemedi. (%w)", err)
	}
	return nil
}

// Resume opens the identity remembered for this user, if it belongs to this
// computer's vault. Anything else is dropped and the password is asked.
//
//wails:ignore
func (s *Service) Resume() error {
	s.login.Lock()
	defer s.login.Unlock()
	if err := os.Remove(filepath.Join(s.cfg.Dir, legacyRemembered)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		s.cfg.Log.Warn("eski hatırlanan kimlik silinemedi", "hata", err)
	}
	if _, err := s.open(); err == nil {
		return nil
	}
	path := s.rememberPath()
	if path == "" {
		return nil
	}
	id, err := identity.LoadUser(path)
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
		if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		return nil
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
