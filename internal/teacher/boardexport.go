package teacher

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"derslik/internal/config"
)

// maxBoardPages is as many pages as a board file may hold.
const maxBoardPages = 500

var errNoExport = errors.New("Kaydetme yarıda kaldı. Yeniden deneyin.")

// BoardExport is what StartBoardExport found.
type BoardExport struct {
	Chosen   bool `json:"chosen"`   // false: the teacher chose no place
	Existing int  `json:"existing"` // pictures that would be written over
}

// boardExport is the export under way: every page as a picture into a
// folder, or all of them into one PDF. Pages come one by one, in order, so
// a large board is never one message.
type boardExport struct {
	kind  BoardFile
	path  string // the folder, or the PDF file
	name  string // the folder's pictures: name + n + ".png"
	pages int
	next  int // the page expected next, from 1
	pdf   boardPDF
}

// StartBoardExport asks where to save the board's pages, as pictures in a
// folder or as one PDF. For pictures it counts those already there, so the
// window can ask before writing over them.
func (s *Service) StartBoardExport(kind BoardFile, pages int) (BoardExport, error) {
	if pages < 1 || pages > maxBoardPages || (kind != BoardFilePictures && kind != BoardFilePDF) {
		return BoardExport{}, errBoardPicture
	}
	s.CancelBoardExport()
	date := "Tahta-" + time.Now().Format("2006-01-02")
	suggested := date + pdfExt
	if kind == BoardFilePictures {
		suggested = ""
	}
	path, err := s.cfg.PickBoard(true, kind, suggested)
	if err != nil || path == "" {
		return BoardExport{}, err
	}
	e := &boardExport{kind: kind, path: path, pages: pages, next: 1}
	var found BoardExport
	if kind == BoardFilePDF {
		if !strings.EqualFold(filepath.Ext(path), pdfExt) {
			e.path += pdfExt
		}
	} else {
		e.name = date + "-sayfa-"
		for n := 1; n <= pages; n++ {
			if _, err := os.Lstat(e.picture(n)); err == nil {
				found.Existing++
			}
		}
	}
	s.emu.Lock()
	s.export = e
	s.emu.Unlock()
	found.Chosen = true
	return found, nil
}

func (e *boardExport) picture(n int) string {
	return filepath.Join(e.path, fmt.Sprintf("%s%d%s", e.name, n, pictureExt))
}

// AddBoardPage takes page n, from 1, of the export under way.
func (s *Service) AddBoardPage(n int, data []byte) error {
	s.emu.Lock()
	defer s.emu.Unlock()
	e := s.export
	if e == nil || n != e.next || n > e.pages {
		return errNoExport
	}
	if e.kind == BoardFilePDF {
		if err := e.pdf.add(data); err != nil {
			s.export = nil
			return err
		}
	} else {
		if err := checkBoardPicture(data); err != nil {
			s.export = nil
			return err
		}
		if err := config.WriteFileAtomic(e.picture(n), data); err != nil {
			s.export = nil
			return fmt.Errorf("Dosya kaydedilemedi. (%w)", err)
		}
	}
	e.next++
	return nil
}

// FinishBoardExport writes the PDF and tells how many pages were saved.
func (s *Service) FinishBoardExport() (int, error) {
	s.emu.Lock()
	e := s.export
	s.export = nil
	s.emu.Unlock()
	if e == nil || e.next != e.pages+1 {
		return 0, errNoExport
	}
	if e.kind == BoardFilePDF {
		if err := config.WriteFileAtomic(e.path, e.pdf.bytes()); err != nil {
			return 0, fmt.Errorf("Dosya kaydedilemedi. (%w)", err)
		}
	}
	return e.pages, nil
}

// CancelBoardExport drops the export under way; pictures already written stay.
func (s *Service) CancelBoardExport() {
	s.emu.Lock()
	s.export = nil
	s.emu.Unlock()
}
