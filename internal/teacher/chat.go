package teacher

import (
	"errors"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"derslik/internal/identity"
	"derslik/internal/protocol"
)

// Hands and chat. Every message goes through here: students never reach each
// other, and the name on a class message is the one this program keeps for
// the computer. Nothing is written to disk or to the audit log.

const (
	defaultChatGap = 2 * time.Second // between two messages of one student
	chatKept       = 200             // per room, in memory
	chatHistory    = 40              // per room, to a student that connects
)

var (
	errChatText    = errors.New("Mesaj boş ya da 500 karakterden uzun.")
	errChatOffline = errors.New("Bu öğrenci şu an bağlı değil.")
)

// ChatSettings says what students may do; all of it starts off.
type ChatSettings struct {
	Hand    bool `json:"hand"`    // raise a hand
	Private bool `json:"private"` // write to the teacher
	Class   bool `json:"class"`   // write to the class
}

// ChatEntry is one message. FromID is the student's device, empty for the
// teacher.
type ChatEntry struct {
	ID      uint32 `json:"id"`
	From    string `json:"from"`
	FromID  string `json:"fromId"`
	Teacher bool   `json:"teacher"`
	Text    string `json:"text"`
	At      int64  `json:"at"` // Unix milliseconds
}

// ChatView is what the teacher window shows of the chat.
type ChatView struct {
	Settings ChatSettings `json:"settings"`
	Class    []ChatEntry  `json:"class"`
	Hands    []string     `json:"hands"`  // device ids, first raised first
	Unread   int          `json:"unread"` // private messages not yet opened
}

type chatState struct {
	settings ChatSettings
	next     uint32
	class    []ChatEntry
	private  map[identity.Fingerprint][]ChatEntry
	unread   map[identity.Fingerprint]int
	hands []identity.Fingerprint
	last  map[identity.Fingerprint]time.Time
}

func newChatState() chatState {
	return chatState{private: map[identity.Fingerprint][]ChatEntry{}, unread: map[identity.Fingerprint]int{},
		last: map[identity.Fingerprint]time.Time{}}
}

func (s *Server) chatGap() time.Duration {
	if s.cfg.ChatGap > 0 {
		return s.cfg.ChatGap
	}
	return defaultChatGap
}

// The functions down to the exported ones need s.mu.

func (s *Server) newEntry(from identity.Fingerprint, text string) ChatEntry {
	s.chat.next++
	e := ChatEntry{ID: s.chat.next, Text: text, At: time.Now().UnixMilli()}
	if from.IsZero() {
		e.Teacher = true
	} else {
		e.FromID = from.String()
		var name string
		if d, ok := s.store.Get(from); ok {
			name = d.Name
		}
		e.From = senderName(name)
	}
	return e
}

const studentMark = " (öğrenci)"

// senderName is a student's name as the chat shows it: never empty, and never
// one that reads like the teacher or like "you". The name follows what the
// student's computer says until the teacher changes it.
func senderName(name string) string {
	name = protocol.CleanName(name, "")
	if name == "" {
		return "Öğrenci"
	}
	folded := strings.Map(func(r rune) rune {
		switch r = unicode.ToLower(r); r {
		case 'ö':
			return 'o'
		case 'ğ':
			return 'g'
		case 'ı', 'i', 'î':
			return 'i'
		case 'ş':
			return 's'
		case 'ü', 'û':
			return 'u'
		case 'ç':
			return 'c'
		}
		if unicode.IsLetter(r) {
			return r
		}
		return -1
	}, strings.ReplaceAll(name, "İ", "i"))
	if !strings.HasPrefix(folded, "ogretmen") && !strings.HasPrefix(folded, "hoca") && folded != "siz" {
		return name
	}
	r := []rune(name)
	if room := protocol.MaxName - utf8.RuneCountInString(studentMark); len(r) > room {
		name = strings.TrimSpace(string(r[:room]))
	}
	return name + studentMark
}

func kept(list []ChatEntry, e ChatEntry) []ChatEntry {
	list = append(list, e)
	if len(list) > chatKept {
		list = slices.Clone(list[len(list)-chatKept:])
	}
	return list
}

// post is e as sess sees it.
func post(e ChatEntry, room string, sess *session) protocol.ChatPost {
	return protocol.ChatPost{ID: e.ID, Room: room, From: e.From, Teacher: e.Teacher, Mine: !e.Teacher && e.FromID == sess.fp.String(),
		Text: e.Text, At: e.At}
}

func (s *Server) chatSettings() protocol.ChatSettings {
	c := s.chat.settings
	return protocol.ChatSettings{Hand: c.Hand, Private: c.Private, Class: c.Class}
}

// greetChat tells a student that connects what is allowed and what the class
// said. Private messages are not sent again: nothing proves that the same
// person sits at the computer, and the name it gives is only its word.
func (s *Server) greetChat(sess *session) {
	s.queue(sess, s.chatSettings())
	for _, e := range lastOf(s.chat.class) {
		m := post(e, protocol.RoomClass, sess)
		m.Past = true
		s.queue(sess, m)
	}
}

func lastOf(list []ChatEntry) []ChatEntry {
	return list[max(0, len(list)-chatHistory):]
}

func (s *Server) handUp(fp identity.Fingerprint) bool { return slices.Contains(s.chat.hands, fp) }

// dropHand forgets a raised hand; tell says so to the student.
func (s *Server) dropHand(fp identity.Fingerprint, tell bool) {
	if !s.handUp(fp) {
		return
	}
	s.chat.hands = slices.DeleteFunc(s.chat.hands, func(h identity.Fingerprint) bool { return h == fp })
	if sess := s.sessions[fp]; tell && sess != nil {
		s.queue(sess, protocol.HandDown{})
	}
}

func (s *Server) dropHands() {
	for _, fp := range slices.Clone(s.chat.hands) {
		s.dropHand(fp, true)
	}
}

// current tells whether sess is still the connection of its device; one
// that was removed or replaced may still deliver a last message.
func (s *Server) current(sess *session) bool { return s.sessions[sess.fp] == sess }

func (s *Server) onHandRaise(sess *session, m protocol.HandRaise) {
	s.mu.Lock()
	switch {
	case !s.current(sess):
	case !m.Up:
		s.dropHand(sess.fp, false)
	case !s.chat.settings.Hand:
		s.queue(sess, protocol.HandDown{})
	case !s.handUp(sess.fp):
		s.chat.hands = append(s.chat.hands, sess.fp)
	}
	s.mu.Unlock()
	s.cfg.OnChange()
}

func (s *Server) onChatSend(sess *session, m protocol.ChatSend) {
	s.mu.Lock()
	defer s.cfg.OnChange()
	defer s.mu.Unlock()
	if !s.current(sess) {
		return
	}
	open := (m.To == protocol.ChatToTeacher && s.chat.settings.Private) || (m.To == protocol.ChatToClass && s.chat.settings.Class)
	if !open {
		s.queue(sess, protocol.ChatRefused{Reason: protocol.RefusedClosed})
		return
	}
	now := time.Now()
	if now.Sub(s.chat.last[sess.fp]) < s.chatGap() {
		s.queue(sess, protocol.ChatRefused{Reason: protocol.RefusedSlow})
		return
	}
	s.chat.last[sess.fp] = now
	e := s.newEntry(sess.fp, m.Text)
	if m.To == protocol.ChatToClass {
		s.chat.class = kept(s.chat.class, e)
		for _, other := range s.sessions {
			s.queue(other, post(e, protocol.RoomClass, other))
		}
		return
	}
	s.chat.private[sess.fp] = kept(s.chat.private[sess.fp], e)
	s.chat.unread[sess.fp]++
	s.queue(sess, post(e, protocol.RoomPrivate, sess))
}

// ChatView returns the class chat and the raised hands.
func (s *Server) ChatView() ChatView {
	s.mu.Lock()
	defer s.mu.Unlock()
	v := ChatView{Settings: s.chat.settings, Class: slices.Clone(s.chat.class), Hands: []string{}}
	if v.Class == nil {
		v.Class = []ChatEntry{}
	}
	for _, fp := range s.chat.hands {
		v.Hands = append(v.Hands, fp.String())
	}
	for _, n := range s.chat.unread {
		v.Unread += n
	}
	return v
}

// SetChatSettings opens and closes; closing "hand" lowers every hand.
func (s *Server) SetChatSettings(c ChatSettings) {
	s.mu.Lock()
	s.chat.settings = c
	if !c.Hand {
		s.dropHands()
	}
	m := s.chatSettings()
	for _, sess := range s.sessions {
		s.queue(sess, m)
	}
	s.mu.Unlock()
	s.cfg.OnChange()
}

// SendClassChat writes to every student, whether or not they may answer.
func (s *Server) SendClassChat(text string) error {
	if text = protocol.CleanChat(text); text == "" {
		return errChatText
	}
	s.mu.Lock()
	e := s.newEntry(identity.Fingerprint{}, text)
	s.chat.class = kept(s.chat.class, e)
	for _, sess := range s.sessions {
		s.queue(sess, post(e, protocol.RoomClass, sess))
	}
	s.mu.Unlock()
	s.cfg.OnChange()
	return nil
}

// SendPrivateChat writes to one connected student.
func (s *Server) SendPrivateChat(fp identity.Fingerprint, text string) error {
	if text = protocol.CleanChat(text); text == "" {
		return errChatText
	}
	s.mu.Lock()
	sess := s.sessions[fp]
	if sess == nil {
		s.mu.Unlock()
		if !s.store.Has(fp) {
			return ErrUnknownDevice
		}
		return errChatOffline
	}
	e := s.newEntry(identity.Fingerprint{}, text)
	s.chat.private[fp] = kept(s.chat.private[fp], e)
	s.queue(sess, post(e, protocol.RoomPrivate, sess))
	s.mu.Unlock()
	s.cfg.OnChange()
	return nil
}

// PrivateChat returns the messages with one student, and counts them read.
func (s *Server) PrivateChat(fp identity.Fingerprint) []ChatEntry {
	s.mu.Lock()
	had := s.chat.unread[fp] > 0
	delete(s.chat.unread, fp)
	out := slices.Clone(s.chat.private[fp])
	s.mu.Unlock()
	if had {
		s.cfg.OnChange()
	}
	if out == nil {
		out = []ChatEntry{}
	}
	return out
}

// DeleteClassChat takes a class message away from every window.
func (s *Server) DeleteClassChat(id uint32) {
	s.mu.Lock()
	n := len(s.chat.class)
	s.chat.class = slices.DeleteFunc(s.chat.class, func(e ChatEntry) bool { return e.ID == id })
	if len(s.chat.class) != n {
		for _, sess := range s.sessions {
			s.queue(sess, protocol.ChatDelete{ID: id})
		}
	}
	s.mu.Unlock()
	s.cfg.OnChange()
}

// LowerHand gives the student the word.
func (s *Server) LowerHand(fp identity.Fingerprint) {
	s.mu.Lock()
	s.dropHand(fp, true)
	s.mu.Unlock()
	s.cfg.OnChange()
}

// forgetChat drops what is kept of a removed device.
func (s *Server) forgetChat(fp identity.Fingerprint) {
	s.dropHand(fp, false)
	delete(s.chat.private, fp)
	delete(s.chat.unread, fp)
	delete(s.chat.last, fp)
}
