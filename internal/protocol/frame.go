package protocol

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image/jpeg"
	"time"
)

// HeaderSize is the fixed part in front of every JPEG.
const HeaderSize = 24

const frameFormat = 1

// The largest broadcast picture.
const (
	BroadcastWidth  = 1280
	BroadcastHeight = 720
)

// frameRule says what a side may send as pictures.
type frameRule struct {
	kind                byte
	maxWidth, maxHeight int
}

// frameRules holds the only directions in which pictures travel.
var frameRules = map[Direction]frameRule{
	FromStudent: {1, MaxWidth, MaxHeight},             // a watched screen
	FromTeacher: {2, BroadcastWidth, BroadcastHeight}, // the broadcast
}

// CarriesFrames reports whether dir may send pictures at all.
func CarriesFrames(dir Direction) bool { _, ok := frameRules[dir]; return ok }

type Frame struct {
	ID       uint32 // of the watch or the broadcast
	Seq      uint32
	Captured time.Time
	Width    int
	Height   int
	JPEG     []byte
}

// EncodeFrame makes the message dir sends.
func EncodeFrame(dir Direction, f Frame) ([]byte, error) {
	rule, ok := frameRules[dir]
	if !ok || f.Width < 1 || f.Width > rule.maxWidth || f.Height < 1 || f.Height > rule.maxHeight || len(f.JPEG) == 0 {
		return nil, fmt.Errorf("%w: kare ölçüsü", ErrInvalid)
	}
	if HeaderSize+len(f.JPEG) > MaxFrame {
		return nil, fmt.Errorf("%w: kare çok büyük", ErrInvalid)
	}
	b := make([]byte, HeaderSize, HeaderSize+len(f.JPEG))
	b[0], b[1] = frameFormat, rule.kind
	binary.BigEndian.PutUint32(b[4:], f.ID)
	binary.BigEndian.PutUint32(b[8:], f.Seq)
	binary.BigEndian.PutUint64(b[12:], uint64(f.Captured.UnixMilli()))
	binary.BigEndian.PutUint16(b[20:], uint16(f.Width))
	binary.BigEndian.PutUint16(b[22:], uint16(f.Height))
	return append(b, f.JPEG...), nil
}

// DecodeFrame parses a picture that came from dir. It checks the header and that the JPEG really has the announced size.
// The JPEG field aliases data.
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
		JPEG:     data[HeaderSize:],
	}
	cfg, err := jpeg.DecodeConfig(bytes.NewReader(f.JPEG))
	if err != nil {
		return Frame{}, fmt.Errorf("%w: JPEG okunamadı", ErrInvalid)
	}
	if cfg.Width != f.Width || cfg.Height != f.Height || f.Width > rule.maxWidth || f.Height > rule.maxHeight {
		return Frame{}, fmt.Errorf("%w: JPEG ölçüsü", ErrInvalid)
	}
	return f, nil
}
