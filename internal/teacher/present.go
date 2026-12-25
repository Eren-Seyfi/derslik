package teacher

import (
	"bytes"
	"errors"
	"image"
	"image/draw"
	"image/jpeg"
	"time"

	"derslik/internal/identity"
	"derslik/internal/protocol"
)

const (
	EventPresentStarted = "present_started"
	EventPresentStopped = "present_stopped"
)

var (
	errPresentNotWatched = errors.New("Bu öğrencinin ekranı izlenmiyor. Önce dersi başlatın.")
	errNoStudentPicture  = errors.New("öğrencinin ekran görüntüsü henüz yok")
)

// presentation is one asked for, while the student's notice comes up.
type presentation struct {
	fp identity.Fingerprint
	id uint32
}

// Present shows one watched student's screen to every other student, in
// place of any broadcast. The student's notice says so first; until it does,
// nothing of that screen leaves this computer.
func (s *Server) Present(fp identity.Fingerprint) error {
	s.mu.Lock()
	defer s.cfg.OnChange()
	defer s.mu.Unlock()
	sess := s.sessions[fp]
	if s.lesson.IsZero() || sess == nil || !sess.watching {
		return errPresentNotWatched
	}
	if (s.broadcast != nil && s.broadcast.student == fp) || (s.pending != nil && s.pending.fp == fp) {
		return nil
	}
	s.dropPending()
	s.presentID++
	s.pending = &presentation{fp: fp, id: s.presentID}
	s.presentFailed = false
	sess.wantsToPresent = false
	s.queue(sess, protocol.PresentStart{PresentID: s.presentID})
	s.queue(sess, s.viewOf(sess)) // the class gets the full picture
	return nil
}

// DismissPresent forgets that a student asked to show its screen.
func (s *Server) DismissPresent(fp identity.Fingerprint) {
	s.mu.Lock()
	if sess := s.sessions[fp]; sess != nil {
		sess.wantsToPresent = false
	}
	s.mu.Unlock()
	s.cfg.OnChange()
}

// dropPending gives up a presentation that has not started. Needs mu.
func (s *Server) dropPending() {
	p := s.pending
	if p == nil {
		return
	}
	s.pending = nil
	if sess := s.sessions[p.fp]; sess != nil {
		s.queue(sess, protocol.PresentStop{PresentID: p.id})
		if sess.asked {
			s.queue(sess, s.viewOf(sess))
		}
	}
}

func (s *Server) onPresentShown(sess *session, m protocol.PresentShown) {
	s.mu.Lock()
	p := s.pending
	if p == nil || p.fp != sess.fp || p.id != m.PresentID {
		s.mu.Unlock()
		return
	}
	switch {
	case !m.OK:
		s.cfg.Log.Warn("öğrencide sınıfa gösterme uyarısı çıkmadı", "cihaz", sess.fp.Short())
		s.presentFailed = true
		s.dropPending()
	case !sess.watching:
		s.dropPending()
	case s.record(EventPresentStarted, sess.fp, "") != nil:
		// Nobody's screen goes to the class without a record of it.
		s.presentFailed = true
		s.dropPending()
	default:
		s.pending = nil
		s.stopBroadcast()
		if !s.beginBroadcast(&broadcast{student: p.fp, present: p.id, since: time.UnixMilli(m.Since)}) {
			s.endPresent(&broadcast{student: p.fp, present: p.id})
		}
	}
	s.mu.Unlock()
	s.cfg.OnChange()
}

// endPresent tells the shown student and records the end. Needs mu.
func (s *Server) endPresent(b *broadcast) {
	s.record(EventPresentStopped, b.student, "")
	if sess := s.sessions[b.student]; sess != nil {
		s.queue(sess, protocol.PresentStop{PresentID: b.present})
		if sess.asked {
			s.queue(sess, s.viewOf(sess))
		}
	}
}

// presenting tells whether this student's screen is, or is about to be,
// shown to the class. Needs mu.
func (s *Server) presenting(fp identity.Fingerprint) bool {
	return (s.broadcast != nil && s.broadcast.student == fp) || (s.pending != nil && s.pending.fp == fp)
}

// stopPresentOf ends whatever presentation shows this student, when its watch
// ends. Needs mu.
func (s *Server) stopPresentOf(fp identity.Fingerprint) {
	if s.pending != nil && s.pending.fp == fp {
		s.dropPending()
	}
	if s.broadcast != nil && s.broadcast.student == fp {
		s.stopBroadcast()
	}
}

func (s *Server) onPresentRequest(sess *session, m protocol.PresentRequest) {
	s.mu.Lock()
	changed := sess.wantsToPresent != m.Want && !s.presenting(sess.fp)
	if changed {
		sess.wantsToPresent = m.Want
	}
	s.mu.Unlock()
	if changed {
		s.cfg.OnChange()
	}
}

// studentPicture is the shown student's newest watch picture. It is decoded
// only when a new one came.
func (s *Server) studentPicture(b *broadcast) (*image.RGBA, error) {
	s.mu.Lock()
	var data []byte
	var seq uint32
	// Only a picture taken after the notice was up, by the student's clock.
	if sess := s.sessions[b.student]; sess != nil && sess.watching && sess.frameAt.After(b.since) {
		data, seq = sess.frame, sess.seq
	}
	s.mu.Unlock()
	if data == nil {
		return nil, errNoStudentPicture
	}
	if b.img != nil && seq == b.seq {
		return b.img, nil
	}
	img, err := decodeStudentFrame(data)
	if err != nil {
		return nil, err
	}
	b.seq, b.img = seq, img
	return img, nil
}

// decodeStudentFrame reads a picture a student sent; its size was checked
// when it came, and is checked again before anything is allocated.
func decodeStudentFrame(data []byte) (*image.RGBA, error) {
	cfg, err := jpeg.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	if cfg.Width < 1 || cfg.Height < 1 || cfg.Width > protocol.MaxWidth || cfg.Height > protocol.MaxHeight {
		return nil, errors.New("öğrenci resmi çok büyük")
	}
	img, err := jpeg.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	rgba := image.NewRGBA(img.Bounds())
	draw.Draw(rgba, rgba.Rect, img, img.Bounds().Min, draw.Src)
	return rgba, nil
}

// Presentation returns the student shown, or about to be shown, to the class.
func (s *Server) Presentation() (id string, pending, failed bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	switch {
	case s.pending != nil:
		return s.pending.fp.String(), true, false
	case s.broadcast != nil && !s.broadcast.student.IsZero():
		return s.broadcast.student.String(), false, false
	}
	return "", false, s.presentFailed
}
