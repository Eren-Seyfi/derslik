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

	"derslik/internal/config"
	"derslik/internal/protocol"
	"derslik/internal/release"
)

var errBusyInstall = errors.New("Ders, yayın, kilit veya dosya gönderimi sürerken güncelleme kurulmaz.")

// stageUpdate leaves the kept file u for the update task, which copies it to a
// folder only administrators write and checks it again there. The inbox lies
// in the folder every user may write, so a link is refused and the copy is
// checked before it takes the name the task looks for.
func stageUpdate(dir string, u *updateFile, key ed25519.PublicKey) error {
	inbox := filepath.Join(dir, config.UpdateInboxDir)
	if err := os.Mkdir(inbox, 0o755); err != nil && !errors.Is(err, fs.ErrExist) {
		return err
	}
	root, err := openUpdateDir(inbox)
	if err != nil {
		return err
	}
	defer root.Close()
	in, err := os.Open(u.path)
	if err != nil {
		return err
	}
	defer in.Close()
	var out *os.File
	var name string
	for {
		name = fmt.Sprintf(".gelen-%d", rand.Uint64())
		out, err = root.OpenFile(name, os.O_RDWR|os.O_CREATE|os.O_EXCL, 0o644)
		if !errors.Is(err, fs.ErrExist) {
			break
		}
	}
	if err != nil {
		return err
	}
	keep := false
	defer func() {
		out.Close()
		if !keep {
			root.Remove(name)
		}
	}()
	size, err := io.Copy(out, io.LimitReader(in, release.MaxSize+1))
	if err != nil {
		return err
	}
	h, _, err := release.Verify(out, size, key)
	if err != nil {
		return err
	}
	if h != u.h {
		return errors.New("Güncelleme dosyası değişmiş. Dosyayı yeniden seçin.")
	}
	if err := out.Close(); err != nil {
		return err
	}
	if err := root.Rename(name, config.StagedUpdate); err != nil {
		return err
	}
	keep = true
	return nil
}

// installFile installs the kept file u on this computer. The update task does
// it without asking for administrator rights; byTask says it went that way.
// Only when somebody pressed a button, and the task is missing (an older
// setup), Windows is asked instead. busy says why it may not happen now.
func installFile(cfg ServerConfig, busy string, u *updateFile, interactive bool) (byTask bool, err error) {
	if cfg.Portable {
		return false, errors.New("Taşınabilir sürüm kendini güncellemez. Yeni Sinif-Ogretmen dosyasını kullanın.")
	}
	if busy != "" {
		return false, errBusyInstall
	}
	if cfg.RunUpdateTask != nil {
		err := stageUpdate(cfg.Dir, u, cfg.ReleaseKey)
		if err == nil {
			if err = cfg.RunUpdateTask(); err == nil {
				cfg.Log.Info("güncelleme kuruluyor", "sürüm", u.h.Version)
				return true, nil
			}
		}
		if !interactive {
			return false, err
		}
		cfg.Log.Warn("güncelleme görevi çalışmadı, yönetici izni istenecek", "hata", err)
	}
	if !interactive || cfg.RunInstaller == nil {
		return false, errors.New("Kurulum başlatılamıyor.")
	}
	exe, cleanup, err := u.installer(cfg.ReleaseKey)
	if err != nil {
		return false, err
	}
	if err := cfg.RunInstaller(exe); err != nil {
		cleanup()
		return false, err
	}
	cfg.Log.Info("güncelleme kuruluyor", "sürüm", u.h.Version)
	return false, nil
}

// lastFailure is why setup could not install a newer version than own, from
// the result file at path, or "".
func lastFailure(path, own string) string {
	if path == "" {
		return ""
	}
	var o protocol.UpdateOutcome
	if config.ReadJSON(path, &o) != nil || o.Error == "" || !release.Newer(o.Version, own) {
		return ""
	}
	return o.Error
}
