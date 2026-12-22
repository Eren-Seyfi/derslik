package teacher

import (
	"bytes"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"derslik/internal/config"
	"derslik/internal/protocol"
	"derslik/internal/release"
)

// chosen keeps a signed file of version in dir's update folder.
func (k updateKit) chosen(dir, version string) *updateFile {
	k.t.Helper()
	u, err := chooseUpdate(updateDir(dir), k.file(version, release.ModeProduction), k.pub, release.ModeProduction, "0.10.0")
	if err != nil {
		k.t.Fatal(err)
	}
	return u
}

func stagedPath(dir string) string {
	return filepath.Join(dir, config.UpdateInboxDir, config.StagedUpdate)
}

func TestStageUpdate(t *testing.T) {
	k := newUpdateKit(t)
	dir := t.TempDir()
	u := k.chosen(dir, "0.11.0")
	if err := stageUpdate(dir, u, k.pub); err != nil {
		t.Fatal(err)
	}
	want, _ := os.ReadFile(u.path)
	got, err := os.ReadFile(stagedPath(dir))
	if err != nil || !bytes.Equal(got, want) {
		t.Fatalf("staged %d bytes, %v", len(got), err)
	}
	left, _ := filepath.Glob(filepath.Join(dir, config.UpdateInboxDir, ".gelen-*"))
	if len(left) != 0 {
		t.Fatal(left)
	}
	// Again, over the file left before.
	if err := stageUpdate(dir, u, k.pub); err != nil {
		t.Fatal(err)
	}
}

func TestStageUpdateRefusesLink(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("links need rights on Windows")
	}
	k := newUpdateKit(t)
	dir, elsewhere := t.TempDir(), t.TempDir()
	u := k.chosen(dir, "0.11.0")
	if err := os.Symlink(elsewhere, filepath.Join(dir, config.UpdateInboxDir)); err != nil {
		t.Fatal(err)
	}
	if err := stageUpdate(dir, u, k.pub); err == nil {
		t.Fatal("wrote through a link")
	}
	if entries, _ := os.ReadDir(elsewhere); len(entries) != 0 {
		t.Fatal(entries)
	}
}

func TestStageUpdateChangedFile(t *testing.T) {
	k := newUpdateKit(t)
	dir := t.TempDir()
	u := k.chosen(dir, "0.11.0")
	other, _ := os.ReadFile(k.file("0.12.0", release.ModeProduction))
	if err := os.WriteFile(u.path, other, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := stageUpdate(dir, u, k.pub); err == nil {
		t.Fatal("staged a changed file")
	}
	if _, err := os.Stat(stagedPath(dir)); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("left the changed file for the task")
	}
}

// installKit counts what installFile starts.
type installKit struct {
	cfg              ServerConfig
	tasks, installer int
	taskErr          error
}

func newInstallKit(t *testing.T, k updateKit) *installKit {
	i := &installKit{}
	i.cfg = ServerConfig{Dir: t.TempDir(), ReleaseKey: k.pub, Log: slog.New(slog.DiscardHandler),
		RunUpdateTask: func() error { i.tasks++; return i.taskErr },
		RunInstaller:  func(string) error { i.installer++; return nil },
	}
	return i
}

func TestInstallUsesTask(t *testing.T) {
	k := newUpdateKit(t)
	i := newInstallKit(t, k)
	if byTask, err := installFile(i.cfg, "", k.chosen(i.cfg.Dir, "0.11.0"), true); err != nil || !byTask {
		t.Fatal(byTask, err)
	}
	if i.tasks != 1 || i.installer != 0 {
		t.Fatalf("task %d installer %d", i.tasks, i.installer)
	}
	if _, err := os.Stat(stagedPath(i.cfg.Dir)); err != nil {
		t.Fatal(err)
	}
}

// Asking Windows for administrator rights needs somebody who pressed a button.
func TestInstallFallsBackOnlyWhenAsked(t *testing.T) {
	k := newUpdateKit(t)
	i := newInstallKit(t, k)
	i.taskErr = errors.New("görev yok")
	u := k.chosen(i.cfg.Dir, "0.11.0")
	if _, err := installFile(i.cfg, "", u, false); err == nil || i.installer != 0 {
		t.Fatalf("unasked: %v, installer %d", err, i.installer)
	}
	if byTask, err := installFile(i.cfg, "", u, true); err != nil || i.installer != 1 || byTask {
		t.Fatalf("asked: %v, installer %d, by task %v", err, i.installer, byTask)
	}
}

func TestInstallRefusedWhileBusy(t *testing.T) {
	k := newUpdateKit(t)
	i := newInstallKit(t, k)
	if _, err := installFile(i.cfg, errUpdateBusy.Error(), k.chosen(i.cfg.Dir, "0.11.0"), true); !errors.Is(err, errBusyInstall) {
		t.Fatal(err)
	}
	if i.tasks != 0 || i.installer != 0 {
		t.Fatal("started during a lesson")
	}
}

func TestSettingsRoundTrip(t *testing.T) {
	dir := t.TempDir()
	if loadSettings(dir).AutoUpdate {
		t.Fatal("on without a file")
	}
	if err := saveSettings(dir, Settings{AutoUpdate: true}); err != nil || !loadSettings(dir).AutoUpdate {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(dir, settingsFile), []byte("{bozuk"), 0o644)
	if loadSettings(dir).AutoUpdate {
		t.Fatal("broken file turns it on")
	}
}

func TestLastFailure(t *testing.T) {
	path := filepath.Join(t.TempDir(), config.UpdateResult)
	if lastFailure(path, "0.10.0") != "" || lastFailure("", "0.10.0") != "" {
		t.Fatal("without a file")
	}
	write := func(o protocol.UpdateOutcome) {
		if err := config.WriteJSON(path, o); err != nil {
			t.Fatal(err)
		}
	}
	write(protocol.UpdateOutcome{Version: "0.11.0", Error: "disk dolu"})
	if got := lastFailure(path, "0.10.0"); got != "disk dolu" {
		t.Fatal(got)
	}
	if lastFailure(path, "0.11.0") != "" {
		t.Fatal("failure of a version that is installed now")
	}
	write(protocol.UpdateOutcome{Version: "0.11.0"})
	if lastFailure(path, "0.10.0") != "" {
		t.Fatal("success is no failure")
	}
}
