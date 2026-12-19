package e2e

import (
	"os"
	"os/user"
	"path/filepath"
	"testing"

	"derslik/internal/config"
	"derslik/internal/identity"
	"derslik/internal/teacher"
)

// The password is asked once on a computer; Lock asks for it again.
func TestRememberPassword(t *testing.T) {
	l := newLab(t)
	first := l.teacher()
	l.svc.Close()
	me, err := user.Current()
	l.ok(err)
	remembered := filepath.Join(l.dir, config.RememberedFile(me.Uid))
	if _, err := identity.LoadUser(remembered); err != nil {
		t.Fatalf("not kept for this user: %v", err)
	}

	// The next start opens without the password, as the same teacher.
	l.open()
	l.ok(l.svc.Resume())
	if st := l.svc.State(); st.Phase != teacher.PhaseOpen {
		t.Fatalf("remembered start: %s", st.Phase)
	}
	l.ok(l.svc.StartLesson())

	// Lock ends the lesson, closes the ports and forgets the password, also for
	// other Windows users.
	someone := filepath.Join(l.dir, config.RememberedFile("S-1-5-21-1-2-3-1002"))
	l.ok(os.WriteFile(someone, []byte("{}"), 0o600))
	l.ok(l.svc.Lock())
	if _, err := os.Stat(someone); !os.IsNotExist(err) {
		t.Fatalf("another user's copy kept: %v", err)
	}
	if st := l.svc.State(); st.Phase != teacher.PhaseLocked || st.Lesson {
		t.Fatalf("after Lock: %+v", st)
	}
	if l.svc.StartLesson() == nil || l.svc.OpenAdding() == nil {
		t.Fatal("usable after Lock")
	}
	l.svc.Close()
	l.open()
	l.ok(l.svc.Resume())
	if st := l.svc.State(); st.Phase != teacher.PhaseLocked {
		t.Fatalf("Lock did not forget: %s", st.Phase)
	}

	// Typing it again remembers it again.
	l.ok(l.svc.Unlock(password))
	l.svc.Close()
	l.open()
	l.ok(l.svc.Resume())
	if st := l.svc.State(); st.Phase != teacher.PhaseOpen || l.teacher() != first {
		t.Fatalf("not remembered after Unlock: %s", st.Phase)
	}
	l.svc.Close()

	// A remembered key of another teacher is not used, and is dropped.
	other, err := identity.Generate()
	l.ok(err)
	l.ok(identity.SaveUser(remembered, other))
	l.open()
	l.ok(l.svc.Resume())
	if st := l.svc.State(); st.Phase != teacher.PhaseLocked {
		t.Fatalf("used another teacher's key: %s", st.Phase)
	}
	if _, err := os.Stat(remembered); !os.IsNotExist(err) {
		t.Fatalf("foreign key kept: %v", err)
	}

	// A damaged file is dropped too.
	l.ok(os.WriteFile(remembered, []byte("{"), 0o600))
	l.ok(l.svc.Resume())
	if st := l.svc.State(); st.Phase != teacher.PhaseLocked {
		t.Fatalf("damaged file: %s", st.Phase)
	}
	if _, err := os.Stat(remembered); !os.IsNotExist(err) {
		t.Fatalf("damaged file kept: %v", err)
	}

	// The copy of 0.9.1, which every user could open, is neither used nor kept;
	// neither is a file protected for the whole computer.
	l.ok(l.svc.Unlock(password))
	l.svc.Close()
	machine := filepath.Join(l.dir, "remembered.json")
	l.ok(copyIdentity(l, machine, remembered))
	l.open()
	l.ok(l.svc.Resume())
	if st := l.svc.State(); st.Phase != teacher.PhaseLocked {
		t.Fatalf("used a copy protected for the whole computer: %s", st.Phase)
	}
	for _, p := range []string{machine, remembered} {
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			t.Fatalf("%s kept: %v", p, err)
		}
	}
}

// copyIdentity writes the teacher identity, opened with the password, as 0.9.1
// did, and the same machine-protected file under this user's name.
func copyIdentity(l *lab, legacy, mine string) error {
	id, err := identity.OpenVault(filepath.Join(l.dir, "identity.json"), password)
	if err != nil {
		return err
	}
	if err := identity.SaveMachine(legacy, id); err != nil {
		return err
	}
	return identity.SaveMachine(mine, id)
}
