package student

import (
	"os"
	"path/filepath"
	"testing"
)

// A link planted before --pair must not lead its files somewhere else.
func TestPairFilesDoNotFollowLinks(t *testing.T) {
	outside := t.TempDir()
	victim := filepath.Join(outside, "victim")
	if err := os.WriteFile(victim, []byte("untouched"), 0o600); err != nil {
		t.Fatal(err)
	}
	s := Store{Dir: filepath.Join(t.TempDir(), "student")}
	if err := s.Prepare(); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(victim, filepath.Join(s.Dir, "pair.log")); err != nil {
		t.Skip(err) // Windows needs a privilege for this
	}
	if err := os.Symlink(outside, filepath.Join(s.Dir, "webview")); err != nil {
		t.Skip(err)
	}

	f, err := s.CreateLog()
	if err != nil {
		t.Fatal(err)
	}
	f.WriteString("log")
	f.Close()
	if err := s.CreateWebviewDir(); err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Lstat(s.WebviewDir()); err != nil || !fi.IsDir() {
		t.Fatalf("webview directory: %v, %v", fi, err)
	}
	if data, err := os.ReadFile(victim); err != nil || string(data) != "untouched" {
		t.Fatalf("victim: %q, %v", data, err)
	}
}
