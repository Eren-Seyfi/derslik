package student

import (
	"errors"
	"slices"
	"sync"

	"derslik/internal/protocol"
)

// Raising a hand and chatting. Everything goes to the teacher, which decides
// what is open and passes class messages on. Nothing is kept after the
// connection ends: the teacher sends what was said again on the next one.

const chatKept = 200 // per room

var (
	errChatText    = errors.New("Mesaj boş ya da 500 karakterden uzun.")
	errChatOffline = errors.New("Öğretmene bağlı değilsiniz.")
	errChatClosed  = errors.New("Öğretmen sohbeti kapattı.")
	errChatBusy    = errors.New("Biraz bekleyin.")
)

// ChatMessage is one message as the student's window shows it.
type ChatMessage struct {
	ID      uint32 `json:"id"`
	From    string `json:"from"`
	Teacher bool   `json:"teacher"`
	Mine    bool   `json:"mine"`
	Text    string `json:"text"`
	At      int64  `json:"at"`
}

// ChatState is everything the chat window and the menu show.
type ChatState struct {
	Connected bool                  `json:"connected"`
	Settings  protocol.ChatSettings `json:"settings"`
	HandUp    bool                  `json:"handUp"`
	Private   []ChatMessage         `json:"private"`
	Class     []ChatMessage         `json:"class"`
	Unread    int                   `json:"unread"`  // new messages of others since MarkRead
	Refused   string                `json:"refused"` // why the last message did not go, protocol.Refused…
}

// Chat holds the state of one agent. OnChange gets every new state; OnPrivate
// is told when the teacher writes to this student.
type Chat struct {
	OnChange  func(ChatState)
	OnPrivate func()

	mu    sync.Mutex
	state ChatState
	out   chan protocol.Message
}

func NewChat() *Chat {
	return &Chat{OnChange: func(ChatState) {}, OnPrivate: func() {}, out: make(chan protocol.Message, 4)}
}

// State returns a copy that can be kept.
func (c *Chat) State() ChatState {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.copy()
}

func (c *Chat) copy() ChatState {
	s := c.state
	s.Private = append([]ChatMessage{}, s.Private...)
	s.Class = append([]ChatMessage{}, s.Class...)
	return s
}

func (c *Chat) change(f func(*ChatState)) {
	c.mu.Lock()
	f(&c.state)
	s := c.copy()
	c.mu.Unlock()
	c.OnChange(s)
}

// MarkRead says that the window shows everything now.
func (c *Chat) MarkRead() {
	c.change(func(s *ChatState) { s.Unread = 0 })
}

// Send writes to the teacher (protocol.ChatToTeacher) or to the class.
func (c *Chat) Send(to, text string) error {
	if text = protocol.CleanChat(text); text == "" {
		return errChatText
	}
	if to != protocol.ChatToTeacher && to != protocol.ChatToClass {
		return errChatText
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	switch {
	case !c.state.Connected:
		return errChatOffline
	case to == protocol.ChatToTeacher && !c.state.Settings.Private, to == protocol.ChatToClass && !c.state.Settings.Class:
		return errChatClosed
	}
	select {
	case c.out <- protocol.ChatSend{To: to, Text: text}:
	default:
		return errChatBusy
	}
	c.state.Refused = ""
	return nil
}

// Raise puts the hand up or down. Up needs the teacher to allow it.
func (c *Chat) Raise(up bool) {
	c.mu.Lock()
	if up && (!c.state.Connected || !c.state.Settings.Hand) || up == c.state.HandUp {
		c.mu.Unlock()
		return
	}
	select {
	case c.out <- protocol.HandRaise{Up: up}:
		c.state.HandUp = up
	default:
	}
	s := c.copy()
	c.mu.Unlock()
	c.OnChange(s)
}

func (c *Chat) connected() {
	c.change(func(s *ChatState) { *s = ChatState{Connected: true} })
}

// disconnected drops what this connection did not send, without waiting: the
// session's writer may still be taking from out.
func (c *Chat) disconnected() {
	c.change(func(s *ChatState) {
		for {
			select {
			case <-c.out:
				continue
			default:
			}
			break
		}
		*s = ChatState{}
	})
}

// take handles a chat message from the teacher; it reports whether m was one.
func (c *Chat) take(m protocol.Message) bool {
	switch m := m.(type) {
	case protocol.ChatSettings:
		c.change(func(s *ChatState) {
			s.Settings = m
			if !m.Hand {
				s.HandUp = false
			}
		})
	case protocol.HandDown:
		c.change(func(s *ChatState) { s.HandUp = false })
	case protocol.ChatPost:
		msg := ChatMessage{ID: m.ID, From: m.From, Teacher: m.Teacher, Mine: m.Mine, Text: m.Text, At: m.At}
		c.change(func(s *ChatState) {
			if m.Room == protocol.RoomPrivate {
				s.Private = keep(s.Private, msg)
			} else {
				s.Class = keep(s.Class, msg)
			}
			if !m.Past && !m.Mine {
				s.Unread++
			}
		})
		if m.Room == protocol.RoomPrivate && msg.Teacher && !m.Past {
			c.OnPrivate()
		}
	case protocol.ChatDelete:
		c.change(func(s *ChatState) {
			s.Class = slices.DeleteFunc(s.Class, func(x ChatMessage) bool { return x.ID == m.ID })
		})
	case protocol.ChatRefused:
		c.change(func(s *ChatState) { s.Refused = m.Reason })
	default:
		return false
	}
	return true
}

func keep(list []ChatMessage, m ChatMessage) []ChatMessage {
	list = append(list, m)
	if len(list) > chatKept {
		list = slices.Clone(list[len(list)-chatKept:])
	}
	return list
}

// SendChat writes to the teacher or to the class of this agent's session.
func (a *Agent) SendChat(to, text string) error { return a.Chat.Send(to, text) }

// RaiseHand asks the teacher for the word, or takes the question back.
func (a *Agent) RaiseHand(up bool) { a.Chat.Raise(up) }
