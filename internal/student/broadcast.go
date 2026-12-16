package student

import (
	"context"
	"log/slog"
	"time"

	"derslik/internal/protocol"
	"derslik/internal/stream"
)

// pictureTimeout frees the student's screen when the teacher's pictures stop
// coming. They come at least once a second, even from a still screen.
const pictureTimeout = 10 * time.Second

// Projector shows the teacher's screen over everything else.
type Projector interface {
	// Show puts the picture up and reports whether the student can see it yet.
	// A window that is just opening may need a few pictures.
	Show(jpeg []byte) (visible bool)
	Hide()
}

// broadcast is one showing of the teacher's screen. It has its own goroutine,
// so a slow window only skips pictures and never delays the connection.
type broadcast struct {
	id       uint32
	pictures *stream.Latest[[]byte]
	cancel   context.CancelFunc
	done     chan struct{}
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

func (b *broadcast) run(ctx, session context.Context, c frameConn, p Projector, timeout time.Duration, log *slog.Logger) {
	log.Info("öğretmen yayını başladı")
	defer log.Info("öğretmen yayını bitti")
	defer p.Hide()
	showing := false
	for {
		gctx, cancel := context.WithTimeout(ctx, timeout)
		jpeg, err := b.pictures.Get(gctx)
		cancel()
		if ctx.Err() != nil {
			return
		}
		now := err == nil && p.Show(jpeg)
		if err != nil {
			p.Hide() // until pictures return
		}
		if now != showing {
			showing = now
			c.Send(session, protocol.BroadcastShowing{BroadcastID: b.id, Showing: showing})
		}
	}
}
