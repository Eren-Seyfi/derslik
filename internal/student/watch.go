package student

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	"derslik/internal/capture"
	"derslik/internal/protocol"
	"derslik/internal/stream"
)

// Mode is what the indicator tells the student.
type Mode string

const (
	ModeWatch   Mode = "watch"
	ModeControl Mode = "control"
	// The same two while the screen is shown to the class, see present.go.
	ModePresent        Mode = "present"
	ModePresentControl Mode = "present_control"
)

// Indicator is the notice the student sees while being watched or controlled.
type Indicator interface {
	// Show returns once the notice for this mode is really on screen. Changing
	// the mode of a visible notice must not hide it in between.
	Show(ctx context.Context, mode Mode) error
	// Visible is asked before every single frame and every input.
	Visible() bool
	Hide()
}

// frameConn is the part of transport.Conn a watch needs.
type frameConn interface {
	Send(context.Context, protocol.Message) error
	SendFrame(context.Context, []byte) error
}

const (
	indicatorTimeout   = 3 * time.Second
	maxCaptureFailures = 5 // seconds
)

var errIndicatorGone = errors.New("gösterge görünmüyor")

// watch is one run of screen capture. The indicator is a precondition, not a
// side effect: without it no frame is made or sent.
type watch struct {
	// session outlives the watch. Frames are sent under it, because giving up
	// in the middle of a message would cost the whole connection.
	session   context.Context
	conn      frameConn
	capturer  capture.Capturer
	indicator Indicator
	log       *slog.Logger
	id        uint32
	view      *view
	onStart   func()
	onEnd     func() // before the indicator goes away
}

// view is the wanted size and rate, which may change during a watch.
type view struct {
	mu      sync.Mutex
	want    protocol.WatchView
	changed chan struct{}
}

func newView(m protocol.WatchView) *view { return &view{want: m, changed: make(chan struct{}, 1)} }

func (v *view) set(m protocol.WatchView) {
	v.mu.Lock()
	v.want = m
	v.mu.Unlock()
	select {
	case v.changed <- struct{}{}:
	default:
	}
}

func (v *view) get() protocol.WatchView {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.want
}

// run blocks until ctx ends or the watch cannot continue. The indicator is
// hidden only after the last frame has left.
func (w watch) run(ctx context.Context) {
	defer w.indicator.Hide()
	reason := w.stream(ctx)
	w.onEnd()
	if ctx.Err() != nil {
		reason = protocol.ReasonRequested
	}
	w.log.Info("izleme bitti", "neden", reason)
	// ctx may be over while the connection still works.
	sctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Second)
	defer cancel()
	w.conn.Send(sctx, protocol.WatchStopped{WatchID: w.id, Reason: reason})
}

func (w watch) stream(ctx context.Context) (reason string) {
	sctx, cancelShow := context.WithTimeout(ctx, indicatorTimeout)
	err := w.indicator.Show(sctx, ModeWatch)
	cancelShow()
	if err != nil || !w.indicator.Visible() {
		w.log.Warn("gösterge açılamadı", "hata", err)
		return protocol.ReasonIndicator
	}
	if w.conn.Send(ctx, protocol.WatchStarted{WatchID: w.id}) != nil {
		return protocol.ReasonRequested
	}
	w.onStart()
	w.log.Info("izleme başladı")

	ctx, cancel := context.WithCancelCause(ctx)
	frames := stream.NewLatest[[]byte]()
	sent := make(chan struct{})
	go func() {
		defer close(sent)
		cancel(w.send(ctx, frames))
	}()
	err = w.capture(ctx, frames)
	cancel(err)
	<-sent
	switch cause := context.Cause(ctx); {
	case errors.Is(cause, errIndicatorGone):
		return protocol.ReasonIndicator
	case errors.Is(cause, context.Canceled):
		return protocol.ReasonRequested
	default:
		w.log.Warn("görüntü gönderilemiyor", "hata", cause)
		return protocol.ReasonCapture
	}
}

// capture produces frames at the requested rate, independent of the network.
func (w watch) capture(ctx context.Context, out *stream.Latest[[]byte]) error {
	var enc capture.Encoder
	var seq uint32
	failures := 0
	want := w.view.get()
	tick := time.NewTicker(interval(want))
	defer tick.Stop()
	for {
		if !w.indicator.Visible() {
			return errIndicatorGone
		}
		data, err := w.frame(&enc, want, seq+1)
		if err != nil { // locked screen, UAC prompt
			if failures++; failures >= maxCaptureFailures*want.FPS {
				return err
			}
		} else {
			seq++
			failures = 0
			out.Put(data)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-tick.C:
		case <-w.view.changed: // answer at once, then keep the new pace
			want = w.view.get()
			tick.Reset(interval(want))
		}
	}
}

func interval(v protocol.WatchView) time.Duration { return time.Second / time.Duration(v.FPS) }

func (w watch) frame(enc *capture.Encoder, want protocol.WatchView, seq uint32) ([]byte, error) {
	now := time.Now()
	img, err := w.capturer.Capture()
	if err != nil {
		return nil, err
	}
	quality := capture.QualityFull
	if want.FPS == 1 {
		quality = capture.QualityGrid
	}
	jpg, width, height, err := enc.Encode(img, want.MaxWidth, want.MaxHeight, quality)
	if err != nil {
		return nil, err
	}
	// A very large and busy screen can outgrow a message; half the size is
	// better than no picture.
	if len(jpg) > protocol.MaxFrame-protocol.HeaderSize {
		if jpg, width, height, err = enc.Encode(img, width/2, height/2, quality); err != nil {
			return nil, err
		}
	}
	return protocol.EncodeFrame(protocol.FromStudent, protocol.Frame{ID: w.id, Seq: seq, Captured: now, Width: width, Height: height, Picture: jpg})
}

func (w watch) send(ctx context.Context, frames *stream.Latest[[]byte]) error {
	for {
		b, err := frames.Get(ctx)
		if err != nil {
			return err
		}
		if !w.indicator.Visible() {
			return errIndicatorGone
		}
		if err := w.conn.SendFrame(w.session, b); err != nil {
			return err
		}
	}
}
