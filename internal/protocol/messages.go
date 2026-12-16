// Package protocol defines what may travel between student and teacher, and
// validates everything that arrives.
package protocol

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Version changes whenever the two sides can no longer talk to each other.
const Version = 1

const (
	MaxText  = 16 << 10
	MaxFrame = 4 << 20

	MaxName      = 64
	MaxWidth     = 7680
	MaxHeight    = 4320
	MaxFPS       = 30
	maxPakeBytes = 1024
)

// Direction says who sent a message; each side only accepts the other's types.
type Direction int

const (
	FromStudent Direction = iota
	FromTeacher
	PairFromStudent
	PairFromTeacher
)

type Message interface {
	kind() string
	Validate() error
}

var ErrInvalid = errors.New("geçersiz mesaj")

// Session messages.
type (
	Hello struct {
		Protocol   int    `json:"protocol"`
		AppVersion string `json:"appVersion"`
		Hostname   string `json:"hostname"`
	}
	Welcome struct {
		Protocol int `json:"protocol"`
	}
	WatchStart struct {
		WatchID   uint32 `json:"watchId"`
		MaxWidth  int    `json:"maxWidth"`
		MaxHeight int    `json:"maxHeight"`
		FPS       int    `json:"fps"`
	}
	WatchStarted struct {
		WatchID uint32 `json:"watchId"`
	}
	WatchStop struct {
		WatchID uint32 `json:"watchId"`
	}
	WatchStopped struct {
		WatchID uint32 `json:"watchId"`
		Reason  string `json:"reason"`
	}
)

// Reasons in WatchStopped.
const (
	ReasonRequested = "requested"
	ReasonIndicator = "indicator"
	ReasonCapture   = "capture"
)

// Pairing messages.
type (
	PairHello struct {
		Protocol int    `json:"protocol"`
		Hostname string `json:"hostname"`
		Prefix   string `json:"prefix"`
	}
	PakeA struct {
		Data     []byte `json:"data"`
		Hostname string `json:"hostname"`
	}
	PakeB struct {
		Data []byte `json:"data"`
	}
	PakeC struct {
		Data []byte `json:"data"`
	}
	PairWait struct {
		Seconds int `json:"seconds"`
	}
	PairDone struct{}
)

func (Hello) kind() string        { return "hello" }
func (Welcome) kind() string      { return "welcome" }
func (WatchStart) kind() string   { return "watch_start" }
func (WatchStarted) kind() string { return "watch_started" }
func (WatchStop) kind() string    { return "watch_stop" }
func (WatchStopped) kind() string { return "watch_stopped" }
func (PairHello) kind() string    { return "pair_hello" }
func (PakeA) kind() string        { return "pake_a" }
func (PakeB) kind() string        { return "pake_b" }
func (PakeC) kind() string        { return "pake_c" }
func (PairWait) kind() string     { return "pair_wait" }
func (PairDone) kind() string     { return "pair_done" }

func check(ok bool, field string) error {
	if !ok {
		return fmt.Errorf("%w: %s", ErrInvalid, field)
	}
	return nil
}

func (m Hello) Validate() error {
	return errors.Join(check(m.Protocol > 0, "protocol"),
		check(ValidName(m.Hostname), "hostname"), check(len(m.AppVersion) <= 32, "appVersion"))
}
func (m Welcome) Validate() error { return check(m.Protocol > 0, "protocol") }
func (m WatchStart) Validate() error {
	return errors.Join(check(m.WatchID > 0, "watchId"),
		check(m.MaxWidth >= 16 && m.MaxWidth <= MaxWidth, "maxWidth"),
		check(m.MaxHeight >= 16 && m.MaxHeight <= MaxHeight, "maxHeight"),
		check(m.FPS >= 1 && m.FPS <= MaxFPS, "fps"))
}
func (m WatchStarted) Validate() error { return check(m.WatchID > 0, "watchId") }
func (m WatchStop) Validate() error    { return check(m.WatchID > 0, "watchId") }
func (m WatchStopped) Validate() error {
	known := m.Reason == ReasonRequested || m.Reason == ReasonIndicator || m.Reason == ReasonCapture
	return errors.Join(check(m.WatchID > 0, "watchId"), check(known, "reason"))
}
func (m PairHello) Validate() error {
	return errors.Join(check(m.Protocol > 0, "protocol"),
		check(ValidName(m.Hostname), "hostname"), check(len(m.Prefix) == 2, "prefix"))
}
func (m PakeA) Validate() error {
	return errors.Join(checkPake(m.Data), check(ValidName(m.Hostname), "hostname"))
}
func (m PakeB) Validate() error { return checkPake(m.Data) }
func (m PakeC) Validate() error { return checkPake(m.Data) }
func (m PairWait) Validate() error {
	return check(m.Seconds >= 0 && m.Seconds <= 3600, "seconds")
}
func (PairDone) Validate() error { return nil }

func checkPake(b []byte) error { return check(len(b) > 0 && len(b) <= maxPakeBytes, "data") }

// ValidName accepts a short, printable, single-line name.
func ValidName(s string) bool {
	if s == "" || !utf8.ValidString(s) || utf8.RuneCountInString(s) > MaxName {
		return false
	}
	return strings.TrimSpace(s) != "" && !strings.ContainsFunc(s, func(r rune) bool { return !unicode.IsPrint(r) })
}

// CleanName turns any local name into one ValidName accepts.
func CleanName(s, fallback string) string {
	s = strings.TrimSpace(strings.Map(func(r rune) rune {
		if r == utf8.RuneError || !unicode.IsPrint(r) {
			return -1
		}
		return r
	}, s))
	if r := []rune(s); len(r) > MaxName {
		s = strings.TrimSpace(string(r[:MaxName]))
	}
	if s == "" {
		return fallback
	}
	return s
}

// decoders lists the only messages each side may send.
var decoders = map[Direction]map[string]func([]byte) (Message, error){
	FromStudent:     {"hello": into[Hello], "watch_started": into[WatchStarted], "watch_stopped": into[WatchStopped]},
	FromTeacher:     {"welcome": into[Welcome], "watch_start": into[WatchStart], "watch_stop": into[WatchStop]},
	PairFromStudent: {"pair_hello": into[PairHello], "pake_b": into[PakeB], "pair_wait": into[PairWait], "pair_done": into[PairDone]},
	PairFromTeacher: {"pake_a": into[PakeA], "pake_c": into[PakeC]},
}

func into[T Message](data []byte) (Message, error) {
	var m T
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalid, err)
	}
	return m, m.Validate()
}

// Encode serialises a message as {"type": ..., "body": ...}.
func Encode(m Message) ([]byte, error) {
	if err := m.Validate(); err != nil {
		return nil, err
	}
	return json.Marshal(struct {
		Type string  `json:"type"`
		Body Message `json:"body"`
	}{m.kind(), m})
}

// Decode parses a message that came from dir.
func Decode(dir Direction, data []byte) (Message, error) {
	if len(data) > MaxText {
		return nil, fmt.Errorf("%w: çok büyük", ErrInvalid)
	}
	var env struct {
		Type string          `json:"type"`
		Body json.RawMessage `json:"body"`
	}
	if err := json.Unmarshal(data, &env); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalid, err)
	}
	decode, ok := decoders[dir][env.Type]
	if !ok {
		return nil, fmt.Errorf("%w: beklenmeyen tür", ErrInvalid)
	}
	m, err := decode(env.Body)
	if err != nil {
		return nil, err
	}
	return m, nil
}
