package protocol

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image/jpeg"
	"image/png"
	"time"
)

// HeaderSize is the fixed part in front of every picture.
const HeaderSize = 24

const frameFormat = 1

// The largest broadcast picture. Larger screens are scaled down to it.
const (
	BroadcastWidth  = 2560
	BroadcastHeight = 1440
)

// frameRule says what a side may send as pictures.
type frameRule struct {
	kind                byte
	maxWidth, maxHeight int
	lossless            bool // PNG as well as JPEG
}

// frameRules holds the only directions in which pictures travel.
var frameRules = map[Direction]frameRule{
	FromStudent: {1, MaxWidth, MaxHeight, false},            // a watched screen
	FromTeacher: {2, BroadcastWidth, BroadcastHeight, true}, // the broadcast
}

// CarriesFrames reports whether dir may send pictures at all.
func CarriesFrames(dir Direction) bool { _, ok := frameRules[dir]; return ok }

type Frame struct {
	ID       uint32 // of the watch or the broadcast
	Seq      uint32
	Captured time.Time
	Width    int
	Height   int
	Picture  []byte // JPEG or PNG
}

// EncodeFrame makes the message dir sends.
func EncodeFrame(dir Direction, f Frame) ([]byte, error) {
	rule, ok := frameRules[dir]
	if !ok || f.Width < 1 || f.Width > rule.maxWidth || f.Height < 1 || f.Height > rule.maxHeight || len(f.Picture) == 0 {
		return nil, fmt.Errorf("%w: kare ölçüsü", ErrInvalid)
	}
	if HeaderSize+len(f.Picture) > MaxFrame {
		return nil, fmt.Errorf("%w: kare çok büyük", ErrInvalid)
	}
	b := make([]byte, HeaderSize, HeaderSize+len(f.Picture))
	b[0], b[1] = frameFormat, rule.kind
	binary.BigEndian.PutUint32(b[4:], f.ID)
	binary.BigEndian.PutUint32(b[8:], f.Seq)
	binary.BigEndian.PutUint64(b[12:], uint64(f.Captured.UnixMilli()))
	binary.BigEndian.PutUint16(b[20:], uint16(f.Width))
	binary.BigEndian.PutUint16(b[22:], uint16(f.Height))
	return append(b, f.Picture...), nil
}

// Binary is a picture (*Frame) or a piece of a file (*Chunk).
type Binary interface{ binary() }

func (*Frame) binary() {}

// DecodeBinary parses a binary message that came from dir. Only the teacher
// sends file pieces.
func DecodeBinary(dir Direction, data []byte) (Binary, error) {
	if dir == FromTeacher && len(data) > 1 && data[0] == frameFormat && data[1] == chunkKind {
		return decodeChunk(data)
	}
	if dir == FromTeacher && len(data) > 1 && data[0] == frameFormat && data[1] == updateChunkKind {
		return decodeUpdateChunk(data)
	}
	f, err := DecodeFrame(dir, data)
	if err != nil {
		return nil, err
	}
	return &f, nil
}

// DecodeFrame parses a picture that came from dir. It checks
// the header and that the picture really has the announced size. The Picture
// field aliases data.
func DecodeFrame(dir Direction, data []byte) (Frame, error) {
	rule, ok := frameRules[dir]
	if !ok {
		return Frame{}, fmt.Errorf("%w: beklenmeyen kare", ErrInvalid)
	}
	if len(data) <= HeaderSize || len(data) > MaxFrame {
		return Frame{}, fmt.Errorf("%w: kare boyutu", ErrInvalid)
	}
	if data[0] != frameFormat || data[1] != rule.kind || data[2] != 0 || data[3] != 0 {
		return Frame{}, fmt.Errorf("%w: kare biçimi", ErrInvalid)
	}
	f := Frame{
		ID:       binary.BigEndian.Uint32(data[4:]),
		Seq:      binary.BigEndian.Uint32(data[8:]),
		Captured: time.UnixMilli(int64(binary.BigEndian.Uint64(data[12:]))),
		Width:    int(binary.BigEndian.Uint16(data[20:])),
		Height:   int(binary.BigEndian.Uint16(data[22:])),
		Picture:  data[HeaderSize:],
	}
	decode := jpeg.DecodeConfig
	if rule.lossless && bytes.HasPrefix(f.Picture, []byte("\x89PNG\r\n\x1a\n")) {
		decode = png.DecodeConfig
	}
	cfg, err := decode(bytes.NewReader(f.Picture))
	if err != nil {
		return Frame{}, fmt.Errorf("%w: görüntü okunamadı", ErrInvalid)
	}
	if cfg.Width != f.Width || cfg.Height != f.Height || f.Width > rule.maxWidth || f.Height > rule.maxHeight {
		return Frame{}, fmt.Errorf("%w: görüntü ölçüsü", ErrInvalid)
	}
	return f, nil
}
