// Package protocol defines what may travel between student and teacher, and
// validates everything that arrives.
package protocol

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// Version changes whenever the two sides can no longer talk to each other.
const Version = 9

const (
	MaxText  = 16 << 10
	MaxFrame = 4 << 20

	MaxName   = 64
	MaxWidth  = 7680
	MaxHeight = 4320
	MaxFPS    = 30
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
	// Hello and Welcome are frozen, see update.go.
	Hello struct {
		Protocol   int            `json:"protocol"`
		AppVersion string         `json:"appVersion"`
		Hostname   string         `json:"hostname"`
		LastUpdate *UpdateOutcome `json:"lastUpdate,omitempty"`
	}
	Welcome struct {
		Protocol   int    `json:"protocol"`
		AppVersion string `json:"appVersion,omitempty"`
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

// Remote control. It exists only inside a running watch.
type (
	// WatchView changes the size and rate of a watch without restarting it.
	WatchView struct {
		WatchID   uint32 `json:"watchId"`
		MaxWidth  int    `json:"maxWidth"`
		MaxHeight int    `json:"maxHeight"`
		FPS       int    `json:"fps"`
	}
	ControlStart struct {
		ControlID uint32 `json:"controlId"`
	}
	ControlStarted struct {
		ControlID uint32 `json:"controlId"`
	}
	ControlStop struct {
		ControlID uint32 `json:"controlId"`
	}
	ControlStopped struct {
		ControlID uint32 `json:"controlId"`
		Reason    string `json:"reason"`
	}
	// Input carries events in the order they happened. An empty one only says
	// that the teacher is still there.
	Input struct {
		ControlID uint32       `json:"controlId"`
		Events    []InputEvent `json:"events"`
	}
	// InputEvent uses the fields its kind needs; the others stay zero.
	InputEvent struct {
		Kind   string  `json:"kind"`
		X      float64 `json:"x,omitempty"` // 0..1 of the screen
		Y      float64 `json:"y,omitempty"`
		Button int     `json:"button,omitempty"` // 0 left, 1 middle, 2 right, 3 back, 4 forward
		Down   bool    `json:"down,omitempty"`
		DX     int     `json:"dx,omitempty"` // 120 per wheel notch, right and up are positive
		DY     int     `json:"dy,omitempty"`
		Key    uint16  `json:"key,omitempty"` // scan code of the physical key
	}
)

// Kinds of InputEvent.
const (
	InputMove    = "move"
	InputButton  = "button"
	InputWheel   = "wheel"
	InputKey     = "key"
	InputRelease = "release" // let go of everything held down
)

const (
	MaxEvents  = 64
	MaxWheel   = 1200
	MaxButton  = 4
	maxScan    = 0x7f
	scanPrefix = 0xe000 // extended keys, such as the arrows
)

// The teacher's own screen. Its pictures are frames, see frame.go.
type (
	BroadcastStart struct {
		BroadcastID uint32 `json:"broadcastId"`
	}
	BroadcastStop struct {
		BroadcastID uint32 `json:"broadcastId"`
	}
	// BroadcastAlive comes every second: the screen is still the last picture.
	BroadcastAlive struct {
		BroadcastID uint32 `json:"broadcastId"`
	}
	// BroadcastShowing tells whether the student's screen shows the broadcast.
	BroadcastShowing struct {
		BroadcastID uint32 `json:"broadcastId"`
		Showing     bool   `json:"showing"`
	}
)

// Presenting shows one student's screen to the others. The teacher relays
// that student's watch pictures as its own broadcast; the student's notice
// says so first, and only then does anything go to the class.
type (
	PresentStart struct {
		PresentID uint32 `json:"presentId"`
	}
	// PresentShown answers PresentStart. OK is false if the notice failed;
	// then nothing is shown. Since is when the notice was up, in Unix
	// milliseconds of the student's clock: only pictures taken later, by the
	// same clock, go to the class.
	PresentShown struct {
		PresentID uint32 `json:"presentId"`
		OK        bool   `json:"ok"`
		Since     int64  `json:"since,omitempty"`
	}
	PresentStop struct {
		PresentID uint32 `json:"presentId"`
	}
	// PresentRequest says that the student wants to show its screen, or no
	// longer does. The teacher decides.
	PresentRequest struct {
		Want bool `json:"want"`
	}
)

// Locking keeps the student's own keyboard and mouse away. It needs a notice on
// screen like watching does: Screen covers everything with it, otherwise a
// banner says that input is locked. A new Lock replaces the one before.
type (
	Lock struct {
		LockID uint32 `json:"lockId"`
		Screen bool   `json:"screen"`
	}
	Unlock struct {
		LockID uint32 `json:"lockId"`
	}
	// Locked answers a Lock. OK is false if the notice or the lock failed;
	// then nothing is locked.
	Locked struct {
		LockID uint32 `json:"lockId"`
		OK     bool   `json:"ok"`
	}
)

// Reasons in WatchStopped and ControlStopped.
const (
	ReasonRequested = "requested"
	ReasonIndicator = "indicator"
	ReasonCapture   = "capture"
	ReasonTimeout   = "timeout" // control only: the teacher went silent
)

// Pairing messages. They follow an approval on the student's screen; both ends
// know each other's fingerprint by then.
type (
	PairHello struct {
		Protocol int    `json:"protocol"`
		Hostname string `json:"hostname"`
		Request  string `json:"request"` // the one that was approved
	}
	PairAccept struct {
		Hostname string `json:"hostname"`
	}
	// PairDone says that the student has stored its teacher.
	PairDone struct{}
)

// RequestLen is the length of a request id, made by crypto/rand.Text.
const RequestLen = 26

// SaveLimit is how long the student may take to store the teacher. It covers
// the administrator prompt, which Windows itself gives up after two minutes,
// and the question after it.
const SaveLimit = 200 * time.Second

func (Hello) kind() string            { return "hello" }
func (Welcome) kind() string          { return "welcome" }
func (WatchStart) kind() string       { return "watch_start" }
func (WatchStarted) kind() string     { return "watch_started" }
func (WatchStop) kind() string        { return "watch_stop" }
func (WatchStopped) kind() string     { return "watch_stopped" }
func (WatchView) kind() string        { return "watch_view" }
func (ControlStart) kind() string     { return "control_start" }
func (ControlStarted) kind() string   { return "control_started" }
func (ControlStop) kind() string      { return "control_stop" }
func (ControlStopped) kind() string   { return "control_stopped" }
func (Input) kind() string            { return "input" }
func (BroadcastStart) kind() string   { return "broadcast_start" }
func (BroadcastStop) kind() string    { return "broadcast_stop" }
func (BroadcastAlive) kind() string   { return "broadcast_alive" }
func (BroadcastShowing) kind() string { return "broadcast_showing" }
func (Lock) kind() string             { return "lock" }
func (Unlock) kind() string           { return "unlock" }
func (Locked) kind() string           { return "locked" }
func (PresentStart) kind() string     { return "present_start" }
func (PresentShown) kind() string     { return "present_shown" }
func (PresentStop) kind() string      { return "present_stop" }
func (PresentRequest) kind() string   { return "present_request" }
func (PairHello) kind() string        { return "pair_hello" }
func (PairAccept) kind() string       { return "pair_accept" }
func (PairDone) kind() string         { return "pair_done" }

func check(ok bool, field string) error {
	if !ok {
		return fmt.Errorf("%w: %s", ErrInvalid, field)
	}
	return nil
}

func (m Hello) Validate() error {
	return errors.Join(check(m.Protocol > 0, "protocol"),
		check(ValidName(m.Hostname), "hostname"), check(len(m.AppVersion) <= 32, "appVersion"), check(m.LastUpdate.Valid(), "lastUpdate"))
}
func (m Welcome) Validate() error {
	return errors.Join(check(m.Protocol > 0, "protocol"), check(len(m.AppVersion) <= 32, "appVersion"))
}
func (m WatchStart) Validate() error {
	return errors.Join(check(m.WatchID > 0, "watchId"),
		check(m.MaxWidth >= 16 && m.MaxWidth <= MaxWidth, "maxWidth"),
		check(m.MaxHeight >= 16 && m.MaxHeight <= MaxHeight, "maxHeight"),
		check(m.FPS >= 1 && m.FPS <= MaxFPS, "fps"))
}
func (m WatchView) Validate() error      { return WatchStart(m).Validate() }
func (m ControlStart) Validate() error   { return check(m.ControlID > 0, "controlId") }
func (m ControlStarted) Validate() error { return check(m.ControlID > 0, "controlId") }
func (m ControlStop) Validate() error    { return check(m.ControlID > 0, "controlId") }
func (m ControlStopped) Validate() error {
	known := m.Reason == ReasonRequested || m.Reason == ReasonIndicator || m.Reason == ReasonTimeout
	return errors.Join(check(m.ControlID > 0, "controlId"), check(known, "reason"))
}
func (m Input) Validate() error {
	if err := errors.Join(check(m.ControlID > 0, "controlId"), check(len(m.Events) <= MaxEvents, "events")); err != nil {
		return err
	}
	for _, e := range m.Events {
		if err := e.Validate(); err != nil {
			return err
		}
	}
	return nil
}

// Validate never names the key in its error: errors are logged, keys are not.
func (e InputEvent) Validate() error {
	ratio := func(v float64) bool { return v >= 0 && v <= 1 } // false for NaN too
	notches := func(v int) bool { return v >= -MaxWheel && v <= MaxWheel }
	switch e.Kind {
	case InputMove:
		return check(ratio(e.X) && ratio(e.Y), "konum")
	case InputButton:
		return check(e.Button >= 0 && e.Button <= MaxButton, "düğme")
	case InputWheel:
		return check(notches(e.DX) && notches(e.DY), "tekerlek")
	case InputKey:
		code := e.Key &^ scanPrefix
		return check(code > 0 && code <= maxScan, "tuş")
	case InputRelease:
		return nil
	}
	return check(false, "girdi türü")
}
func (m BroadcastStart) Validate() error   { return check(m.BroadcastID > 0, "broadcastId") }
func (m BroadcastStop) Validate() error    { return check(m.BroadcastID > 0, "broadcastId") }
func (m BroadcastAlive) Validate() error   { return check(m.BroadcastID > 0, "broadcastId") }
func (m BroadcastShowing) Validate() error { return check(m.BroadcastID > 0, "broadcastId") }
func (m WatchStarted) Validate() error     { return check(m.WatchID > 0, "watchId") }
func (m WatchStop) Validate() error        { return check(m.WatchID > 0, "watchId") }
func (m WatchStopped) Validate() error {
	known := m.Reason == ReasonRequested || m.Reason == ReasonIndicator || m.Reason == ReasonCapture
	return errors.Join(check(m.WatchID > 0, "watchId"), check(known, "reason"))
}
func (m PresentStart) Validate() error { return check(m.PresentID > 0, "presentId") }
func (m PresentShown) Validate() error {
	return errors.Join(check(m.PresentID > 0, "presentId"), check(!m.OK || m.Since > 0, "since"))
}
func (m PresentStop) Validate() error  { return check(m.PresentID > 0, "presentId") }
func (PresentRequest) Validate() error { return nil }
func (m Lock) Validate() error         { return check(m.LockID > 0, "lockId") }
func (m Unlock) Validate() error       { return check(m.LockID > 0, "lockId") }
func (m Locked) Validate() error       { return check(m.LockID > 0, "lockId") }
func (m PairHello) Validate() error {
	return errors.Join(check(m.Protocol > 0, "protocol"),
		check(ValidName(m.Hostname), "hostname"), check(len(m.Request) == RequestLen, "request"))
}
func (m PairAccept) Validate() error { return check(ValidName(m.Hostname), "hostname") }
func (PairDone) Validate() error     { return nil }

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
	FromStudent: {"hello": into[Hello], "watch_started": into[WatchStarted], "watch_stopped": into[WatchStopped],
		"control_started": into[ControlStarted], "control_stopped": into[ControlStopped], "broadcast_showing": into[BroadcastShowing], "locked": into[Locked],
		"files_result": into[FilesResult], "update_request": into[UpdateRequest], "update_result": into[UpdateResult],
		"present_shown": into[PresentShown], "present_request": into[PresentRequest],
		"hand_raise": into[HandRaise], "chat_send": into[ChatSend]},
	FromTeacher: {"welcome": into[Welcome], "watch_start": into[WatchStart], "watch_stop": into[WatchStop],
		"watch_view": into[WatchView], "control_start": into[ControlStart], "control_stop": into[ControlStop], "input": into[Input],
		"broadcast_start": into[BroadcastStart], "broadcast_stop": into[BroadcastStop],
		"broadcast_alive": into[BroadcastAlive], "lock": into[Lock], "unlock": into[Unlock],
		"files_start": into[FilesStart], "file_entry": into[FileEntry], "files_end": into[FilesEnd], "files_cancel": into[FilesCancel],
		"update_offer": into[UpdateOffer], "update_end": into[UpdateEnd], "update_cancel": into[UpdateCancel],
		"present_start": into[PresentStart], "present_stop": into[PresentStop],
		"chat_settings": into[ChatSettings], "hand_down": into[HandDown], "chat_post": into[ChatPost], "chat_delete": into[ChatDelete],
		"chat_refused": into[ChatRefused]},
	PairFromStudent: {"pair_hello": into[PairHello], "pair_done": into[PairDone]},
	PairFromTeacher: {"pair_accept": into[PairAccept]},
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
