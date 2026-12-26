package protocol

import (
	"errors"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Raising a hand and chatting. Students never reach each other: a message for
// the class goes to the teacher, who sends it on under the name it keeps for
// that computer. Nothing here is written to disk.

// MaxChat is the most characters one message may have.
const MaxChat = 500

const (
	ChatToTeacher = "teacher"
	ChatToClass   = "class"

	RoomPrivate = "private" // between this student and the teacher
	RoomClass   = "class"

	RefusedClosed = "closed" // the teacher has turned this off
	RefusedSlow   = "slow"   // sent too soon after the last one
)

type (
	// ChatSettings says what the teacher allows now. It comes on connecting
	// and whenever the teacher changes it.
	ChatSettings struct {
		Hand    bool `json:"hand"`
		Private bool `json:"private"`
		Class   bool `json:"class"`
	}
	// HandRaise puts the student's hand up, or down again.
	HandRaise struct {
		Up bool `json:"up"`
	}
	// HandDown says that the teacher gave the word, or the hand fell.
	HandDown struct{}
	ChatSend struct {
		To   string `json:"to"`
		Text string `json:"text"`
	}
	// ChatPost is one message to show. From is the sender's name as the
	// teacher knows it; Teacher marks the teacher's own, which has no name,
	// and Mine the student's own.
	ChatPost struct {
		ID      uint32 `json:"id"`
		Room    string `json:"room"`
		From    string `json:"from,omitempty"`
		Teacher bool   `json:"teacher,omitempty"`
		Mine    bool   `json:"mine,omitempty"`
		Text    string `json:"text"`
		At      int64  `json:"at"` // Unix milliseconds of the teacher's clock
		// Past marks what was said before the student connected.
		Past bool `json:"past,omitempty"`
	}
	// ChatDelete takes a class message away from every window.
	ChatDelete struct {
		ID uint32 `json:"id"`
	}
	ChatRefused struct {
		Reason string `json:"reason"`
	}
)

func (ChatSettings) kind() string { return "chat_settings" }
func (HandRaise) kind() string    { return "hand_raise" }
func (HandDown) kind() string     { return "hand_down" }
func (ChatSend) kind() string     { return "chat_send" }
func (ChatPost) kind() string     { return "chat_post" }
func (ChatDelete) kind() string   { return "chat_delete" }
func (ChatRefused) kind() string  { return "chat_refused" }

func (ChatSettings) Validate() error { return nil }
func (HandRaise) Validate() error    { return nil }
func (HandDown) Validate() error     { return nil }
func (m ChatSend) Validate() error {
	return errors.Join(check(m.To == ChatToTeacher || m.To == ChatToClass, "to"), check(ValidChat(m.Text), "text"))
}
func (m ChatPost) Validate() error {
	return errors.Join(check(m.ID > 0, "id"), check(m.Room == RoomPrivate || m.Room == RoomClass, "room"),
		check(m.Teacher == (m.From == "") && !(m.Teacher && m.Mine) && (m.From == "" || ValidName(m.From)), "from"),
		check(ValidChat(m.Text), "text"), check(m.At > 0, "at"))
}
func (m ChatDelete) Validate() error { return check(m.ID > 0, "id") }
func (m ChatRefused) Validate() error {
	return check(m.Reason == RefusedClosed || m.Reason == RefusedSlow, "reason")
}

// ValidChat accepts one line of printable text, without spaces around it, of
// at most MaxChat characters.
func ValidChat(s string) bool {
	if s == "" || !utf8.ValidString(s) || utf8.RuneCountInString(s) > MaxChat || strings.TrimSpace(s) != s {
		return false
	}
	return !strings.ContainsFunc(s, func(r rune) bool { return !unicode.IsPrint(r) })
}

// CleanChat trims what was typed; it returns "" if that is still no message.
func CleanChat(s string) string {
	s = strings.TrimSpace(s)
	if !ValidChat(s) {
		return ""
	}
	return s
}
