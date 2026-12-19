package protocol

import (
	"encoding/binary"
	"errors"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Limits of one sending of files. The student checks every one of them.
const (
	MaxTransferFiles = 10000    // files and folders together
	MaxTransferBytes = 16 << 30 // 16 GiB
	ChunkSize        = 256 << 10
	MaxPath          = 1024 // bytes of a path inside a sending
	MaxPathDepth     = 32
	maxPathPart      = 255 // runes, as Windows allows
)

// Why a student could not take files.
const (
	ReasonNoSpace     = "no_space"
	ReasonWriteFailed = "write_failed"
)

// Files messages. The teacher sends FilesStart, then each entry: a FileEntry
// and, for a file, its chunks in order. FilesEnd closes the sending,
// FilesCancel drops it. The student answers once with FilesResult.
type (
	FilesStart struct {
		TransferID uint32 `json:"transferId"`
		Name       string `json:"name"` // what the student is told
		Files      int    `json:"files"`
		Bytes      int64  `json:"bytes"`
	}
	FileEntry struct {
		TransferID uint32 `json:"transferId"`
		Path       string `json:"path"` // slash separated, see ValidPath
		Size       int64  `json:"size"`
		Dir        bool   `json:"dir"`
	}
	FilesEnd struct {
		TransferID uint32 `json:"transferId"`
	}
	FilesCancel struct {
		TransferID uint32 `json:"transferId"`
	}
	FilesResult struct {
		TransferID uint32 `json:"transferId"`
		OK         bool   `json:"ok"`
		Reason     string `json:"reason,omitempty"`
	}
)

func (FilesStart) kind() string  { return "files_start" }
func (FileEntry) kind() string   { return "file_entry" }
func (FilesEnd) kind() string    { return "files_end" }
func (FilesCancel) kind() string { return "files_cancel" }
func (FilesResult) kind() string { return "files_result" }

func (m FilesStart) Validate() error {
	return errors.Join(check(m.TransferID > 0, "transferId"), check(ValidName(m.Name), "name"),
		check(m.Files > 0 && m.Files <= MaxTransferFiles, "files"), check(m.Bytes >= 0 && m.Bytes <= MaxTransferBytes, "bytes"))
}
func (m FileEntry) Validate() error {
	return errors.Join(check(m.TransferID > 0, "transferId"), check(ValidPath(m.Path), "path"),
		check(m.Size >= 0 && m.Size <= MaxTransferBytes && (!m.Dir || m.Size == 0), "size"))
}
func (m FilesEnd) Validate() error    { return check(m.TransferID > 0, "transferId") }
func (m FilesCancel) Validate() error { return check(m.TransferID > 0, "transferId") }
func (m FilesResult) Validate() error {
	known := m.OK && m.Reason == "" || !m.OK && (m.Reason == ReasonNoSpace || m.Reason == ReasonWriteFailed)
	return errors.Join(check(m.TransferID > 0, "transferId"), check(known, "reason"))
}

// reservedNames cannot be files on Windows, with any extension.
var reservedNames = map[string]bool{"CON": true, "PRN": true, "AUX": true, "NUL": true, "CONIN$": true, "CONOUT$": true}

func init() {
	for _, d := range []string{"COM", "LPT"} {
		for _, n := range "123456789¹²³" {
			reservedNames[d+string(n)] = true
		}
	}
}

// ValidPath accepts a relative, slash separated path whose every part Windows
// can store as a plain name in a folder: no drive, no "..", no stream, no
// device name. The same rule holds on every system, so a test on Linux tells
// what Windows gets.
func ValidPath(p string) bool {
	if p == "" || len(p) > MaxPath || !utf8.ValidString(p) {
		return false
	}
	parts := strings.Split(p, "/")
	if len(parts) > MaxPathDepth {
		return false
	}
	for _, part := range parts {
		if !validPart(part) {
			return false
		}
	}
	return true
}

func validPart(s string) bool {
	if s == "" || s == "." || s == ".." || utf8.RuneCountInString(s) > maxPathPart {
		return false
	}
	if strings.HasSuffix(s, ".") || strings.HasSuffix(s, " ") || strings.HasPrefix(s, " ") {
		return false
	}
	if strings.ContainsFunc(s, func(r rune) bool {
		return r < 0x20 || r == 0x7f || strings.ContainsRune(`<>:"/\|?*`, r) || !unicode.IsPrint(r) && r != ' '
	}) {
		return false
	}
	base, _, _ := strings.Cut(s, ".")
	return !reservedNames[strings.ToUpper(strings.TrimRight(base, " "))]
}

// Chunk is a piece of the file the last FileEntry announced.
type Chunk struct {
	TransferID uint32
	Seq        uint32 // counts from zero within a sending
	Data       []byte
}

const (
	chunkKind   = 3
	chunkHeader = 12
)

func (*Chunk) binary() {}

// EncodeChunk makes the binary message for c. Only the teacher sends chunks.
func EncodeChunk(c Chunk) ([]byte, error) {
	if c.TransferID == 0 || len(c.Data) == 0 || len(c.Data) > ChunkSize {
		return nil, fmt.Errorf("%w: dosya parçası", ErrInvalid)
	}
	b := make([]byte, chunkHeader, chunkHeader+len(c.Data))
	b[0], b[1] = frameFormat, chunkKind
	binary.BigEndian.PutUint32(b[4:], c.TransferID)
	binary.BigEndian.PutUint32(b[8:], c.Seq)
	return append(b, c.Data...), nil
}

func decodeChunk(data []byte) (*Chunk, error) {
	if len(data) <= chunkHeader || len(data) > chunkHeader+ChunkSize || data[2] != 0 || data[3] != 0 {
		return nil, fmt.Errorf("%w: dosya parçası", ErrInvalid)
	}
	c := &Chunk{TransferID: binary.BigEndian.Uint32(data[4:]), Seq: binary.BigEndian.Uint32(data[8:]), Data: data[chunkHeader:]}
	if c.TransferID == 0 {
		return nil, fmt.Errorf("%w: dosya parçası", ErrInvalid)
	}
	return c, nil
}
