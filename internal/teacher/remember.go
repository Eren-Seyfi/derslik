package teacher

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/wailsapp/wails/v3/pkg/application"

	"derslik/internal/config"
	"derslik/internal/identity"
)

// The password is asked once for each Windows user. The identity is then kept
// in that user's own folder (RememberDir, under %LOCALAPPDATA%), which other
// users cannot write, protected by Windows for that user alone (user-scope
// DPAPI). Windows does not check the scope when it unprotects, so the folder is
// what keeps others from putting a file of their own there.
//
// Each copy is bound to the vault and to a random generation in the shared
// teacher folder: a new password, a restored backup or Lock makes every copy
// useless, in every user's profile. The vault stays as it is, and backups still
// ask for the password.

const generationSize = 32

type generationFile struct {
	Value []byte `json:"value"`
}

// rememberPath is the current user's copy for this teacher folder, or empty if
// remembering is off.
func (s *Service) rememberPath() string {
	if s.cfg.RememberDir == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(s.cfg.Dir))
	return filepath.Join(s.cfg.RememberDir, "ogretmen-"+hex.EncodeToString(sum[:8])+".json")
}

func (s *Service) generationPath() string {
	return filepath.Join(s.cfg.Dir, config.RememberGeneration)
}

// binding ties a copy to this vault and generation. Only remember makes a
// generation; without one nothing remembered is valid.
func (s *Service) binding(create bool) ([]byte, error) {
	vault, err := os.ReadFile(s.identityPath())
	if err != nil {
		return nil, err
	}
	var gen generationFile
	err = config.ReadJSON(s.generationPath(), &gen)
	if create && (errors.Is(err, fs.ErrNotExist) || (err == nil && len(gen.Value) != generationSize)) {
		gen, err = s.newGeneration()
	}
	if err != nil {
		return nil, err
	}
	if len(gen.Value) != generationSize {
		return nil, errors.New("kuşak dosyası bozuk")
	}
	vaultSum := sha256.Sum256(vault)
	h := sha256.New()
	h.Write([]byte("sinif-remembered-v1"))
	h.Write(vaultSum[:])
	h.Write(gen.Value)
	return h.Sum(nil), nil
}

// newGeneration makes every remembered copy useless.
func (s *Service) newGeneration() (generationFile, error) {
	gen := generationFile{Value: make([]byte, generationSize)}
	rand.Read(gen.Value) // never fails
	return gen, config.WriteJSON(s.generationPath(), gen)
}

// remember keeps the opened identity for this user. Failing only means the
// password is asked next time.
func (s *Service) remember(id *identity.Identity) {
	path := s.rememberPath()
	if path == "" {
		return
	}
	err := os.MkdirAll(filepath.Dir(path), 0o700)
	var binding []byte
	if err == nil {
		binding, err = s.binding(true)
	}
	if err == nil {
		err = identity.SaveUser(path, id, binding)
	}
	if err != nil {
		s.cfg.Log.Warn("öğretmen kimliği hatırlanamadı", "hata", err)
	}
}

// dropLegacy removes the copies of 0.9.1 and 0.9.2, which lay where every user
// could write and are never used.
func (s *Service) dropLegacy() error {
	paths, err := filepath.Glob(filepath.Join(s.cfg.Dir, config.LegacyRemembered))
	if err != nil {
		return err
	}
	var errs []error
	for _, p := range paths {
		if err := os.Remove(p); err != nil && !errors.Is(err, fs.ErrNotExist) {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// dropMine removes this user's copy.
func (s *Service) dropMine() error {
	if path := s.rememberPath(); path != "" {
		if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	return nil
}

// Resume opens the identity remembered for this user, if it is bound to this
// vault and generation. Anything else is dropped and the password is asked.
//
//wails:ignore
func (s *Service) Resume() error {
	s.login.Lock()
	defer s.login.Unlock()
	if err := s.dropLegacy(); err != nil {
		s.cfg.Log.Warn("eski hatırlanan kimlik silinemedi", "hata", err)
	}
	if _, err := s.open(); err == nil {
		return nil
	}
	path := s.rememberPath()
	if path == "" {
		return nil
	}
	if _, err := os.Stat(path); errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	binding, err := s.binding(false)
	var id *identity.Identity
	if err == nil {
		id, err = identity.LoadUser(path, binding)
	}
	if err != nil {
		s.cfg.Log.Warn("hatırlanan öğretmen kimliği kullanılmadı", "hata", err)
		return s.dropMine()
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
	if err := s.DevLogin(); err != nil {
		s.cfg.Log.Warn("geliştirme parolası kullanılamadı", "hata", err)
	}
	return nil
}

// DevLogin types the development password, so that trying things out needs no
// password: on first use it becomes the teacher password. A vault made with
// another password keeps asking for it, and a wrong try does not make the
// person at the window wait.
//
//wails:ignore
func (s *Service) DevLogin() error {
	if s.cfg.DevPassword == "" {
		return nil
	}
	if _, err := os.Stat(s.identityPath()); errors.Is(err, fs.ErrNotExist) {
		return s.SetPassword(s.cfg.DevPassword)
	}
	s.login.Lock()
	defer s.login.Unlock()
	if _, err := s.open(); err == nil {
		return nil
	}
	id, err := identity.OpenVault(s.identityPath(), s.cfg.DevPassword)
	if err != nil {
		return err
	}
	s.remember(id)
	return s.start(id)
}

// Lock closes the program behind the password again, for every Windows user of
// this computer until the password is typed. The lesson, the broadcast,
// control and student locks end as when the program closes.
func (s *Service) Lock() error {
	s.login.Lock()
	defer s.login.Unlock()
	s.mu.Lock()
	srv := s.server
	s.server = nil
	s.mu.Unlock()
	if srv != nil {
		srv.Close()
	}
	defer s.cfg.OnChange()
	_, err := s.newGeneration()
	if err := errors.Join(err, s.dropMine(), s.dropLegacy()); err != nil {
		return fmt.Errorf("Hatırlanan parola silinemedi. (%w)", err)
	}
	return nil
}
