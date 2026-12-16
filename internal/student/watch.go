package student

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"derslik/internal/capture"
	"derslik/internal/protocol"
	"derslik/internal/stream"
)

// Indicator is the notice the student sees while being watched.
type Indicator interface {
	// Show returns once the notice is really on screen.
	Show(ctx context.Context) error
	// Visible is asked before every single frame.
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
	maxCaptureFailures = 5
)

var errIndicatorGone = errors.New("gösterge görünmüyor")

// watch is one run of screen capture. The indicator is a precondition, not a
// side effect: without it no frame is made or sent.
type watch struct {
	conn      frameConn
	capturer  capture.Capturer
	indicator Indicator
	log       *slog.Logger
	req       protocol.WatchStart
	onStart   func()
}

// run blocks until ctx ends or the watch cannot continue. The indicator is
// hidden only after the last frame has left.
func (w watch) run(ctx context.Context) {
	defer w.indicator.Hide()
	reason := w.stream(ctx)
	if ctx.Err() != nil {
		reason = protocol.ReasonRequested
	}
	w.log.Info("izleme bitti", "neden", reason)
	// ctx may be over while the connection still works.
	sctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Second)
	defer cancel()
	w.conn.Send(sctx, protocol.WatchStopped{WatchID: w.req.WatchID, Reason: reason})
}

func (w watch) stream(ctx context.Context) (reason string) {
	sctx, cancelShow := context.WithTimeout(ctx, indicatorTimeout)
	err := w.indicator.Show(sctx)
	cancelShow()
	if err != nil || !w.indicator.Visible() {
		w.log.Warn("gösterge açılamadı", "hata", err)
		return protocol.ReasonIndicator
	}
	if w.conn.Send(ctx, protocol.WatchStarted{WatchID: w.req.WatchID}) != nil {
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
	tick := time.NewTicker(time.Second / time.Duration(w.req.FPS))
	defer tick.Stop()
	for {
		if !w.indicator.Visible() {
			return errIndicatorGone
		}
		data, err := w.frame(&enc, seq+1)
		if err != nil { // locked screen, UAC prompt
			if failures++; failures >= maxCaptureFailures {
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
		}
	}
}

func (w watch) frame(enc *capture.Encoder, seq uint32) ([]byte, error) {
	now := time.Now()
	img, err := w.capturer.Capture()
	if err != nil {
		return nil, err
	}
	jpg, width, height, err := enc.Encode(img, w.req.MaxWidth, w.req.MaxHeight)
	if err != nil {
		return nil, err
	}
	return protocol.EncodeFrame(protocol.Frame{WatchID: w.req.WatchID, Seq: seq, Captured: now, Width: width, Height: height, JPEG: jpg})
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
		if err := w.conn.SendFrame(ctx, b); err != nil {
			return err
		}
	}
}
