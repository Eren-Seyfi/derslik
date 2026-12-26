package teacher

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"image/png"
	"path/filepath"
	"strings"
	"time"

	"derslik/internal/config"
)

// BoardFile is what kind of file the whiteboard saves or opens.
type BoardFile string

const (
	BoardFileBoard   BoardFile = "board"   // every page, to open again
	BoardFilePicture BoardFile = "picture" // the open page as a PNG
	// BoardFilePictures is a folder for every page as a PNG.
	BoardFilePictures BoardFile = "pictures"
	BoardFilePDF      BoardFile = "pdf" // every page in one PDF
)

const (
	boardExt   = ".siniftahta"
	pictureExt = ".png"
	pdfExt     = ".pdf"
	// maxBoardFile holds a few hundred pages with photographs.
	maxBoardFile = 128 << 20
)

// boardStart is how every board file begins; the window writes it so.
const boardStart = `{"format":"sinif-tahta",`

var errNotBoard = errors.New("Bu bir tahta dosyası değil.")

// SaveBoard asks where to save the whiteboard and writes it there. False
// means the teacher chose no file. The board is only the teacher's own
// drawing: no student's screen is ever in it.
func (s *Service) SaveBoard(content string) (bool, error) {
	if len(content) > maxBoardFile || !strings.HasPrefix(content, boardStart) || !json.Valid([]byte(content)) {
		return false, errNotBoard
	}
	return s.saveBoardFile(BoardFileBoard, boardExt, []byte(content))
}

// SaveBoardPicture asks where to save the open page as a picture.
func (s *Service) SaveBoardPicture(data []byte) (bool, error) {
	if err := checkBoardPicture(data); err != nil {
		return false, err
	}
	return s.saveBoardFile(BoardFilePicture, pictureExt, data)
}

// checkBoardPicture lets only a PNG of sensible size be saved.
func checkBoardPicture(data []byte) error {
	if len(data) > maxBoardPNG {
		return errBoardPicture
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width > maxBoardSide || cfg.Height > maxBoardSide {
		return errBoardPicture
	}
	return nil
}

func (s *Service) saveBoardFile(kind BoardFile, ext string, data []byte) (bool, error) {
	path, err := s.cfg.PickBoard(true, kind, "Tahta-"+time.Now().Format("2006-01-02")+ext)
	if err != nil || path == "" {
		return false, err
	}
	if !strings.EqualFold(filepath.Ext(path), ext) {
		path += ext
	}
	if err := config.WriteFileAtomic(path, data); err != nil {
		return false, fmt.Errorf("Dosya kaydedilemedi. (%w)", err)
	}
	return true, nil
}

// OpenBoard asks for a saved whiteboard and returns what it holds, "" if no
// file was chosen. The window checks every item before it draws one.
func (s *Service) OpenBoard() (string, error) {
	path, err := s.cfg.PickBoard(false, BoardFileBoard, "")
	if err != nil || path == "" {
		return "", err
	}
	data, err := readLimited(path, maxBoardFile)
	if err != nil {
		return "", fmt.Errorf("Tahta dosyası açılamadı. (%w)", err)
	}
	if !bytes.HasPrefix(data, []byte(boardStart)) {
		return "", errNotBoard
	}
	return string(data), nil
}
