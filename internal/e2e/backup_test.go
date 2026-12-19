package e2e

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"derslik/internal/identity"
	"derslik/internal/teacher"
)

const backupPassword = "yedek-parolası"

// A backup moves the whole class to another computer without pairing again.
func TestRestore(t *testing.T) {
	old := newLab(t)
	p := old.pupil("PC-A")
	old.pair(p)
	old.ok(old.svc.RenameDevice(old.device("PC-A").ID, "Pencere"))
	fp := old.svc.State().Fingerprint
	old.file = filepath.Join(t.TempDir(), "yedek")
	if _, err := old.svc.SaveBackup("yanlış-parola", backupPassword); err == nil {
		t.Fatal("backup without the teacher password")
	}
	time.Sleep(1100 * time.Millisecond) // the wait after a wrong password
	if _, err := old.svc.SaveBackup(password, "kısa"); err == nil {
		t.Fatal("weak backup password accepted")
	}
	name, err := old.svc.SaveBackup(password, backupPassword)
	old.ok(err)
	if name != "yedek.sinifyedek" {
		t.Fatalf("saved as %q", name)
	}
	file := old.file + ".sinifyedek"
	data, err := os.ReadFile(file)
	old.ok(err)
	if bytes.Contains(data, []byte("PC-A")) || bytes.Contains(data, []byte("Pencere")) {
		t.Fatal("names readable in the backup")
	}
	if old.svc.RestoreBackup(backupPassword, password) == nil {
		t.Fatal("restored over an open class")
	}
	old.svc.Close()

	// The new computer has an identity of its own already, with a password
	// nobody remembers.
	dir := t.TempDir()
	l := old.reopen(dir)
	l.ok(l.svc.SetPassword("unutulan-parola"))
	l.svc.Close()
	l = old.reopen(dir)
	if l.svc.RestoreBackup(backupPassword, "yeni-parola") == nil {
		t.Fatal("restored without choosing a file")
	}
	damaged := filepath.Join(t.TempDir(), "bozuk.sinifyedek")
	l.ok(os.WriteFile(damaged, bytes.Replace(data, []byte(`"time":3`), []byte(`"time":4`), 1), 0o600))
	for path, pass := range map[string]string{damaged: backupPassword, file: "başka-parola"} {
		l.file = path
		_, err := l.svc.ChooseBackup()
		l.ok(err)
		if l.svc.RestoreBackup(pass, "yeni-parola") == nil || l.svc.State().Phase != teacher.PhaseLocked {
			t.Fatalf("restored %s", path)
		}
	}
	l.file = file
	_, err = l.svc.ChooseBackup()
	l.ok(err)
	if l.svc.RestoreBackup(backupPassword, "kısa") == nil || l.svc.State().Phase != teacher.PhaseLocked {
		t.Fatal("weak password accepted")
	}
	l.ok(l.svc.RestoreBackup(backupPassword, "yeni-parola"))
	if s := l.svc.State(); s.Fingerprint != fp || len(s.Devices) != 1 || s.Devices[0].Name != "Pencere" {
		t.Fatalf("%+v", s)
	}
	l.run(p) // was never paired with this computer
	l.status("PC-A", teacher.StatusOnline)
	l.svc.Close()

	l = old.reopen(dir)
	if l.svc.Unlock("unutulan-parola") == nil {
		t.Fatal("old password still works")
	}
	if events := auditEvents(t, dir); !strings.HasSuffix(events, "backup_restored") {
		t.Fatalf("audit: %s", events)
	}
	if _, err := os.Stat(filepath.Join(dir, "identity.json.old")); err != nil {
		t.Fatal("replaced identity not kept")
	}
}

func auditEvents(t *testing.T, dir string) string {
	data, err := os.ReadFile(filepath.Join(dir, "logs", "audit.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for line := range bytes.Lines(data) {
		var e teacher.AuditEntry
		if err := json.Unmarshal(line, &e); err != nil {
			t.Fatal(err)
		}
		names = append(names, e.Event)
	}
	return strings.Join(names, " ")
}

// Every user of the teacher's computer can write to its directory.
func TestSwappedIdentityGivesNoBackup(t *testing.T) {
	l := newLab(t)
	own, err := identity.Generate()
	l.ok(err)
	l.ok(identity.SaveVault(filepath.Join(l.dir, "identity.json"), own, "saldırgan-parolası"))
	l.file = filepath.Join(t.TempDir(), "yedek.sinifyedek")
	if _, err := l.svc.SaveBackup("saldırgan-parolası", backupPassword); err == nil {
		t.Fatal("the running identity was handed out")
	}
	if _, err := os.Stat(l.file); err == nil {
		t.Fatal("a file was written")
	}
}
