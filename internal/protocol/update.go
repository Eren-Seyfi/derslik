package protocol

import (
	"encoding/binary"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"derslik/internal/release"
)

// Update messages. They are frozen, as are Hello and Welcome: a later version
// adds new messages and optional fields but never changes these, so that a
// newer teacher can always update an older student.
//
// After Welcome the teacher sends UpdateOffer, the file in UpdateChunks, and
// UpdateEnd; UpdateCancel drops it. The student answers once with
// UpdateResult. UpdateRequest asks the teacher to offer its update again.
type (
	UpdateOffer struct {
		UpdateID uint32 `json:"updateId"`
		Version  string `json:"version"`
		Size     int64  `json:"size"` // of the update file
	}
	UpdateEnd struct {
		UpdateID uint32 `json:"updateId"`
	}
	UpdateCancel struct {
		UpdateID uint32 `json:"updateId"`
	}
	UpdateRequest struct{}
	UpdateResult  struct {
		UpdateID uint32 `json:"updateId"`
		OK       bool   `json:"ok"`
		Reason   string `json:"reason,omitempty"` // shown to the teacher
	}
	// UpdateOutcome is how the last update ended, as setup wrote it.
	UpdateOutcome struct {
		Version string    `json:"version"`
		Error   string    `json:"error,omitempty"`
		At      time.Time `json:"at"`
	}
)

// MaxReason is the length of a reason shown to the teacher.
const MaxReason = 200

func (UpdateOffer) kind() string   { return "update_offer" }
func (UpdateEnd) kind() string     { return "update_end" }
func (UpdateCancel) kind() string  { return "update_cancel" }
func (UpdateRequest) kind() string { return "update_request" }
func (UpdateResult) kind() string  { return "update_result" }

func (m UpdateOffer) Validate() error {
	return errors.Join(check(m.UpdateID > 0, "updateId"), check(release.Valid(m.Version) && len(m.Version) <= 32, "version"),
		check(m.Size > 0 && m.Size <= release.MaxSize, "size"))
}
func (m UpdateEnd) Validate() error     { return check(m.UpdateID > 0, "updateId") }
func (m UpdateCancel) Validate() error  { return check(m.UpdateID > 0, "updateId") }
func (m UpdateRequest) Validate() error { return nil }
func (m UpdateResult) Validate() error {
	return errors.Join(check(m.UpdateID > 0, "updateId"), check(validReason(m.Reason) && (!m.OK || m.Reason == ""), "reason"))
}

// Valid reports whether o may be sent; nil may.
func (o *UpdateOutcome) Valid() bool {
	return o == nil || release.Valid(o.Version) && len(o.Version) <= 32 && validReason(o.Error)
}

// ShortReason makes any text a valid reason: one line, at most MaxReason
// characters.
func ShortReason(s string) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, strings.ToValidUTF8(s, "?"))
	if r := []rune(s); len(r) > MaxReason {
		s = string(r[:MaxReason-1]) + "…"
	}
	return s
}

// validReason allows a short line of text.
func validReason(s string) bool {
	if !utf8.ValidString(s) || utf8.RuneCountInString(s) > MaxReason {
		return false
	}
	for _, r := range s {
		if unicode.IsControl(r) {
			return false
		}
	}
	return true
}

// UpdateChunk is a piece of the update file. It is laid out like Chunk.
type UpdateChunk struct {
	UpdateID uint32
	Seq      uint32 // counts from zero
	Data     []byte
}

const updateChunkKind = 4

func (*UpdateChunk) binary() {}

// EncodeUpdateChunk makes the binary message for c. Only the teacher sends it.
func EncodeUpdateChunk(c UpdateChunk) ([]byte, error) {
	if c.UpdateID == 0 || len(c.Data) == 0 || len(c.Data) > ChunkSize {
		return nil, fmt.Errorf("%w: güncelleme parçası", ErrInvalid)
	}
	b := make([]byte, chunkHeader, chunkHeader+len(c.Data))
	b[0], b[1] = frameFormat, updateChunkKind
	binary.BigEndian.PutUint32(b[4:], c.UpdateID)
	binary.BigEndian.PutUint32(b[8:], c.Seq)
	return append(b, c.Data...), nil
}

func decodeUpdateChunk(data []byte) (*UpdateChunk, error) {
	c, err := decodeChunk(data)
	if err != nil {
		return nil, fmt.Errorf("%w: güncelleme parçası", ErrInvalid)
	}
	return &UpdateChunk{UpdateID: c.TransferID, Seq: c.Seq, Data: c.Data}, nil
}
