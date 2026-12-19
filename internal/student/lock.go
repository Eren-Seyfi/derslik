package student

import (
	"context"
	"log/slog"
	"time"

	"derslik/internal/protocol"
)

// Locker keeps the student's own keyboard and mouse away while the teacher
// asks for attention. Its notice is always on screen while it holds input.
type Locker interface {
	// Lock returns once the notice is on screen and input is held. screen
	// covers everything with the notice; otherwise a banner says it. A second
	// call changes the notice without letting input through in between.
	Lock(ctx context.Context, screen bool) error
	// Unlock lets input through first, then removes the notice.
	Unlock()
	// AllowTeacher lets the teacher's own input through while they control
	// this computer.
	AllowTeacher(on bool)
}

const lockTimeout = 3 * time.Second

// lock is the one lock of a session. It ends with the session: a student is
// never left locked by a teacher who is gone.
type lock struct {
	locker Locker
	conn   frameConn
	log    *slog.Logger
	id     uint32 // zero while unlocked
}

func (l *lock) start(ctx context.Context, m protocol.Lock) {
	lctx, cancel := context.WithTimeout(ctx, lockTimeout)
	err := l.locker.Lock(lctx, m.Screen)
	cancel()
	if err != nil {
		l.log.Warn("kilitlenemedi", "hata", err)
		l.stop()
	} else {
		if l.id == 0 {
			l.log.Info("klavye ve fare kilitlendi", "ekran", m.Screen)
		}
		l.id = m.LockID
	}
	l.conn.Send(ctx, protocol.Locked{LockID: m.LockID, OK: err == nil})
}

func (l *lock) end(id uint32) {
	if id == l.id {
		l.stop()
	}
}

func (l *lock) stop() {
	l.locker.Unlock()
	if l.id != 0 {
		l.log.Info("kilit açıldı")
	}
	l.id = 0
}
