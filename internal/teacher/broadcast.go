package teacher

import (
	"bytes"
	"context"
	"errors"
	"image"
	"time"

	"derslik/internal/capture"
	"derslik/internal/protocol"
)

const (
	broadcastFPS = 8
	// An unchanged screen is not sent again at full rate, only often enough for
	// late arrivals and for students to know that the broadcast is alive.
	broadcastRepeat = time.Second
)

// Broadcast is the state of the teacher's own screen.
type Broadcast string

const (
	BroadcastOff    Broadcast = "off"
	BroadcastOn     Broadcast = "on"
	BroadcastFailed Broadcast = "failed" // running, but the screen cannot be captured now
)

var errUncovered = errors.New("öğretmen penceresi yakalamadan gizlenemedi")

type broadcast struct {
	id     uint32
	cancel context.CancelFunc
	done   chan struct{}
	failed bool // belongs to Server.mu
}

// StartBroadcast shows the teacher's screen on every connected student, and on
// those who connect later. It needs no lesson.
func (s *Server) StartBroadcast() {
	s.mu.Lock()
	defer s.cfg.OnChange()
	defer s.mu.Unlock()
	if s.broadcast != nil || s.ctx.Err() != nil {
		return
	}
	s.broadcastID++
	ctx, cancel := context.WithCancel(s.ctx)
	b := &broadcast{id: s.broadcastID, cancel: cancel, done: make(chan struct{})}
	before := s.lastBroadcast
	s.broadcast, s.lastBroadcast = b, b
	s.recordBroadcast(EventBroadcastStarted)
	for _, sess := range s.sessions {
		s.queue(sess, protocol.BroadcastStart{BroadcastID: b.id})
	}
	go func() {
		defer close(b.done)
		if before != nil {
			<-before.done // its OnBroadcast(false) must not follow our true
		}
		s.cfg.OnBroadcast(true)
		defer s.cfg.OnBroadcast(false)
		s.runBroadcast(ctx, b)
	}()
}

func (s *Server) StopBroadcast() {
	s.mu.Lock()
	s.stopBroadcast()
	s.mu.Unlock()
	s.cfg.OnChange()
}

// stopBroadcast needs mu.
func (s *Server) stopBroadcast() {
	if s.broadcast == nil {
		return
	}
	s.broadcast.cancel()
	for _, sess := range s.sessions {
		s.queue(sess, protocol.BroadcastStop{BroadcastID: s.broadcast.id})
		sess.showing = false
	}
	s.broadcast = nil
	s.recordBroadcast(EventBroadcastStopped)
}

// recordBroadcast does not stop the teacher from showing their own screen when
// the log cannot be written: nobody is watched by it.
func (s *Server) recordBroadcast(event string) {
	if err := s.audit.write(event, Device{}, ""); err != nil {
		s.cfg.Log.Error("yayın kaydı yazılamadı", "hata", err)
	}
}

// runBroadcast encodes each picture once and hands the same bytes to everyone.
func (s *Server) runBroadcast(ctx context.Context, b *broadcast) {
	var (
		enc      capture.Encoder
		last     *image.RGBA
		data     []byte
		seq      uint32
		sentAt   time.Time
		failedAt time.Time
	)
	tick := time.NewTicker(time.Second / broadcastFPS)
	defer tick.Stop()
	for ctx.Err() == nil {
		now := time.Now()
		img, err := s.captureCovered()
		if err == nil && (data == nil || !same(img, last)) {
			var jpg []byte
			var w, h int
			if jpg, w, h, err = enc.Encode(img, protocol.BroadcastWidth, protocol.BroadcastHeight); err == nil {
				data, err = protocol.EncodeFrame(protocol.FromTeacher,
					protocol.Frame{ID: b.id, Seq: seq + 1, Captured: now, Width: w, Height: h, JPEG: jpg})
			}
			if err == nil {
				seq++
				last, sentAt = img, time.Time{}
			}
		}
		// A locked screen or an administrator prompt passes; keep trying.
		if err != nil {
			data = nil
			if failedAt.IsZero() {
				failedAt = now
				s.cfg.Log.Warn("yayın için ekran alınamıyor", "hata", err)
			}
		} else {
			failedAt = time.Time{}
			if now.Sub(sentAt) >= broadcastRepeat {
				sentAt = now
				s.share(b, data)
			}
		}
		s.setFailed(b, !failedAt.IsZero() && now.Sub(failedAt) >= time.Second)
		select {
		case <-ctx.Done():
		case <-tick.C:
		}
	}
}

// captureCovered never returns a picture that may show the teacher's window,
// because the grid in it has other students' screens. It looks again after the
// capture: the window may have been opened meanwhile.
func (s *Server) captureCovered() (*image.RGBA, error) {
	if !s.cfg.Covered() {
		return nil, errUncovered
	}
	img, err := s.cfg.Screen.Capture()
	if err == nil && !s.cfg.Covered() {
		return nil, errUncovered
	}
	return img, err
}

func same(a, b *image.RGBA) bool { return b != nil && a.Rect == b.Rect && bytes.Equal(a.Pix, b.Pix) }

// share leaves the picture for every session. Nobody is waited for: a student
// who has not taken the one before simply never sees it.
func (s *Server) share(b *broadcast, data []byte) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.broadcast != b {
		return
	}
	for _, sess := range s.sessions {
		sess.pictures.Put(data)
	}
}

func (s *Server) setFailed(b *broadcast, failed bool) {
	s.mu.Lock()
	changed := s.broadcast == b && b.failed != failed
	b.failed = failed
	s.mu.Unlock()
	if changed {
		s.cfg.OnChange()
	}
}

// writePictures sends the newest broadcast picture as fast as this student
// takes them.
func (s *Server) writePictures(ctx context.Context, sess *session) {
	for {
		data, err := sess.pictures.Get(ctx)
		if err != nil {
			return
		}
		if err := sess.conn.SendFrame(ctx, data); err != nil {
			sess.cancel()
			return
		}
	}
}

func (s *Server) onShowing(sess *session, m protocol.BroadcastShowing) {
	s.mu.Lock()
	if s.broadcast == nil || m.BroadcastID != s.broadcast.id {
		s.mu.Unlock()
		return
	}
	sess.showing = m.Showing
	s.mu.Unlock()
	s.cfg.OnChange()
}

// Broadcast returns whether the teacher's screen is being shown.
func (s *Server) Broadcast() Broadcast {
	s.mu.Lock()
	defer s.mu.Unlock()
	switch {
	case s.broadcast == nil:
		return BroadcastOff
	case s.broadcast.failed:
		return BroadcastFailed
	}
	return BroadcastOn
}
