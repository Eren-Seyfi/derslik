package teacher

import (
	"errors"
	"io/fs"
	"path/filepath"
	"time"

	"derslik/internal/config"
	"derslik/internal/protocol"
)

var (
	errTaskIdle  = errors.New("Güncelleme görevi çalışmadı. Bilgisayarı yeniden başlatıp yeniden deneyin ya da Sinif-Kurulum dosyasını elle çalıştırın.")
	errSetupSlow = errors.New("Kurulum bitmedi. Program kapanmadıysa Sinif-Kurulum dosyasını elle çalıştırın.")
)

// watchTask follows the update task after it was started at since. The task
// first takes the staged file; then setup closes this program, or writes why
// it could not install version. When neither happens in time, the window
// says so. A file the task never took is removed, so that it does not install
// later, at start-up, without anybody waiting for it.
func (s *Service) watchTask(version string, since time.Time) {
	fail := func(err error) {
		s.cfg.Log.Warn("güncelleme kurulamadı", "sürüm", version, "hata", err)
		s.setOnline(func(o *onlineState) { o.phase, o.err = OnlineFailed, protocol.ShortReason(err.Error()) })
	}
	// The inbox lies in the folder every user may write: it is opened once,
	// refusing a link, and looked at only through that, so that swapping it
	// later leads nowhere.
	inbox, err := openUpdateDir(filepath.Join(s.cfg.Dir, config.UpdateInboxDir))
	if err != nil {
		fail(err)
		return
	}
	defer inbox.Close()
	taken := false
	deadline := since.Add(s.taskWithin)
	tick := time.NewTicker(s.watchEvery)
	defer tick.Stop()
	for {
		select {
		case <-s.ctx.Done():
			return
		case <-tick.C:
		}
		if !taken {
			if _, err := inbox.Lstat(config.StagedUpdate); errors.Is(err, fs.ErrNotExist) {
				taken, deadline = true, time.Now().Add(s.setupWithin)
			} else if time.Now().After(deadline) {
				inbox.Remove(config.StagedUpdate) // a link goes, not what it points at
				fail(errTaskIdle)
				return
			}
			continue
		}
		if reason := s.setupFailed(version, since); reason != "" {
			fail(errors.New(reason))
			return
		}
		if time.Now().After(deadline) {
			fail(errSetupSlow)
			return
		}
	}
}

// setupFailed is why setup, started after since, could not install version,
// from the result file it writes, or "".
func (s *Service) setupFailed(version string, since time.Time) string {
	if s.cfg.UpdateResult == "" {
		return ""
	}
	var o protocol.UpdateOutcome
	// The result's time comes from the same clock; a second for rounding.
	if config.ReadJSON(s.cfg.UpdateResult, &o) != nil || o.Version != version || o.At.Before(since.Add(-time.Second)) {
		return ""
	}
	return o.Error
}
