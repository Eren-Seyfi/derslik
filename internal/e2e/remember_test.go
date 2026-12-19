package e2e

import (
	"os"
	"path/filepath"
	"testing"

	"derslik/internal/identity"
	"derslik/internal/teacher"
)

// The password is asked once on a computer; Lock asks for it again.
func TestRememberPassword(t *testing.T) {
	l := newLab(t)
	first := l.teacher()
	l.svc.Close()

	// The next start opens without the password, as the same teacher.
	l.open()
	l.ok(l.svc.Resume())
	if st := l.svc.State(); st.Phase != teacher.PhaseOpen {
		t.Fatalf("remembered start: %s", st.Phase)
	}
	l.ok(l.svc.StartLesson())

	// Lock ends the lesson, closes the ports and forgets the password.
	l.ok(l.svc.Lock())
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
	remembered := filepath.Join(l.dir, "remembered.json")
	l.ok(identity.SaveMachine(remembered, other))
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
}
