package teacher

import (
	"bytes"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func boardService(t *testing.T, pick func(save bool, kind BoardFile, name string) (string, error)) *Service {
	t.Helper()
	s, err := NewService(ServerConfig{Dir: t.TempDir(), PickBoard: pick})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

const boardJSON = `{"format":"sinif-tahta","version":1,"pages":[{"items":[]}]}`

// A saved board comes back as it was, and gets its extension when the name
// has none.
func TestBoardFileRoundTrip(t *testing.T) {
	dir := t.TempDir()
	var asked []BoardFile
	s := boardService(t, func(save bool, kind BoardFile, name string) (string, error) {
		asked = append(asked, kind)
		if save && !strings.HasSuffix(name, boardExt) {
			t.Errorf("suggested name %q", name)
		}
		return filepath.Join(dir, "ders"), nil
	})
	saved, err := s.SaveBoard(boardJSON)
	if err != nil || !saved {
		t.Fatal(saved, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "ders"+boardExt)); err != nil {
		t.Fatal(err)
	}
	s.cfg.PickBoard = func(bool, BoardFile, string) (string, error) { return filepath.Join(dir, "ders"+boardExt), nil }
	got, err := s.OpenBoard()
	if err != nil || got != boardJSON {
		t.Fatalf("%q %v", got, err)
	}
	if asked[0] != BoardFileBoard {
		t.Fatal(asked)
	}
}

func TestBoardFileCancelled(t *testing.T) {
	s := boardService(t, func(bool, BoardFile, string) (string, error) { return "", nil })
	if saved, err := s.SaveBoard(boardJSON); saved || err != nil {
		t.Fatal(saved, err)
	}
	if got, err := s.OpenBoard(); got != "" || err != nil {
		t.Fatal(got, err)
	}
}

// Only a board is written as one, and a file too large to be one is not read.
func TestBoardFileRefused(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "x"+boardExt)
	s := boardService(t, func(bool, BoardFile, string) (string, error) { return path, nil })
	for _, bad := range []string{"", "{}", `{"format":"sinif-tahta"`, strings.Repeat(" ", maxBoardFile+1)} {
		if _, err := s.SaveBoard(bad); err == nil {
			t.Errorf("saved %.20q", bad)
		}
	}
	if _, err := os.Stat(path); err == nil {
		t.Fatal("a refused board was written")
	}
	f, _ := os.Create(path)
	f.Truncate(maxBoardFile + 1)
	f.Close()
	if _, err := s.OpenBoard(); err == nil {
		t.Fatal("read a file over the limit")
	}
}

func TestBoardPictureSaved(t *testing.T) {
	dir := t.TempDir()
	var kind BoardFile
	s := boardService(t, func(_ bool, k BoardFile, _ string) (string, error) {
		kind = k
		return filepath.Join(dir, "sayfa"), nil
	})
	var buf bytes.Buffer
	png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 4, 4)))
	if saved, err := s.SaveBoardPicture(buf.Bytes()); !saved || err != nil {
		t.Fatal(saved, err)
	}
	if kind != BoardFilePicture {
		t.Fatal(kind)
	}
	if _, err := os.Stat(filepath.Join(dir, "sayfa.png")); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SaveBoardPicture([]byte("not a png")); err == nil {
		t.Fatal("saved something that is not a picture")
	}
}
