package teacher

import (
	"bytes"
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Four pages become four pictures, numbered in page order; files already
// there are counted before anything is written over them.
func TestBoardExportPictures(t *testing.T) {
	dir := t.TempDir()
	var asked BoardFile
	s := boardService(t, func(save bool, kind BoardFile, name string) (string, error) {
		asked = kind
		return dir, nil
	})
	prefix := "Tahta-" + time.Now().Format("2006-01-02") + "-sayfa-"
	os.WriteFile(filepath.Join(dir, prefix+"2.png"), []byte("old"), 0o600)
	os.WriteFile(filepath.Join(dir, prefix+"9.png"), []byte("other"), 0o600) // not one of the four

	e, err := s.StartBoardExport(BoardFilePictures, 4)
	if err != nil || !e.Chosen || e.Existing != 1 || asked != BoardFilePictures {
		t.Fatal(e, err, asked)
	}
	pages := [][]byte{}
	for i, c := range []color.NRGBA{{255, 0, 0, 255}, {0, 255, 0, 255}, {0, 0, 255, 255}, {9, 9, 9, 255}} {
		pages = append(pages, testPage(t, c))
		if err := s.AddBoardPage(i+1, pages[i]); err != nil {
			t.Fatal(err)
		}
	}
	n, err := s.FinishBoardExport()
	if err != nil || n != 4 {
		t.Fatal(n, err)
	}
	for i, want := range pages {
		got, err := os.ReadFile(filepath.Join(dir, prefix+string(rune('1'+i))+".png"))
		if err != nil || !bytes.Equal(got, want) {
			t.Fatalf("page %d: %v", i+1, err)
		}
	}
	if err := s.AddBoardPage(1, pages[0]); err == nil {
		t.Fatal("a page after the end was taken")
	}
}

// The PDF gets its extension and holds every page.
func TestBoardExportPDF(t *testing.T) {
	dir := t.TempDir()
	s := boardService(t, func(save bool, kind BoardFile, name string) (string, error) {
		if !save || kind != BoardFilePDF || !strings.HasSuffix(name, ".pdf") {
			t.Errorf("asked %v %v %q", save, kind, name)
		}
		return filepath.Join(dir, "ders"), nil
	})
	if e, err := s.StartBoardExport(BoardFilePDF, 2); err != nil || !e.Chosen {
		t.Fatal(e, err)
	}
	for n := 1; n <= 2; n++ {
		if err := s.AddBoardPage(n, testPage(t, color.White)); err != nil {
			t.Fatal(err)
		}
	}
	if n, err := s.FinishBoardExport(); err != nil || n != 2 {
		t.Fatal(n, err)
	}
	doc, err := os.ReadFile(filepath.Join(dir, "ders.pdf"))
	if err != nil || !bytes.Contains(doc, []byte("/Count 2")) {
		t.Fatal(err)
	}
}

// Pages come in order and complete; nothing is written for a cancelled or
// unfinished export, or when no place was chosen.
func TestBoardExportRefused(t *testing.T) {
	dir := t.TempDir()
	s := boardService(t, func(bool, BoardFile, string) (string, error) { return "", nil })
	if e, err := s.StartBoardExport(BoardFilePDF, 2); err != nil || e.Chosen {
		t.Fatal(e, err)
	}
	if err := s.AddBoardPage(1, testPage(t, color.White)); err == nil {
		t.Fatal("a page without an export")
	}
	for _, n := range []int{0, maxBoardPages + 1} {
		if _, err := s.StartBoardExport(BoardFilePDF, n); err == nil {
			t.Errorf("%d pages", n)
		}
	}
	if _, err := s.StartBoardExport(BoardFileBoard, 1); err == nil {
		t.Error("exported as a board file")
	}

	s.cfg.PickBoard = func(bool, BoardFile, string) (string, error) { return filepath.Join(dir, "x.pdf"), nil }
	s.StartBoardExport(BoardFilePDF, 2)
	if err := s.AddBoardPage(2, testPage(t, color.White)); err == nil {
		t.Fatal("page 2 before page 1")
	}
	s.AddBoardPage(1, testPage(t, color.White))
	if _, err := s.FinishBoardExport(); err == nil {
		t.Fatal("finished with a page missing")
	}
	s.StartBoardExport(BoardFilePDF, 1)
	s.AddBoardPage(1, testPage(t, color.White))
	s.CancelBoardExport()
	if _, err := s.FinishBoardExport(); err == nil {
		t.Fatal("finished a cancelled export")
	}
	if _, err := os.Stat(filepath.Join(dir, "x.pdf")); err == nil {
		t.Fatal("a PDF was written")
	}
}
