package teacher

import (
	"errors"
	"time"

	"derslik/internal/identity"
	"derslik/internal/input"
	"derslik/internal/protocol"
)

// The enlarged student is watched at full size.
const enlargedFPS = 15

// Control is the state of the enlarged student's mouse and keyboard.
type Control string

const (
	ControlOff      Control = "off"
	ControlStarting Control = "starting"
	ControlOn       Control = "on"
	ControlFailed   Control = "failed" // the student side refused or ended it
)

var (
	errNotWatched    = errors.New("Bu bilgisayarın ekranı şu anda izlenmiyor.")
	errNotControlled = errors.New("Kontrol açık değil.")
)

// inputWait is how long one batch of input may wait for a slow student.
const inputWait = 2 * time.Second

// viewOf returns the size and rate a device should be sending. Needs mu.
func (s *Server) viewOf(sess *session) protocol.WatchView {
	v := protocol.WatchView{WatchID: sess.watchID, MaxWidth: gridWidth, MaxHeight: gridHeight, FPS: gridFPS}
	if sess.fp == s.enlarged || s.presenting(sess.fp) {
		v.MaxWidth, v.MaxHeight, v.FPS = protocol.MaxWidth, protocol.MaxHeight, enlargedFPS
	}
	return v
}

// Enlarge shows one student at full size; the one before goes back to the grid.
func (s *Server) Enlarge(fp identity.Fingerprint) error {
	s.mu.Lock()
	defer s.cfg.OnChange()
	defer s.mu.Unlock()
	if sess := s.sessions[fp]; sess == nil || !sess.watching {
		return errNotWatched
	}
	if s.enlarged != fp {
		s.setEnlarged(fp)
	}
	return nil
}

// Shrink returns to the grid and gives up control.
func (s *Server) Shrink() {
	s.mu.Lock()
	s.setEnlarged(identity.Fingerprint{})
	s.mu.Unlock()
	s.cfg.OnChange()
}

// setEnlarged needs mu.
func (s *Server) setEnlarged(fp identity.Fingerprint) {
	before := s.enlarged
	s.enlarged = fp
	for _, id := range []identity.Fingerprint{before, fp} {
		if sess := s.sessions[id]; sess != nil {
			s.stopControl(sess, "requested")
			sess.control = ControlOff
			if sess.asked {
				s.queue(sess, s.viewOf(sess))
			}
		}
	}
}

// StartControl asks the enlarged student for its mouse and keyboard.
func (s *Server) StartControl() error {
	s.mu.Lock()
	defer s.cfg.OnChange()
	defer s.mu.Unlock()
	sess := s.sessions[s.enlarged]
	if sess == nil || !sess.watching {
		return errNotWatched
	}
	if sess.control == ControlStarting || sess.control == ControlOn {
		return nil
	}
	sess.controlID++
	sess.control = ControlStarting
	s.queue(sess, protocol.ControlStart{ControlID: sess.controlID})
	return nil
}

func (s *Server) StopControl() {
	s.mu.Lock()
	if sess := s.sessions[s.enlarged]; sess != nil {
		s.stopControl(sess, "requested")
	}
	s.mu.Unlock()
	s.cfg.OnChange()
}

// stopControl tells the student and records the end. Needs mu.
func (s *Server) stopControl(sess *session, reason string) {
	if sess.control == ControlStarting || sess.control == ControlOn {
		s.queue(sess, protocol.ControlStop{ControlID: sess.controlID})
	}
	s.endControl(sess, reason)
	sess.control = ControlOff
}

// endControl records the end of control. Needs mu.
func (s *Server) endControl(sess *session, reason string) {
	if sess.control == ControlOn {
		s.record(EventControlStopped, sess.fp, reason)
	}
	if sess.control != ControlFailed {
		sess.control = ControlOff
	}
}

func (s *Server) onControlStarted(sess *session, id uint32) {
	s.mu.Lock()
	if sess.control != ControlStarting || id != sess.controlID {
		s.mu.Unlock()
		return
	}
	if s.record(EventControlStarted, sess.fp, "") != nil {
		// No control without a record of it.
		s.queue(sess, protocol.ControlStop{ControlID: id})
		sess.control = ControlFailed
	} else {
		sess.control = ControlOn
	}
	s.mu.Unlock()
	s.cfg.OnChange()
}

func (s *Server) onControlStopped(sess *session, m protocol.ControlStopped) {
	s.mu.Lock()
	if m.ControlID != sess.controlID || (sess.control != ControlStarting && sess.control != ControlOn) {
		s.mu.Unlock()
		return
	}
	s.endControl(sess, m.Reason)
	sess.control = ControlFailed
	s.mu.Unlock()
	s.cfg.OnChange()
}

// InputEvent is one mouse or keyboard event from the window. Code is the
// browser's name of the physical key.
type InputEvent struct {
	Kind   string  `json:"kind"`
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	Button int     `json:"button"`
	Down   bool    `json:"down"`
	DX     int     `json:"dx"`
	DY     int     `json:"dy"`
	Code   string  `json:"code"`
}

// SendInput passes events on in their order. The caller waits for it before
// sending more, so a slow student slows the sender instead of piling up input.
func (s *Server) SendInput(events []InputEvent) error {
	m := protocol.Input{Events: []protocol.InputEvent{}}
	for _, e := range events {
		out := protocol.InputEvent{Kind: e.Kind, X: e.X, Y: e.Y, Button: e.Button, Down: e.Down, DX: e.DX, DY: e.DY}
		if e.Kind == protocol.InputKey {
			var known bool
			if out.Key, known = input.ScanCode(e.Code); !known {
				continue // media keys and the like
			}
		}
		m.Events = append(m.Events, out)
	}

	s.mu.Lock()
	sess := s.sessions[s.enlarged]
	if sess == nil || sess.control != ControlOn {
		s.mu.Unlock()
		return errNotControlled
	}
	m.ControlID = sess.controlID
	s.mu.Unlock()
	if err := m.Validate(); err != nil {
		return err
	}

	// Outside the lock: only this student may be slow.
	t := time.NewTimer(inputWait)
	defer t.Stop()
	select {
	case sess.out <- m:
		return nil
	case <-sess.done:
		return errNotControlled
	case <-t.C:
		return errors.New("Öğrenci bilgisayarı yanıt vermiyor.")
	}
}
