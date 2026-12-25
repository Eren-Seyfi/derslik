package teacher

import (
	"fmt"

	"derslik/internal/protocol"
)

// Lock is what the teacher asked students' keyboards and mice for.
type Lock string

const (
	LockOff    Lock = ""
	LockScreen Lock = "screen" // the screen is covered as well
	LockInput  Lock = "input"  // the screen stays visible
)

// DeviceLock is how one student answered the running lock.
type DeviceLock string

const (
	DeviceUnlocked   DeviceLock = ""
	DeviceLocked     DeviceLock = "locked"
	DeviceLockFailed DeviceLock = "failed"
	DeviceLocking    DeviceLock = "pending" // no answer yet
)

const (
	EventLockStarted = "lock_started"
	EventLockStopped = "lock_stopped"
)

// lockState is the running lock. Every change of what students see gets a new
// id, so a late answer to an older one counts for nothing.
type lockState struct {
	id   uint32
	mode Lock
}

// SetLock locks or unlocks every student, and later arrivals too. Like
// watching, it does not start when the log cannot be written.
func (s *Server) SetLock(mode Lock) error {
	if mode != LockOff && mode != LockScreen && mode != LockInput {
		return fmt.Errorf("bilinmeyen kilit: %q", mode)
	}
	s.mu.Lock()
	defer s.cfg.OnChange()
	defer s.mu.Unlock()
	if mode == LockOff {
		s.unlock()
		return nil
	}
	if s.lock.mode == mode {
		return nil
	}
	if err := s.audit.write(EventLockStarted, Device{}, string(mode)); err != nil {
		return fmt.Errorf("Kayıt yazılamadığı için kilitlenmedi. (%w)", err)
	}
	s.lock.mode = mode
	s.relock()
	return nil
}

// unlock needs mu.
func (s *Server) unlock() {
	if s.lock.mode == LockOff {
		return
	}
	for _, sess := range s.sessions {
		if sess.lockSent != 0 {
			s.queue(sess, protocol.Unlock{LockID: sess.lockSent})
		}
		sess.lock, sess.lockSent = 0, 0
	}
	s.lock.mode = LockOff
	if err := s.audit.write(EventLockStopped, Device{}, ""); err != nil {
		s.cfg.Log.Error("kilit kaydı yazılamadı", "hata", err)
	}
}

// relock sends what students should see now. It needs mu, and runs again when
// a broadcast starts or stops: a covered screen would hide the broadcast.
func (s *Server) relock() {
	if s.lock.mode == LockOff {
		return
	}
	s.lockID++
	s.lock.id = s.lockID
	for _, sess := range s.sessions {
		s.sendLock(sess)
	}
}

// sendLock needs mu. The student whose screen is shown to the class must be
// able to use it, and is let go.
func (s *Server) sendLock(sess *session) {
	sess.lock = 0
	if s.broadcast != nil && !s.broadcast.audience(sess) {
		if sess.lockSent != 0 {
			s.queue(sess, protocol.Unlock{LockID: sess.lockSent})
		}
		sess.lockSent = 0
		return
	}
	sess.lockSent = s.lock.id
	s.queue(sess, protocol.Lock{LockID: s.lock.id, Screen: s.lock.mode == LockScreen && s.broadcast == nil})
}

func (s *Server) onLocked(sess *session, m protocol.Locked) {
	s.mu.Lock()
	changed := m.LockID == s.lock.id && s.lock.mode != LockOff
	if changed {
		sess.lock = m.LockID
		sess.lockFailed = !m.OK
		if !m.OK {
			s.cfg.Log.Warn("öğrenci kilitlenemedi", "cihaz", sess.fp.Short())
		}
	}
	s.mu.Unlock()
	if changed {
		s.cfg.OnChange()
	}
}

// deviceLock needs mu.
func (s *Server) deviceLock(sess *session) DeviceLock {
	switch {
	case s.lock.mode == LockOff, sess.lockSent == 0:
		return DeviceUnlocked
	case sess.lock != s.lock.id:
		return DeviceLocking
	case sess.lockFailed:
		return DeviceLockFailed
	}
	return DeviceLocked
}

// Locked returns the lock the teacher chose.
func (s *Server) Locked() Lock {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.lock.mode
}
