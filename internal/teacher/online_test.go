package teacher

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"derslik/internal/config"
	"derslik/internal/online"
	"derslik/internal/protocol"
	"derslik/internal/release"
)

// fakeReleases serves one file as GitHub's newest release.
type fakeReleases struct {
	latest    online.Latest
	err       error
	file      string // served by Download
	downloads atomic.Int32
	asked     atomic.Int32
}

func (f *fakeReleases) Latest(context.Context) (online.Latest, error) {
	f.asked.Add(1)
	return f.latest, f.err
}
func (f *fakeReleases) Page() string { return "https://github.com/a/b/releases/latest" }
func (f *fakeReleases) Download(_ context.Context, _ online.Latest, w io.Writer, progress func(int64)) error {
	f.downloads.Add(1)
	data, err := os.ReadFile(f.file)
	if err != nil {
		return err
	}
	n, err := w.Write(data)
	progress(int64(n))
	return err
}

// newer is a version above this program's.
const newer = "99.0.0"

type onlineKit struct {
	svc              *Service
	rel              *fakeReleases
	tasks, installer int
	taskErr          error
}

func newOnlineKit(t *testing.T, k updateKit, version string) *onlineKit {
	o := &onlineKit{rel: &fakeReleases{latest: online.Latest{Version: newer, URL: "https://x/f", Size: 1}, file: k.file(version, release.ModeProduction)}}
	svc, err := NewService(ServerConfig{Dir: t.TempDir(), ReleaseKey: k.pub, Log: slog.New(slog.DiscardHandler), OnChange: func() {},
		Releases:      o.rel,
		RunUpdateTask: func() error { o.tasks++; return o.taskErr },
		RunInstaller:  func(string) error { o.installer++; return nil },
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(svc.Close)
	o.svc = svc
	return o
}

func TestCheckOnlineNewer(t *testing.T) {
	o := newOnlineKit(t, newUpdateKit(t), newer)
	o.svc.checkOnline(true)
	v := o.svc.OnlineView()
	if v.Phase != OnlineAvailable || v.Latest != newer || o.rel.downloads.Load() != 0 {
		t.Fatalf("%+v, %d downloads", v, o.rel.downloads.Load())
	}
}

func TestCheckOnlineSameOrError(t *testing.T) {
	o := newOnlineKit(t, newUpdateKit(t), newer)
	o.rel.latest.Version = config.Version
	o.svc.checkOnline(true)
	if v := o.svc.OnlineView(); v.Phase != OnlineNone {
		t.Fatalf("same version: %+v", v)
	}
	o.rel.err = errors.New("internet yok")
	o.svc.checkOnline(true)
	if v := o.svc.OnlineView(); v.Phase != OnlineNone || v.Error != "" {
		t.Fatalf("no internet: %+v", v)
	}
}

func TestAutoInstallsAtStart(t *testing.T) {
	o := newOnlineKit(t, newUpdateKit(t), newer)
	if err := o.svc.SetAutoUpdate(true); err != nil {
		t.Fatal(err)
	}
	o.svc.checkOnline(true)
	if v := o.svc.OnlineView(); v.Phase != OnlineInstalling || o.tasks != 1 || o.installer != 0 {
		t.Fatalf("%+v, task %d installer %d", v, o.tasks, o.installer)
	}
}

func TestAutoNeverAsksForAdmin(t *testing.T) {
	o := newOnlineKit(t, newUpdateKit(t), newer)
	o.svc.SetAutoUpdate(true)
	o.taskErr = errors.New("görev yok")
	o.svc.checkOnline(true)
	if v := o.svc.OnlineView(); v.Phase != OnlineFailed || v.Error == "" || o.installer != 0 {
		t.Fatalf("%+v, installer %d", v, o.installer)
	}
	// The button may ask Windows.
	if err := o.svc.InstallOnline(); err != nil || o.installer != 1 {
		t.Fatalf("%v, installer %d", err, o.installer)
	}
}

func TestInstallOnlineWrongVersion(t *testing.T) {
	o := newOnlineKit(t, newUpdateKit(t), "98.0.0")
	o.svc.checkOnline(true)
	if err := o.svc.InstallOnline(); err == nil {
		t.Fatal("installed another version than the release's")
	}
	if v := o.svc.OnlineView(); v.Phase != OnlineFailed || o.tasks != 0 {
		t.Fatalf("%+v, task %d", v, o.tasks)
	}
}

func TestInstallOnlineUnsigned(t *testing.T) {
	k := newUpdateKit(t)
	o := newOnlineKit(t, newUpdateKit(t), newer)
	o.svc.cfg.ReleaseKey = k.pub
	// A good file chosen before stays.
	if _, err := chooseUpdate(updateDir(o.svc.cfg.Dir), k.file(config.Version, release.ModeProduction), k.pub, release.ModeProduction, config.Version); err != nil {
		t.Fatal(err)
	}
	o.svc.checkOnline(true)
	if err := o.svc.InstallOnline(); err == nil || o.tasks != 0 {
		t.Fatalf("%v, task %d", err, o.tasks)
	}
	if u := loadUpdate(updateDir(o.svc.cfg.Dir), k.pub, release.ModeProduction, config.Version); u == nil || u.h.Version != config.Version {
		t.Fatalf("kept %+v", u)
	}
}

func TestInstallOnlineBusy(t *testing.T) {
	o := newOnlineKit(t, newUpdateKit(t), newer)
	o.svc.checkOnline(true)
	o.svc.server = &Server{cfg: o.svc.cfg, lesson: time.Now()}
	if err := o.svc.InstallOnline(); !errors.Is(err, errBusyInstall) {
		t.Fatal(err)
	}
	if v := o.svc.OnlineView(); v.Phase != OnlineAvailable || o.tasks != 0 {
		t.Fatalf("%+v, task %d", v, o.tasks)
	}
	o.svc.server = nil
}

func TestPortableOnlyTells(t *testing.T) {
	o := newOnlineKit(t, newUpdateKit(t), newer)
	o.svc.cfg.Portable = true
	o.svc.SetAutoUpdate(true)
	o.svc.checkOnline(true)
	v := o.svc.OnlineView()
	if v.Phase != OnlineAvailable || !v.Portable || v.Page == "" || o.rel.downloads.Load() != 0 {
		t.Fatalf("%+v", v)
	}
	if err := o.svc.InstallOnline(); err == nil {
		t.Fatal("portable copy installed")
	}
}

func TestSetAutoUpdate(t *testing.T) {
	o := newOnlineKit(t, newUpdateKit(t), newer)
	if o.svc.OnlineView().Auto {
		t.Fatal("on at first")
	}
	o.svc.SetAutoUpdate(true)
	if !o.svc.OnlineView().Auto || !loadSettings(o.svc.cfg.Dir).AutoUpdate {
		t.Fatal("not kept")
	}
}

// fast makes the watch of the update task take milliseconds.
func (o *onlineKit) fast(taskWithin, setupWithin time.Duration) {
	o.svc.taskWithin, o.svc.setupWithin, o.svc.watchEvery = taskWithin, setupWithin, time.Millisecond
}

// waitPhase waits for the watch to reach phase.
func (o *onlineKit) waitPhase(t *testing.T, phase OnlinePhase) OnlineView {
	t.Helper()
	for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(2 * time.Millisecond) {
		if v := o.svc.OnlineView(); v.Phase == phase {
			return v
		}
	}
	t.Fatalf("phase stays %q", o.svc.OnlineView().Phase)
	return OnlineView{}
}

func staged(o *onlineKit) string { return stagedPath(o.svc.cfg.Dir) }

// takeFile does what the update task does first: it removes the staged file.
func (o *onlineKit) takeFile(t *testing.T) {
	if err := os.Remove(staged(o)); err != nil {
		t.Error(err)
	}
}

func TestTaskNeverTakesFile(t *testing.T) {
	o := newOnlineKit(t, newUpdateKit(t), newer)
	o.fast(30*time.Millisecond, time.Hour)
	o.svc.checkOnline(true)
	if err := o.svc.InstallOnline(); err != nil {
		t.Fatal(err)
	}
	v := o.waitPhase(t, OnlineFailed)
	if !strings.Contains(v.Error, "görevi") {
		t.Fatalf("error %q", v.Error)
	}
	// Nothing installs later behind the teacher's back.
	if _, err := os.Stat(staged(o)); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("the file stays for the task")
	}
}

func TestSetupReportsFailure(t *testing.T) {
	o := newOnlineKit(t, newUpdateKit(t), newer)
	o.fast(time.Hour, time.Hour)
	o.svc.cfg.UpdateResult = filepath.Join(t.TempDir(), config.UpdateResult)
	o.svc.cfg.RunUpdateTask = func() error {
		o.takeFile(t)
		return config.WriteJSON(o.svc.cfg.UpdateResult, protocol.UpdateOutcome{Version: newer, Error: "disk dolu", At: time.Now().UTC()})
	}
	o.svc.checkOnline(true)
	o.svc.InstallOnline()
	if v := o.waitPhase(t, OnlineFailed); v.Error != "disk dolu" {
		t.Fatalf("error %q", v.Error)
	}
}

// An old result of the same version does not end the wait.
func TestOldResultIsIgnored(t *testing.T) {
	o := newOnlineKit(t, newUpdateKit(t), newer)
	o.fast(time.Hour, 50*time.Millisecond)
	o.svc.cfg.UpdateResult = filepath.Join(t.TempDir(), config.UpdateResult)
	config.WriteJSON(o.svc.cfg.UpdateResult, protocol.UpdateOutcome{Version: newer, Error: "eski", At: time.Now().Add(-time.Hour).UTC()})
	o.svc.cfg.RunUpdateTask = func() error { o.takeFile(t); return nil }
	o.svc.checkOnline(true)
	o.svc.InstallOnline()
	if v := o.waitPhase(t, OnlineFailed); v.Error == "eski" || !strings.Contains(v.Error, "bitmedi") {
		t.Fatalf("error %q", v.Error)
	}
}

// Setup closes this program when it works; until then the window says so.
func TestTaskTookFileWaits(t *testing.T) {
	o := newOnlineKit(t, newUpdateKit(t), newer)
	o.fast(20*time.Millisecond, time.Hour)
	o.svc.cfg.RunUpdateTask = func() error { o.takeFile(t); return nil }
	o.svc.checkOnline(true)
	o.svc.InstallOnline()
	time.Sleep(100 * time.Millisecond)
	if v := o.svc.OnlineView(); v.Phase != OnlineInstalling {
		t.Fatalf("%+v", v)
	}
}

func TestRetryUsesKeptFile(t *testing.T) {
	o := newOnlineKit(t, newUpdateKit(t), newer)
	o.fast(20*time.Millisecond, time.Hour)
	o.svc.checkOnline(true)
	o.svc.InstallOnline()
	o.waitPhase(t, OnlineFailed)
	o.svc.InstallOnline()
	if n := o.rel.downloads.Load(); n != 1 {
		t.Fatalf("%d downloads", n)
	}
	if o.tasks != 2 {
		t.Fatalf("%d tasks", o.tasks)
	}
}

// A file chosen by hand is watched the same way.
func TestChosenFileIsWatched(t *testing.T) {
	k := newUpdateKit(t)
	o := newOnlineKit(t, k, newer)
	o.fast(20*time.Millisecond, time.Hour)
	u, err := chooseUpdate(updateDir(o.svc.cfg.Dir), k.file(newer, release.ModeProduction), k.pub, release.ModeProduction, config.Version)
	if err != nil {
		t.Fatal(err)
	}
	o.svc.server = &Server{cfg: o.svc.cfg, update: u}
	defer func() { o.svc.server = nil }()
	if err := o.svc.InstallUpdate(); err != nil {
		t.Fatal(err)
	}
	if v := o.waitPhase(t, OnlineFailed); v.Latest != newer || o.rel.downloads.Load() != 0 {
		t.Fatalf("%+v, %d downloads", v, o.rel.downloads.Load())
	}
}

// Once the inbox is a link, the watch deletes nothing through it.
func TestWatchDeletesNothingThroughLink(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("links need rights on Windows")
	}
	o := newOnlineKit(t, newUpdateKit(t), newer)
	o.fast(30*time.Millisecond, time.Hour)
	elsewhere := t.TempDir()
	bait := filepath.Join(elsewhere, config.StagedUpdate)
	os.WriteFile(bait, []byte("x"), 0o644)
	inbox := filepath.Join(o.svc.cfg.Dir, config.UpdateInboxDir)
	o.svc.cfg.RunUpdateTask = func() error {
		// Swapped for a link while the watch runs.
		if err := os.Rename(inbox, inbox+".eski"); err != nil {
			return err
		}
		return os.Symlink(elsewhere, inbox)
	}
	o.svc.checkOnline(true)
	o.svc.InstallOnline()
	o.waitPhase(t, OnlineFailed)
	if _, err := os.Stat(bait); err != nil {
		t.Fatal("deleted through the link: ", err)
	}
}

// near says whether the Unix milliseconds ms are within a second of now.
func near(ms int64) bool { return time.Since(time.UnixMilli(ms)).Abs() < time.Second }

func TestCheckRecordsTimes(t *testing.T) {
	o := newOnlineKit(t, newUpdateKit(t), newer)
	o.svc.checkOnline(true)
	v := o.svc.OnlineView()
	if !v.Checks || !near(v.CheckedAt) || v.NextCheck != v.CheckedAt+(6*time.Hour).Milliseconds() || v.CheckError != "" {
		t.Fatalf("%+v", v)
	}
}

func TestCheckFailureRecorded(t *testing.T) {
	o := newOnlineKit(t, newUpdateKit(t), newer)
	o.svc.checkOnline(true)
	o.rel.err = errors.New("internet yok")
	o.svc.checkOnline(false)
	v := o.svc.OnlineView()
	if !near(v.CheckedAt) || v.CheckError != "GitHub'a ulaşılamadı" || v.Phase != OnlineAvailable || v.Latest != newer {
		t.Fatalf("%+v", v)
	}
}

func TestNotesOfNewerAndOwn(t *testing.T) {
	o := newOnlineKit(t, newUpdateKit(t), newer)
	o.rel.latest.Notes = "yeni"
	o.svc.checkOnline(true)
	if v := o.svc.OnlineView(); v.Notes != "yeni" || v.NotesVersion != newer {
		t.Fatalf("%+v", v)
	}
	o.rel.latest.Version, o.rel.latest.Notes = config.Version, "bu"
	o.svc.checkOnline(false)
	if v := o.svc.OnlineView(); v.Notes != "bu" || v.NotesVersion != config.Version || v.Phase != OnlineNone {
		t.Fatalf("%+v", v)
	}
}

func TestLaterCheckNeverInstalls(t *testing.T) {
	o := newOnlineKit(t, newUpdateKit(t), newer)
	o.svc.SetAutoUpdate(true)
	o.svc.checkOnline(false)
	if v := o.svc.OnlineView(); v.Phase != OnlineAvailable || o.tasks != 0 || o.rel.downloads.Load() != 0 {
		t.Fatalf("%+v, task %d, %d downloads", v, o.tasks, o.rel.downloads.Load())
	}
}

func TestCheckSkippedWhileInstalling(t *testing.T) {
	o := newOnlineKit(t, newUpdateKit(t), newer)
	o.fast(time.Hour, time.Hour)
	o.svc.SetAutoUpdate(true)
	o.svc.checkOnline(true)
	before := o.svc.OnlineView()
	if before.Phase != OnlineInstalling {
		t.Fatalf("%+v", before)
	}
	time.Sleep(5 * time.Millisecond)
	o.svc.checkOnline(false)
	if v := o.svc.OnlineView(); v.Phase != OnlineInstalling || v.CheckedAt != before.CheckedAt {
		t.Fatalf("%+v", v)
	}
}

func TestRunChecksRepeats(t *testing.T) {
	o := newOnlineKit(t, newUpdateKit(t), newer)
	o.rel.latest.Version = config.Version
	o.svc.checkEvery = 20 * time.Millisecond
	done := make(chan struct{})
	go func() { o.svc.RunChecks(); close(done) }()
	time.Sleep(150 * time.Millisecond)
	if n := o.rel.asked.Load(); n < 3 {
		t.Fatalf("asked %d times", n)
	}
	o.svc.Close()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("RunChecks goes on after Close")
	}
	n := o.rel.asked.Load()
	time.Sleep(60 * time.Millisecond)
	if o.rel.asked.Load() != n {
		t.Fatal("asked after Close")
	}
}

func TestUpdatedAt(t *testing.T) {
	dir := t.TempDir()
	result, program := filepath.Join(dir, config.UpdateResult), filepath.Join(dir, "sinif.exe")
	if !updatedAt(result, "0.11.0", program).IsZero() {
		t.Fatal("without files")
	}
	os.WriteFile(program, nil, 0o644)
	built := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	os.Chtimes(program, built, built)
	installed := time.Date(2026, 12, 20, 9, 30, 0, 0, time.UTC)
	for _, c := range []struct {
		o    protocol.UpdateOutcome
		want time.Time
	}{
		{protocol.UpdateOutcome{Version: "0.11.0", At: installed}, installed},
		{protocol.UpdateOutcome{Version: "0.11.0", Error: "disk dolu", At: installed}, built},
		{protocol.UpdateOutcome{Version: "0.12.0", At: installed}, built},
	} {
		config.WriteJSON(result, c.o)
		if got := updatedAt(result, "0.11.0", program); !got.Equal(c.want) {
			t.Fatalf("%+v: %v", c.o, got)
		}
	}
}

func TestChecksOff(t *testing.T) {
	o := newOnlineKit(t, newUpdateKit(t), newer)
	o.svc.cfg.Releases = nil
	o.svc.checkOnline(true)
	if v := o.svc.OnlineView(); v.Checks || v.NextCheck != 0 || v.CheckedAt != 0 {
		t.Fatalf("%+v", v)
	}
}
