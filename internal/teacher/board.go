package teacher

import (
	"bytes"
	"errors"
	"image"
	"image/draw"
	"image/png"

	"derslik/internal/protocol"
)

// The board the teacher draws on has a fixed size; the window scales it.
const (
	BoardWidth  = 1920
	BoardHeight = 1080
	maxBoardPNG = 32 << 20
)

var errBoardPicture = errors.New("tahta resmi okunamadı")

// ShowBoard shows the whiteboard on every student instead of the teacher's
// screen. The pictures come from SetBoard; nothing of the screen is captured,
// so the teacher's window stays as it is.
func (s *Server) ShowBoard() {
	s.mu.Lock()
	if s.broadcast != nil && !s.broadcast.board {
		s.stopBroadcast()
	}
	s.mu.Unlock()
	s.startBroadcast(true)
}

// SetBoard takes the newest picture of the board, as PNG.
func (s *Server) SetBoard(data []byte) error {
	if len(data) == 0 || len(data) > maxBoardPNG {
		return errBoardPicture
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width < 1 || cfg.Height < 1 || cfg.Width > protocol.BroadcastWidth || cfg.Height > protocol.BroadcastHeight {
		return errBoardPicture
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return errBoardPicture
	}
	rgba, ok := img.(*image.RGBA)
	if !ok {
		rgba = image.NewRGBA(img.Bounds())
		draw.Draw(rgba, rgba.Rect, img, img.Bounds().Min, draw.Src)
	}
	s.mu.Lock()
	s.board = rgba
	s.mu.Unlock()
	return nil
}

// boardPicture is what a board broadcast sends: an empty board until the
// window sends one.
func (s *Server) boardPicture() *image.RGBA {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.board == nil {
		s.board = image.NewRGBA(image.Rect(0, 0, BoardWidth, BoardHeight))
		draw.Draw(s.board, s.board.Rect, image.White, image.Point{}, draw.Src)
	}
	return s.board
}
