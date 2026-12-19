package e2e

import (
	"os"
	"path/filepath"
	"testing"

	"derslik/internal/config"
	"derslik/internal/identity"
	"derslik/internal/teacher"
)

// as starts the teacher program again as the Windows user whose own folder is
// user. Every user shares the teacher folder.
func (l *lab) as(user string) {
	l.svc.Close()
	l.user = user
	l.open()
	l.ok(l.svc.Resume())
}

func (l *lab) phase() teacher.Phase { return l.svc.State().Phase }

// The password is asked once for each Windows user. Lock, a new password and a
// restored backup make every user's copy useless.
func TestRememberPassword(t *testing.T) {
	ayse, mehmet := t.TempDir(), t.TempDir()
	l := newLab(t, func(l *lab) { l.user = ayse })
	first := l.teacher()

	// Ayşe set the password: it is not asked again, as the same teacher.
	l.as(ayse)
	if l.phase() != teacher.PhaseOpen || l.teacher() != first {
		t.Fatalf("remembered start: %s", l.phase())
	}
	l.ok(l.svc.StartLesson())

	// Mehmet, another Windows user, is asked once.
	l.as(mehmet)
	if l.phase() != teacher.PhaseLocked {
		t.Fatalf("another user got in without the password: %s", l.phase())
	}
	l.ok(l.svc.Unlock(password))
	l.as(mehmet)
	if l.phase() != teacher.PhaseOpen {
		t.Fatalf("not remembered for the second user: %s", l.phase())
	}

	// Lock ends the lesson and forgets the password for both.
	l.as(ayse)
	l.ok(l.svc.StartLesson())
	l.ok(l.svc.Lock())
	if st := l.svc.State(); st.Phase != teacher.PhaseLocked || st.Lesson {
		t.Fatalf("after Lock: %+v", st)
	}
	if l.svc.StartLesson() == nil || l.svc.OpenAdding() == nil {
		t.Fatal("usable after Lock")
	}
	for _, user := range []string{ayse, mehmet} {
		l.as(user)
		if l.phase() != teacher.PhaseLocked {
			t.Fatalf("Lock did not reach %s", user)
		}
	}

	// A backup restored with a new password makes Mehmet's copy useless too,
	// though nobody pressed Lock.
	l.as(mehmet)
	l.ok(l.svc.Unlock(password))
	l.file = filepath.Join(t.TempDir(), "yedek")
	_, err := l.svc.SaveBackup(password, backupPassword)
	l.ok(err)
	l.as(ayse)
	l.file += ".sinifyedek"
	_, err = l.svc.ChooseBackup()
	l.ok(err)
	l.ok(l.svc.RestoreBackup(backupPassword, "yeni-parola"))
	l.as(ayse)
	if l.phase() != teacher.PhaseOpen {
		t.Fatalf("not remembered after restoring: %s", l.phase())
	}
	l.as(mehmet)
	if l.phase() != teacher.PhaseLocked {
		t.Fatal("old copy opened after a new password")
	}

	// A damaged copy is dropped, and so is one without its generation.
	mine, err := filepath.Glob(filepath.Join(ayse, "*.json"))
	l.ok(err)
	if len(mine) != 1 {
		t.Fatalf("copies: %v", mine)
	}
	data, err := os.ReadFile(mine[0])
	l.ok(err)
	l.ok(os.WriteFile(mine[0], []byte("{"), 0o600))
	l.as(ayse)
	if _, err := os.Stat(mine[0]); l.phase() != teacher.PhaseLocked || !os.IsNotExist(err) {
		t.Fatalf("damaged copy: %s %v", l.phase(), err)
	}
	l.ok(os.WriteFile(mine[0], data, 0o600))
	l.ok(os.Remove(filepath.Join(l.dir, config.RememberGeneration)))
	l.as(ayse)
	if l.phase() != teacher.PhaseLocked {
		t.Fatal("opened without the generation")
	}

	// The copies of 0.9.1 and 0.9.2, in the folder every user can write, are
	// neither used nor kept.
	id, err := identity.OpenVault(filepath.Join(l.dir, "identity.json"), "yeni-parola")
	l.ok(err)
	legacy := []string{filepath.Join(l.dir, "remembered.json"), filepath.Join(l.dir, "remembered-S-1-5-21-1-2-3-1001.json")}
	for _, p := range legacy {
		l.ok(identity.SaveMachine(p, id))
	}
	l.as(ayse)
	if l.phase() != teacher.PhaseLocked {
		t.Fatal("used an old copy")
	}
	for _, p := range legacy {
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			t.Fatalf("%s kept: %v", p, err)
		}
	}

}

// A development build types its password by itself: on first use it becomes
// the teacher password, and later starts open with it. A vault with another
// password keeps asking, without a wait.
func TestDevPassword(t *testing.T) {
	l := newLab(t)
	if l.svc.State().DevPassword != "" {
		t.Fatal("password shown in a released build")
	}
	l.svc.Close()

	dev := l.reopenWith(t.TempDir(), func(n *lab) { n.devPassword = config.DevPassword })
	if dev.phase() != teacher.PhaseSetup {
		t.Fatalf("first phase %s", dev.phase())
	}
	dev.ok(dev.svc.DevLogin())
	if st := dev.svc.State(); st.Phase != teacher.PhaseOpen || st.DevPassword != config.DevPassword {
		t.Fatalf("first start: %s %q", st.Phase, st.DevPassword)
	}
	_, err := identity.OpenVault(filepath.Join(dev.dir, "identity.json"), config.DevPassword)
	dev.ok(err)
	dev.svc.Close()

	// Another Windows user, with nothing remembered, gets in too.
	again := l.reopenWith(dev.dir, func(n *lab) { n.devPassword, n.user = config.DevPassword, t.TempDir() })
	again.ok(again.svc.Resume())
	if again.phase() != teacher.PhaseLocked {
		t.Fatalf("before DevLogin: %s", again.phase())
	}
	again.ok(again.svc.DevLogin())
	if again.phase() != teacher.PhaseOpen {
		t.Fatalf("later start: %s", again.phase())
	}
	again.svc.Close()

	// The vault of the released build has a password of its own.
	old := l.reopenWith(l.dir, func(n *lab) { n.devPassword, n.user = config.DevPassword, t.TempDir() })
	if old.svc.DevLogin() == nil || old.phase() != teacher.PhaseLocked {
		t.Fatal("opened another password's vault")
	}
	old.ok(old.svc.Unlock(password)) // no wait after the program's own try
}

// reopenWith starts the teacher program on the same network with other files.
func (l *lab) reopenWith(dir string, set func(*lab)) *lab {
	n := &lab{T: l.T, dir: dir, session: l.session, udp: l.udp, pairing: l.pairing, net: l.net, screen: &desk{}}
	set(n)
	n.open()
	return n
}
