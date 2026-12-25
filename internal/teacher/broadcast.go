package teacher

import (
	"bytes"
	"context"
	"errors"
	"image"
	"time"

	"derslik/internal/capture"
	"derslik/internal/identity"
	"derslik/internal/protocol"
)

const (
	broadcastFPS = 8
	// An unchanged screen is not sent again. Students only hear that the
	// broadcast is alive.
	broadcastRepeat = time.Second
	// sharpAfter is the number of unchanged captures before the best picture.
	sharpAfter = 2
	// sharpTime is how long the best picture may be on its way.
	sharpTime   = 1500 * time.Millisecond
	minMeasured = 32 << 10
	// photoTime is how long content that PNG cannot compress stays JPEG before
	// PNG is tried again.
	photoTime = 3 * time.Second
)

// Broadcast is the state of the teacher's own screen.
type Broadcast string

const (
	BroadcastOff    Broadcast = "off"
	BroadcastOn     Broadcast = "on"
	BroadcastFailed Broadcast = "failed" // running, but the screen cannot be captured now
	BroadcastBoard  Broadcast = "board"  // the whiteboard is shown instead of the screen
	// BroadcastStudent shows a student's screen to the others, see present.go.
	BroadcastStudent Broadcast = "student"
)

var errUncovered = errors.New("öğretmen penceresi yakalamadan gizlenemedi")

type broadcast struct {
	id    uint32
	board bool // pictures come from the whiteboard, not the screen
	// student is the one whose screen is shown, zero for the teacher's own.
	// That student gets no broadcast and no lock.
	student identity.Fingerprint
	present uint32 // the presentation's id, told to the student
	// since is when the student's notice was up, by its clock; pictures taken
	// before it never go to the class.
	since  time.Time
	cancel context.CancelFunc
	done   chan struct{}

	// The newest student picture, decoded; only runBroadcast uses them.
	seq uint32
	img *image.RGBA

	// Both belong to Server.mu.
	failed  bool
	picture []byte // the newest one, for students who connect later
}

// StartBroadcast shows the teacher's screen on every connected student, and on
// those who connect later. It needs no lesson. A shown board gives way.
func (s *Server) StartBroadcast() {
	s.mu.Lock()
	if s.broadcast != nil && s.broadcast.board {
		s.stopBroadcast()
	}
	s.mu.Unlock()
	s.startBroadcast(false)
}

func (s *Server) startBroadcast(board bool) {
	s.mu.Lock()
	s.beginBroadcast(&broadcast{board: board})
	s.mu.Unlock()
	s.cfg.OnChange()
}

// beginBroadcast starts b unless another broadcast runs. It needs mu.
func (s *Server) beginBroadcast(b *broadcast) bool {
	if s.broadcast != nil || s.ctx.Err() != nil {
		return false
	}
	s.broadcastID++
	ctx, cancel := context.WithCancel(s.ctx)
	b.id, b.cancel, b.done = s.broadcastID, cancel, make(chan struct{})
	before := s.lastBroadcast
	s.broadcast, s.lastBroadcast = b, b
	s.recordBroadcast(EventBroadcastStarted, b)
	for _, sess := range s.sessions {
		if b.audience(sess) {
			s.queue(sess, protocol.BroadcastStart{BroadcastID: b.id})
		}
	}
	s.relock()
	go func() {
		defer close(b.done)
		if before != nil {
			<-before.done // its OnBroadcast(false) must not follow our true
		}
		if b.ownScreen() { // the board shows no screen, the window need not hide
			s.cfg.OnBroadcast(true)
			defer s.cfg.OnBroadcast(false)
		}
		s.runBroadcast(ctx, b)
	}()
	return true
}

// ownScreen tells whether the teacher's screen is captured.
func (b *broadcast) ownScreen() bool { return !b.board && b.student.IsZero() }

// audience tells whether a student gets the broadcast: everybody but the one
// whose screen it is.
func (b *broadcast) audience(sess *session) bool { return sess.fp != b.student }

func (s *Server) StopBroadcast() {
	s.mu.Lock()
	s.dropPending() // a student's screen asked for but not yet shown
	s.stopBroadcast()
	s.mu.Unlock()
	s.cfg.OnChange()
}

// stopBroadcast needs mu.
func (s *Server) stopBroadcast() {
	if s.broadcast == nil {
		return
	}
	b := s.broadcast
	b.cancel()
	for _, sess := range s.sessions {
		if b.audience(sess) {
			s.queue(sess, protocol.BroadcastStop{BroadcastID: b.id})
		}
		sess.showing = false
	}
	s.recordBroadcast(EventBroadcastStopped, b)
	s.broadcast = nil
	if !b.student.IsZero() {
		s.endPresent(b)
	}
	s.relock()
}

// recordBroadcast does not stop the teacher from showing their own screen when
// the log cannot be written: nobody is watched by it.
func (s *Server) recordBroadcast(event string, b *broadcast) {
	reason := ""
	if b.board {
		reason = "board"
	} else if !b.student.IsZero() {
		reason = "student"
	}
	if err := s.audit.write(event, Device{}, reason); err != nil {
		s.cfg.Log.Error("yayın kaydı yazılamadı", "hata", err)
	}
}

// runBroadcast encodes each picture once and hands the same bytes to everyone.
func (s *Server) runBroadcast(ctx context.Context, b *broadcast) {
	var (
		p        = pictures{id: b.id}
		tune     = newTuner(time.Now())
		last     *image.RGBA // what students see now
		still    int         // ticks without a change
		made     int         // pictures since the last judgement
		spent    time.Duration
		judged   = time.Now()
		spokeAt  time.Time
		failedAt time.Time
	)
	tick := time.NewTicker(time.Second / broadcastFPS)
	defer tick.Stop()
	for ctx.Err() == nil {
		now := time.Now()
		img, err := s.picture(b)
		switch {
		case err != nil:
		case !same(img, last):
			var data []byte
			var sharp bool
			if data, sharp, err = p.moving(img, levels[tune.level], now); err == nil {
				s.share(b, data, sharp)
				last, still, spokeAt = img, 0, now
				made++
				spent += time.Since(now)
			}
		default:
			if still++; still >= sharpAfter {
				s.sharpen(b, &p, img)
			}
			if now.Sub(spokeAt) >= broadcastRepeat {
				spokeAt = now
				s.stillThere(b)
			}
		}
		// A locked screen or an administrator prompt passes; keep trying.
		if err != nil {
			last = nil
			s.forget(b)
			if failedAt.IsZero() {
				failedAt = now
				s.cfg.Log.Warn("yayın için ekran alınamıyor", "hata", err)
			}
		} else {
			failedAt = time.Time{}
		}
		s.setFailed(b, !failedAt.IsZero() && now.Sub(failedAt) >= time.Second)

		if now.Sub(judged) >= time.Second {
			if made >= 3 { // a still screen says nothing about the network
				students, behind := s.keepingUp()
				before := tune.level
				tune.judge(now, students, behind, spent/time.Duration(made))
				if tune.level != before {
					s.cfg.Log.Info("yayın kalitesi değişti", "seviye", tune.level, "öğrenci", students, "geride", behind)
				}
			}
			judged, made, spent = now, 0, 0
		}
		select {
		case <-ctx.Done():
		case <-tick.C:
		}
	}
}

// pictures encodes one screen in the forms students may need, each at most once.
type pictures struct {
	enc   capture.Encoder
	id    uint32
	seq   uint32
	photo time.Time   // until then the content is no good for PNG
	of    *image.RGBA // the screen sharp and clear were made from
	sharp []byte      // PNG, nil if it is too large
	clear []byte      // the best JPEG, made only if somebody needs it
}

func (p *pictures) frame(data []byte, w, h int, err error) ([]byte, error) {
	if err != nil {
		return nil, err
	}
	p.seq++
	return protocol.EncodeFrame(protocol.FromTeacher, protocol.Frame{ID: p.id, Seq: p.seq, Captured: time.Now(), Width: w, Height: h, Picture: data})
}

func (p *pictures) jpeg(img *image.RGBA, l level) ([]byte, error) {
	return p.frame(p.enc.Encode(img, l.maxWidth, l.maxHeight, l.quality))
}

func (p *pictures) png(img *image.RGBA) ([]byte, error) {
	return p.frame(p.enc.Lossless(img, protocol.BroadcastWidth, protocol.BroadcastHeight))
}

// moving makes the picture of a changing screen. Windows and text are about as
// small in PNG as in JPEG; a film is not, and is sent as JPEG.
func (p *pictures) moving(img *image.RGBA, l level, now time.Time) (data []byte, sharp bool, err error) {
	if l.quality == 0 {
		if now.After(p.photo) {
			data, err = p.png(img)
			if err == nil && len(data) <= min(img.Rect.Dx()*img.Rect.Dy(), l.maxWidth*l.maxHeight)/2 {
				return data, true, nil
			}
			p.photo = now.Add(photoTime)
		}
		l = levels[1]
	}
	data, err = p.jpeg(img, l)
	return data, false, err
}

// sharpen gives each student the best picture of a still screen that its
// connection carries quickly.
func (s *Server) sharpen(b *broadcast, p *pictures, img *image.RGBA) {
	// Encoding takes a while, so it happens between the locks.
	need := func(sess *session) bool { return !sess.sharp && b.audience(sess) }
	if !s.anySession(need) {
		return
	}
	if p.of != img {
		p.of, p.clear = img, nil
		p.sharp, _ = p.png(img)
	}
	need = func(sess *session) bool {
		return !sess.sharp && b.audience(sess) && (p.sharp == nil || !sess.carries(len(p.sharp)))
	}
	if p.clear == nil && s.anySession(need) {
		p.clear, _ = p.jpeg(img, level{protocol.BroadcastWidth, protocol.BroadcastHeight, 95})
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.broadcast != b {
		return
	}
	for _, sess := range s.sessions {
		if sess.sharp || !b.audience(sess) {
			continue
		}
		sess.sharp = true
		for _, data := range [][]byte{p.sharp, p.clear} {
			if data != nil && sess.carries(len(data)) {
				sess.pictures.Put(data)
				break
			}
		}
	}
}

func (s *Server) anySession(is func(*session) bool) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, sess := range s.sessions {
		if is(sess) {
			return true
		}
	}
	return false
}

// carries tells whether a picture of this size arrives quickly. Needs mu.
func (sess *session) carries(size int) bool {
	return sess.rate == 0 || float64(size)/sess.rate <= sharpTime.Seconds()
}

// keepingUp counts the students, and those who missed most pictures since the
// last call.
func (s *Server) keepingUp() (students, behind int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, sess := range s.sessions {
		if sess.offered > 0 {
			students++
			if sess.missed*2 > sess.offered {
				behind++
			}
		}
		sess.offered, sess.missed = 0, 0
	}
	return students, behind
}

// stillThere tells the students that the picture they have is still right.
func (s *Server) stillThere(b *broadcast) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.broadcast != b {
		return
	}
	for _, sess := range s.sessions {
		if b.audience(sess) {
			s.queue(sess, protocol.BroadcastAlive{BroadcastID: b.id})
		}
	}
}

// forget keeps newcomers from getting an old picture.
func (s *Server) forget(b *broadcast) {
	s.mu.Lock()
	b.picture = nil
	s.mu.Unlock()
}

// picture is what the students should see now.
func (s *Server) picture(b *broadcast) (*image.RGBA, error) {
	if b.board {
		return s.boardPicture(), nil
	}
	if !b.student.IsZero() {
		return s.studentPicture(b)
	}
	return s.captureCovered()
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
func (s *Server) share(b *broadcast, data []byte, sharp bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.broadcast != b {
		return
	}
	b.picture = data
	for _, sess := range s.sessions {
		if !b.audience(sess) {
			continue
		}
		sess.offered++
		if sess.pictures.Put(data) {
			sess.missed++
		}
		sess.sharp = sharp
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
		start := time.Now()
		if err := sess.conn.SendFrame(ctx, data); err != nil {
			sess.cancel()
			return
		}
		if len(data) < minMeasured {
			continue // would only measure the buffers
		}
		rate := float64(len(data)) / max(time.Since(start).Seconds(), 1e-6)
		s.mu.Lock()
		if sess.rate != 0 {
			rate = (rate + sess.rate) / 2
		}
		sess.rate = rate
		s.mu.Unlock()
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
	case s.broadcast.board:
		return BroadcastBoard
	case !s.broadcast.student.IsZero():
		return BroadcastStudent
	case s.broadcast.failed:
		return BroadcastFailed
	}
	return BroadcastOn
}
