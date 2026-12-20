package teacher

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"derslik/internal/protocol"
)

func TestScan(t *testing.T) {
	dir := t.TempDir()
	mk := func(rel, data string) {
		p := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	mk("bir/Ödev/a.txt", "abc")
	mk("iki/Ödev/b.txt", "de")
	mk("not.txt", "x")
	if err := os.Symlink("/etc", filepath.Join(dir, "bir", "Ödev", "link")); err != nil {
		t.Fatal(err)
	}
	sel, err := scan([]string{filepath.Join(dir, "bir", "Ödev"), filepath.Join(dir, "iki", "Ödev"), filepath.Join(dir, "not.txt")})
	if err != nil {
		t.Fatal(err)
	}
	var rels []string
	for _, e := range sel.entries {
		rels = append(rels, e.rel)
	}
	if want := []string{"Ödev", "Ödev/a.txt", "Ödev (2)", "Ödev (2)/b.txt", "not.txt"}; !slices.Equal(rels, want) {
		t.Fatalf("entries %q", rels)
	}
	if sel.files != 5 || sel.bytes != 6 || sel.name != "Ödev ve 2 öğe daha" {
		t.Fatalf("files %d, bytes %d, name %q", sel.files, sel.bytes, sel.name)
	}
	if p := sel.picks[0]; !p.Dir || p.Files != 1 || p.Bytes != 3 {
		t.Fatalf("pick %+v", p)
	}

	if runtime.GOOS != "windows" { // which refuses to make such a file
		mk("kötü/CON.txt", "")
		if _, err := scan([]string{filepath.Join(dir, "kötü")}); err == nil || !strings.Contains(err.Error(), "CON.txt") {
			t.Fatalf("err = %v", err)
		}
	}
	if _, err := scan(nil); err == nil {
		t.Fatal("nothing chosen, no error")
	}
	if _, err := scan([]string{filepath.Join(dir, "bir", "Ödev", "link")}); err == nil {
		t.Fatal("a link was sent")
	}
}

func TestDisplayName(t *testing.T) {
	long := Pick{Name: strings.Repeat("ö", 200)}
	for _, picks := range [][]Pick{{long}, {long, long, long}, {{Name: "a"}}} {
		if n := displayName(picks); !protocol.ValidName(n) || utf8.RuneCountInString(n) > protocol.MaxName {
			t.Errorf("%q is not valid", n)
		}
	}
	if n := displayName([]Pick{long, long}); !strings.HasSuffix(n, "… ve 1 öğe daha") {
		t.Errorf("got %q", n)
	}
}
