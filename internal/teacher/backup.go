package teacher

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"derslik/internal/config"
	"derslik/internal/identity"
	"derslik/internal/protocol"
)

const (
	backupExt  = ".sinifyedek"
	maxBackup  = 4 << 20
	maxDevices = 1000
)

// backupData is what a backup holds besides the identity.
type backupData struct {
	SavedAt time.Time `json:"savedAt"`
	Devices []Device  `json:"devices"`
}

// SaveBackup writes the identity and the device list to one file, encrypted
// with a password of its own. It asks for the teacher password again: whoever
// finds the program open could otherwise take the identity home. It returns
// the file's name, or "" if no file was chosen.
func (s *Service) SaveBackup(password, backupPassword string) (string, error) {
	srv, err := s.open()
	if err != nil {
		return "", err
	}
	s.login.Lock()
	defer s.login.Unlock()
	id, err := s.check(password)
	if err != nil {
		return "", err
	}
	// Any user of this computer can replace the file that was just checked, and
	// so choose the password it takes.
	if id.Fingerprint() != srv.id.Fingerprint() {
		return "", errors.New("Öğretmen kimliği dosyası değiştirilmiş. Yedek alınmadı.")
	}
	data, err := identity.SealBackup(srv.id, backupData{time.Now().UTC(), srv.store.List()}, backupPassword)
	if err != nil {
		return "", weak(err)
	}
	path, err := s.cfg.PickFile(true, "Sinif-"+time.Now().Format("2006-01-02")+backupExt)
	if err != nil || path == "" {
		return "", err
	}
	if !strings.EqualFold(filepath.Ext(path), backupExt) {
		path += backupExt
	}
	if err := srv.audit.write(EventBackupSaved, Device{}, ""); err != nil {
		return "", fmt.Errorf("Kayıt dosyasına yazılamadı, yedek alınmadı. (%w)", err)
	}
	if err := config.WriteFileAtomic(path, data); err != nil {
		return "", fmt.Errorf("Yedek kaydedilemedi. (%w)", err)
	}
	return filepath.Base(path), nil
}

// ChooseBackup lets the teacher pick the file for RestoreBackup and returns
// its name. The path stays here: the page cannot name files by itself.
func (s *Service) ChooseBackup() (string, error) {
	path, err := s.cfg.PickFile(false, "")
	if err != nil || path == "" {
		return "", err
	}
	s.login.Lock()
	defer s.login.Unlock()
	s.backup = path
	return filepath.Base(path), nil
}

// RestoreBackup replaces this computer's identity and device list with the
// chosen backup, and sets a new teacher password. It also helps whoever forgot
// the password, so it works while locked. The replaced files are kept.
func (s *Service) RestoreBackup(backupPassword, password string) error {
	s.login.Lock()
	defer s.login.Unlock()
	if _, err := s.open(); err == nil {
		return errors.New("Yedek, program açıkken geri yüklenemez.")
	}
	if s.backup == "" {
		return errors.New("Önce yedek dosyasını seçin.")
	}
	data, err := readLimited(s.backup, maxBackup)
	if err != nil {
		return fmt.Errorf("Yedek dosyası okunamadı. (%w)", err)
	}
	var saved backupData
	id, err := identity.OpenBackup(data, &saved, backupPassword)
	switch {
	case errors.Is(err, identity.ErrWrongPassword):
		return errors.New("Yedek parolası yanlış.")
	case err != nil || !validDevices(saved.Devices):
		return errors.New("Yedek dosyası bozuk veya bu programa ait değil.")
	}
	// Written beside the old files first, so a full disk changes nothing.
	next := s.identityPath() + ".new"
	defer os.Remove(next)
	if err := identity.SaveVault(next, id, password); err != nil {
		return weak(err)
	}
	devices := filepath.Join(s.cfg.Dir, "devices.json")
	if err := errors.Join(keepOld(s.identityPath()), keepOld(devices)); err != nil {
		return err
	}
	if err := config.WriteJSON(devices, saved.Devices); err != nil {
		return err
	}
	if err := os.Rename(next, s.identityPath()); err != nil {
		return err
	}
	s.failures, s.retryAt, s.backup = 0, time.Time{}, ""
	s.remember(id)
	if err := s.start(id); err != nil {
		return err
	}
	srv, err := s.open()
	if err != nil {
		return err
	}
	return srv.audit.write(EventBackupRestored, Device{}, "")
}

func keepOld(path string) error {
	if err := os.Rename(path, path+".old"); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

func validDevices(list []Device) bool {
	if len(list) > maxDevices {
		return false
	}
	for i, d := range list {
		if d.Fingerprint.IsZero() || !protocol.ValidName(d.Name) || !protocol.ValidName(d.Hostname) || index(list[:i], d.Fingerprint) >= 0 {
			return false
		}
	}
	return true
}

func readLimited(path string, limit int64) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err == nil && int64(len(data)) > limit {
		err = errors.New("dosya çok büyük")
	}
	return data, err
}

func weak(err error) error {
	if errors.Is(err, identity.ErrWeakPassword) {
		return fmt.Errorf("Parola en az %d karakter olmalı.", identity.MinPassword)
	}
	return err
}
