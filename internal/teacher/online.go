package teacher

import (
	"context"
	"errors"
	"io"
	"os"
	"time"

	"derslik/internal/config"
	"derslik/internal/online"
	"derslik/internal/protocol"
	"derslik/internal/release"
)

// Releases is where new versions come from: GitHub, a test server in tests.
type Releases interface {
	Latest(context.Context) (online.Latest, error)
	Download(context.Context, online.Latest, io.Writer, func(done int64)) error
	Page() string
}

// OnlinePhase is how far a new version from GitHub got.
type OnlinePhase string

const (
	OnlineNone        OnlinePhase = ""            // none, or not known
	OnlineAvailable   OnlinePhase = "available"   // newer than this program
	OnlineDownloading OnlinePhase = "downloading" //
	OnlineInstalling  OnlinePhase = "installing"  // the update task has it; this program closes
	OnlineFailed      OnlinePhase = "failed"      // see Error
)

// OnlineView is what the window shows of it, with or without the password.
type OnlineView struct {
	Phase       OnlinePhase `json:"phase"`
	Latest      string      `json:"latest"`      // the newer version
	Percent     int         `json:"percent"`     // downloaded
	Error       string      `json:"error"`       // why it failed
	Auto        bool        `json:"auto"`        // install without asking
	Portable    bool        `json:"portable"`    // only tells; Page is where to get it
	Page        string      `json:"page"`        //
	LastFailure string      `json:"lastFailure"` // why setup failed the last time
}

// onlineState is guarded by Service.omu.
type onlineState struct {
	phase   OnlinePhase
	latest  online.Latest
	percent int
	err     string
}

func (s *Service) setOnline(f func(*onlineState)) {
	s.omu.Lock()
	f(&s.online)
	s.omu.Unlock()
	s.cfg.OnChange()
}

// OnlineView describes a new version from GitHub.
func (s *Service) OnlineView() OnlineView {
	s.omu.Lock()
	o := s.online
	s.omu.Unlock()
	v := OnlineView{Phase: o.phase, Latest: o.latest.Version, Percent: o.percent, Error: o.err,
		Auto: loadSettings(s.cfg.Dir).AutoUpdate, Portable: s.cfg.Portable, LastFailure: lastFailure(s.cfg.UpdateResult, config.Version)}
	if s.cfg.Releases != nil {
		v.Page = s.cfg.Releases.Page()
	}
	return v
}

// SetAutoUpdate decides whether a new version installs at start-up without
// asking, for every Windows account of this computer.
func (s *Service) SetAutoUpdate(on bool) error {
	err := saveSettings(s.cfg.Dir, Settings{AutoUpdate: on})
	s.cfg.OnChange()
	return err
}

// CheckOnline asks GitHub for a newer version, once when the program starts.
// Without the internet it says nothing.
//
//wails:ignore
func (s *Service) CheckOnline() {
	if s.cfg.Releases == nil {
		return
	}
	l, err := s.cfg.Releases.Latest(s.ctx)
	if err != nil {
		s.cfg.Log.Info("GitHub'da yeni sürüme bakılamadı", "hata", err)
		return
	}
	if !release.Newer(l.Version, config.Version) {
		s.setOnline(func(o *onlineState) { *o = onlineState{} })
		return
	}
	s.cfg.Log.Info("GitHub'da yeni sürüm var", "sürüm", l.Version)
	s.setOnline(func(o *onlineState) { *o = onlineState{phase: OnlineAvailable, latest: l} })
	if loadSettings(s.cfg.Dir).AutoUpdate && !s.cfg.Portable {
		if err := s.installOnline(false); err != nil {
			s.cfg.Log.Warn("otomatik güncelleme kurulamadı", "hata", err)
		}
	}
}

// InstallOnline downloads the new version, checks it and installs it; this
// program closes. A file kept from an earlier try is not downloaded again.
func (s *Service) InstallOnline() error { return s.installOnline(true) }

func (s *Service) installOnline(interactive bool) error {
	if s.cfg.Portable {
		return errors.New("Taşınabilir sürüm kendini güncellemez. Yeni Ogretmen.exe dosyasını indirin.")
	}
	s.omu.Lock()
	o := s.online
	start := o.phase == OnlineAvailable || o.phase == OnlineFailed
	if start {
		s.online.phase, s.online.percent, s.online.err = OnlineDownloading, 0, ""
	}
	s.omu.Unlock()
	if !start {
		if o.phase == OnlineNone {
			return errors.New("Yeni sürüm yok.")
		}
		return errors.New("Güncelleme zaten sürüyor.")
	}
	if busy := s.busy(); busy != "" {
		s.setOnline(func(o *onlineState) { o.phase = OnlineAvailable })
		return errBusyInstall
	}
	s.cfg.OnChange()
	since := time.Now()
	byTask := false
	u, err := s.fileFor(o.latest)
	if err == nil {
		byTask, err = installFile(s.cfg, s.busy(), u, interactive)
	}
	if errors.Is(err, errBusyInstall) {
		s.setOnline(func(o *onlineState) { o.phase = OnlineAvailable })
		return err
	}
	if err != nil {
		s.cfg.Log.Warn("güncelleme kurulamadı", "sürüm", o.latest.Version, "hata", err)
		s.setOnline(func(o *onlineState) { o.phase, o.err = OnlineFailed, protocol.ShortReason(err.Error()) })
		return err
	}
	s.setOnline(func(o *onlineState) { o.phase, o.percent = OnlineInstalling, 100 })
	if byTask {
		go s.watchTask(o.latest.Version, since)
	}
	return nil
}

// fileFor gives the update file of version l: the one kept from an earlier
// try or chosen by hand, or else the download, kept as the chosen update file
// only once its signature and version are right.
func (s *Service) fileFor(l online.Latest) (*updateFile, error) {
	dir := updateDir(s.cfg.Dir)
	if u := loadUpdate(dir, s.cfg.ReleaseKey, releaseMode(s.cfg), config.Version); u != nil && u.h.Version == l.Version {
		return u, nil
	}
	if l.URL == "" {
		return nil, errors.New("Güncelleme dosyası artık yok. Dosyayı yeniden seçin.")
	}
	tmp, err := os.CreateTemp("", "sinif-indirilen-*"+release.Extension)
	if err != nil {
		return nil, err
	}
	defer os.Remove(tmp.Name())
	err = s.cfg.Releases.Download(s.ctx, l, tmp, func(done int64) {
		p := int(done * 100 / max(l.Size, 1))
		s.omu.Lock()
		changed := p != s.online.percent
		s.online.percent = p
		s.omu.Unlock()
		if changed {
			s.cfg.OnChange()
		}
	})
	if err = errors.Join(err, tmp.Close()); err != nil {
		return nil, err
	}
	u, err := chooseUpdate(dir, tmp.Name(), s.cfg.ReleaseKey, releaseMode(s.cfg), config.Version)
	if err != nil {
		return nil, err
	}
	if u.h.Version != l.Version {
		return nil, errors.New("İndirilen dosyanın sürümü beklenenden farklı.")
	}
	if srv, err := s.open(); err == nil {
		srv.mu.Lock()
		srv.update = u
		srv.mu.Unlock()
	}
	return u, nil
}

// busy says why nothing may be updated now: only a logged-in teacher can be
// teaching.
func (s *Service) busy() string {
	if srv, err := s.open(); err == nil {
		return srv.busy()
	}
	return ""
}
