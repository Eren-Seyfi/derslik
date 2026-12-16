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

const (
	frameFormat = 1
	frameScreen = 1
)

type Frame struct {
	WatchID  uint32
	Seq      uint32
	Captured time.Time
	Width    int
	Height   int
	JPEG     []byte
}

func EncodeFrame(f Frame) ([]byte, error) {
	if f.Width < 1 || f.Width > MaxWidth || f.Height < 1 || f.Height > MaxHeight || len(f.JPEG) == 0 {
		return nil, fmt.Errorf("%w: kare ölçüsü", ErrInvalid)
	}
	if HeaderSize+len(f.JPEG) > MaxFrame {
		return nil, fmt.Errorf("%w: kare çok büyük", ErrInvalid)
	}
	b := make([]byte, HeaderSize, HeaderSize+len(f.JPEG))
	b[0], b[1] = frameFormat, frameScreen
	binary.BigEndian.PutUint32(b[4:], f.WatchID)
	binary.BigEndian.PutUint32(b[8:], f.Seq)
	binary.BigEndian.PutUint64(b[12:], uint64(f.Captured.UnixMilli()))
	binary.BigEndian.PutUint16(b[20:], uint16(f.Width))
	binary.BigEndian.PutUint16(b[22:], uint16(f.Height))
	return append(b, f.JPEG...), nil
}

// DecodeFrame checks the header and that the JPEG really has the announced size.
// The JPEG field aliases data.
func DecodeFrame(data []byte) (Frame, error) {
	if len(data) <= HeaderSize || len(data) > MaxFrame {
		return Frame{}, fmt.Errorf("%w: kare boyutu", ErrInvalid)
	}
	if data[0] != frameFormat || data[1] != frameScreen || data[2] != 0 || data[3] != 0 {
		return Frame{}, fmt.Errorf("%w: kare biçimi", ErrInvalid)
	}
	f := Frame{
		WatchID:  binary.BigEndian.Uint32(data[4:]),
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
	if cfg.Width != f.Width || cfg.Height != f.Height || f.Width > MaxWidth || f.Height > MaxHeight {
		return Frame{}, fmt.Errorf("%w: JPEG ölçüsü", ErrInvalid)
	}
	return f, nil
}
