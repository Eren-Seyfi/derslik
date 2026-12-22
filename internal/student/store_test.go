package student

import (
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"derslik/internal/identity"
)

// The store keeps the identity it made, and a teacher stored later replaces
// the earlier one.
func TestStoreKeepsIdentityAndTeacher(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("needs administrator rights")
	}
	s := Store{Dir: filepath.Join(t.TempDir(), "student")}
	if err := s.Prepare(); err != nil {
		t.Fatal(err)
	}
	id, err := s.CreateIdentity()
	if err != nil {
		t.Fatal(err)
	}
	if again, err := s.Identity(); err != nil || again.Fingerprint() != id.Fingerprint() {
		t.Fatalf("identity not kept: %v", err)
	}
	for _, name := range []string{"bir", "iki"} {
		other, err := identity.Generate()
		if err != nil {
			t.Fatal(err)
		}
		r := Record{Teacher: other.Fingerprint(), TeacherName: name, PairedAt: time.Now().UTC()}
		if err := s.SavePairing(r); err != nil {
			t.Fatal(err)
		}
		if got, err := s.Pairing(); err != nil || got == nil || got.Teacher != r.Teacher {
			t.Fatalf("%s: got %+v, %v", name, got, err)
		}
	}
}
