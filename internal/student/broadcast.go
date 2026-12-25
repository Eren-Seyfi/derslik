package student

import (
	"context"
	"log/slog"
	"sync/atomic"
	"time"

	"derslik/internal/protocol"
	"derslik/internal/stream"
)

// pictureTimeout frees the student's screen when nothing comes from the teacher
// any more. Something comes every second, even from a still screen.
const pictureTimeout = 10 * time.Second

// Projector shows the teacher's screen over everything else.
type Projector interface {
	// Show puts a JPEG or PNG up and reports whether the student can see it
	// yet. It is called again with the same picture about once a second.
	Show(picture []byte) (visible bool)
	Hide()
}

// broadcast is one showing of the teacher's screen. It has its own goroutine,
// so a slow window only skips pictures and never delays the connection.
type broadcast struct {
	id       uint32
	pictures *stream.Latest[[]byte]
	cancel   context.CancelFunc
	done     chan struct{}
	heard    atomic.Int64 // time of the last sign of life
}

func (a *Agent) startBroadcast(session context.Context, c frameConn, id uint32) *broadcast {
	ctx, cancel := context.WithCancel(session)
	b := &broadcast{id: id, pictures: stream.NewLatest[[]byte](), cancel: cancel, done: make(chan struct{})}
	go func() {
		defer close(b.done)
		b.run(ctx, session, c, a.Projector, a.PictureTimeout, a.Log)
	}()
	return b
}

// stop returns once the window is gone.
func (b *broadcast) stop() {
	if b != nil {
		b.cancel()
		<-b.done
	}
}

// put takes a new picture.
func (b *broadcast) put(picture []byte) {
	b.heard.Store(time.Now().UnixNano())
	b.pictures.Put(picture)
}

// alive says that the last picture is still right.
func (b *broadcast) alive() { b.heard.Store(time.Now().UnixNano()) }

func (b *broadcast) run(ctx, session context.Context, c frameConn, p Projector, timeout time.Duration, log *slog.Logger) {
	log.Info("öğretmen yayını başladı")
	defer log.Info("öğretmen yayını bitti")
	defer p.Hide()
	showing := false
	var last []byte
	for {
		gctx, cancel := context.WithTimeout(ctx, min(time.Second, timeout/4))
		picture, err := b.pictures.Get(gctx)
		cancel()
		if ctx.Err() != nil {
			return
		}
		if err == nil {
			last = picture
		}
		now := false
		if last != nil && time.Since(time.Unix(0, b.heard.Load())) < timeout {
			now = p.Show(last)
		} else {
			p.Hide() // until the teacher is heard again
		}
		if now != showing {
			showing = now
			c.Send(session, protocol.BroadcastShowing{BroadcastID: b.id, Showing: showing})
		}
	}
}

// early keeps the newest picture that came before its broadcast was started:
// the teacher writes messages and pictures separately, and a still screen
// sends no other picture. Only one is kept, and only the teacher sends them.
type early struct {
	id      uint32
	picture []byte
}

func (e *early) keep(f *protocol.Frame) { e.id, e.picture = f.ID, f.Picture }

// take returns the picture if it belongs to broadcast id, and forgets it.
func (e *early) take(id uint32) []byte {
	p := e.picture
	if e.id != id {
		p = nil
	}
	e.id, e.picture = 0, nil
	return p
}
