package teacher

import (
	"crypto/ed25519"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strings"

	"derslik/internal/config"
	"derslik/internal/release"
)

// The update file the teacher picked lies in the teacher folder, which every
// user of this computer may write. It counts for nothing until its signature
// does, each time it is used.
type updateFile struct {
	path string
	h    release.Header
}

var (
	errOlderUpdate = fmt.Errorf("Bu dosya bu bilgisayardaki sürümden eski. (%w)", release.ErrNotNewer)
	errNoKey       = errors.New("Bu program yayın anahtarı olmadan derlenmiş; uzaktan güncelleme kapalı.")
)

// checkUpdate verifies an update file and says whether this computer, at
// version own, may hold it: the same version to hand out, or a newer one to
// install first.
func checkUpdate(path string, key ed25519.PublicKey, mode, own string) (release.Header, error) {
	if len(key) == 0 {
		return release.Header{}, errNoKey
	}
	f, err := os.Open(path)
	if err != nil {
		return release.Header{}, err
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return release.Header{}, err
	}
	if !fi.Mode().IsRegular() {
		return release.Header{}, release.ErrFormat
	}
	h, _, err := release.Verify(f, fi.Size(), key)
	if err != nil {
		return h, err
	}
	if err := release.Check(h, "0.0.0", mode); err != nil {
		return h, err
	}
	if h.Version != own && !release.Newer(h.Version, own) {
		return h, errOlderUpdate
	}
	return h, nil
}

// chooseUpdate keeps the file at src in dir, in place of any other.
func chooseUpdate(dir, src string, key ed25519.PublicKey, mode, own string) (*updateFile, error) {
	h, err := checkUpdate(src, key, mode, own)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	root, err := openUpdateDir(dir)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	name := updateName(h.Version)
	tmp, tmpName, err := tempIn(root)
	if err != nil {
		return nil, err
	}
	defer root.Remove(tmpName)
	in, err := os.Open(src)
	if err != nil {
		tmp.Close()
		return nil, err
	}
	_, err = io.Copy(tmp, in)
	in.Close()
	if err = errors.Join(err, tmp.Close()); err != nil {
		return nil, err
	}
	// What was checked may have changed since; check the copy again.
	if h, err = checkUpdate(filepath.Join(dir, tmpName), key, mode, own); err != nil {
		return nil, err
	}
	if err := root.Rename(tmpName, name); err != nil {
		return nil, err
	}
	removeOurs(root, name)
	return &updateFile{filepath.Join(dir, name), h}, nil
}

func updateName(version string) string { return "Sinif-" + version + release.Extension }

// openUpdateDir opens dir, which lies in the folder every user may write. A
// link there could lead the teacher's own rights anywhere, so it is refused,
// and the root keeps later steps inside.
func openUpdateDir(dir string) (*os.Root, error) {
	fi, err := os.Lstat(dir)
	if err != nil {
		return nil, err
	}
	if fi.Mode().Type() != fs.ModeDir {
		return nil, errors.New("Güncelleme klasörü bir bağlantı. Klasörü silip yeniden deneyin.")
	}
	return os.OpenRoot(dir)
}

// tempIn makes a new file in root for the copy of a chosen update.
func tempIn(root *os.Root) (*os.File, string, error) {
	for {
		name := fmt.Sprintf(".yeni-%d", rand.Uint64())
		f, err := root.OpenFile(name, os.O_RDWR|os.O_CREATE|os.O_EXCL, 0o644)
		if !errors.Is(err, fs.ErrExist) {
			return f, name, err
		}
	}
}

// removeOurs removes this program's other files from root: plain files only,
// by their names, never folders.
func removeOurs(root *os.Root, keep string) {
	d, err := root.Open(".")
	if err != nil {
		return
	}
	entries, _ := d.ReadDir(-1)
	d.Close()
	for _, e := range entries {
		n := e.Name()
		ours := strings.HasPrefix(n, ".yeni-") || strings.HasPrefix(n, "Sinif-") && strings.HasSuffix(n, release.Extension)
		if ours && n != keep && e.Type().IsRegular() {
			root.Remove(n)
		}
	}
}

// loadUpdate finds the file kept by chooseUpdate. One that is no longer fit is
// removed.
func loadUpdate(dir string, key ed25519.PublicKey, mode, own string) *updateFile {
	root, err := openUpdateDir(dir)
	if err != nil {
		return nil
	}
	defer root.Close()
	d, err := root.Open(".")
	if err != nil {
		return nil
	}
	entries, _ := d.ReadDir(-1)
	d.Close()
	for _, e := range entries {
		n := e.Name()
		if !strings.HasPrefix(n, "Sinif-") || !strings.HasSuffix(n, release.Extension) || !e.Type().IsRegular() {
			continue
		}
		path := filepath.Join(dir, n)
		h, err := checkUpdate(path, key, mode, own)
		if err != nil {
			if !errors.Is(err, errNoKey) {
				root.Remove(n)
			}
			continue
		}
		return &updateFile{path, h}
	}
	return nil
}

// installer copies the setup program out of the file into a new folder of
// this user's and returns its path. The copy is checked, not the shared file.
func (u *updateFile) installer(key ed25519.PublicKey) (exe string, cleanup func(), err error) {
	dir, err := os.MkdirTemp("", "sinif-guncelleme-")
	if err != nil {
		return "", nil, err
	}
	cleanup = func() { os.RemoveAll(dir) }
	defer func() {
		if err != nil {
			cleanup()
		}
	}()
	copyPath := filepath.Join(dir, "guncelleme"+release.Extension)
	if err := copyFile(u.path, copyPath); err != nil {
		return "", nil, err
	}
	f, err := os.Open(copyPath)
	if err != nil {
		return "", nil, err
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return "", nil, err
	}
	h, body, err := release.Verify(f, fi.Size(), key)
	if err != nil {
		return "", nil, err
	}
	if h != u.h {
		return "", nil, errors.New("Güncelleme dosyası değişmiş. Dosyayı yeniden seçin.")
	}
	exe = filepath.Join(dir, "SinifKurulum.exe")
	out, err := os.OpenFile(exe, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o700)
	if err != nil {
		return "", nil, err
	}
	_, err = io.Copy(out, body)
	if err = errors.Join(err, out.Close()); err != nil {
		return "", nil, err
	}
	return exe, cleanup, nil
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, io.LimitReader(in, release.MaxSize+1))
	return errors.Join(err, out.Close())
}

// UpdateView is the information page of the teacher program.
type UpdateView struct {
	Own        string         `json:"own"`        // this program's version
	Portable   bool           `json:"portable"`   // cannot update itself
	Package    string         `json:"package"`    // version of the chosen file, empty if none
	CanInstall bool           `json:"canInstall"` // the file is newer than this program
	Newest     string         `json:"newest"`     // of a student, if newer than this program
	Students   map[string]int `json:"students"`   // connected students by version
	Busy       string         `json:"busy"`       // why students cannot be updated now
	Enabled    bool           `json:"enabled"`    // built with a release key
	// LastFailure is why the last try to install a newer version failed.
	LastFailure string `json:"lastFailure"`
}

func (s *Server) ownVersion() string { return config.Version }

func (s *Server) buildMode() string { return releaseMode(s.cfg) }

// releaseMode is the kind of update files this program takes.
func releaseMode(cfg ServerConfig) string {
	if cfg.BuildMode == "" {
		return release.ModeProduction
	}
	return cfg.BuildMode
}

// ChooseUpdate asks for an update file and keeps it.
func (s *Server) ChooseUpdate() (UpdateView, error) {
	if s.cfg.PickUpdate == nil {
		return s.UpdateView(), errors.New("Dosya seçilemiyor.")
	}
	path, err := s.cfg.PickUpdate()
	if err != nil || path == "" {
		return s.UpdateView(), err
	}
	u, err := chooseUpdate(updateDir(s.cfg.Dir), path, s.cfg.ReleaseKey, s.buildMode(), s.ownVersion())
	if err != nil {
		return s.UpdateView(), err
	}
	s.mu.Lock()
	s.update = u
	s.mu.Unlock()
	s.cfg.Log.Info("güncelleme dosyası seçildi", "sürüm", u.h.Version)
	s.cfg.OnChange()
	return s.UpdateView(), nil
}

// updateDir, below the teacher folder dir, keeps the chosen update file.
func updateDir(dir string) string { return filepath.Join(dir, "guncelleme") }

// InstallUpdate installs a newer chosen file on this computer and so closes
// this program.
func (s *Server) InstallUpdate() error {
	s.mu.Lock()
	u := s.update
	s.mu.Unlock()
	if s.cfg.Portable {
		return installFile(s.cfg, "", u, true)
	}
	if u == nil || !release.Newer(u.h.Version, s.ownVersion()) {
		return errors.New("Bu bilgisayardan yeni bir güncelleme dosyası seçilmedi.")
	}
	return installFile(s.cfg, s.busy(), u, true)
}

// busy says why nothing may be updated now.
func (s *Server) busy() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.updateBusy()
}

// UpdateView describes versions for the information page.
func (s *Server) UpdateView() UpdateView {
	own := s.ownVersion()
	v := UpdateView{Own: own, Portable: s.cfg.Portable, Students: map[string]int{}, Enabled: len(s.cfg.ReleaseKey) > 0,
		LastFailure: lastFailure(s.cfg.UpdateResult, own)}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.update != nil {
		v.Package = s.update.h.Version
		v.CanInstall = release.Newer(v.Package, own) && !s.cfg.Portable
	}
	count := func(version string) {
		if version == "" {
			return
		}
		v.Students[version]++
		if release.Newer(version, own) && (v.Newest == "" || release.Newer(version, v.Newest)) {
			v.Newest = version
		}
	}
	for _, sess := range s.sessions {
		count(sess.version)
	}
	for fp := range s.updateOnly {
		count(s.versions[fp])
	}
	v.Busy = s.updateBusy()
	return v
}

// updateBusy says why students cannot be updated now. The caller holds mu.
func (s *Server) updateBusy() string {
	switch {
	case !s.lesson.IsZero(), s.broadcast != nil, s.lock.mode != LockOff, s.files != nil && s.filesActive():
		return errUpdateBusy.Error()
	}
	return ""
}

var errUpdateBusy = errors.New("Ders, yayın, kilit veya dosya gönderimi sürerken öğrenciler güncellenemez.")
