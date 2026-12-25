package student

import (
	"context"
	"errors"
	"sync"
	"time"

	"derslik/internal/protocol"
)

var errNotWatchedNow = errors.New("ekran izlenmiyor")

// notice stands between watch and control and the real indicator, and adds
// to their text that the screen is shown to the class. Being shown needs a
// watch: it is the watch's pictures that the teacher passes on.
type notice struct {
	inner Indicator

	mu      sync.Mutex // also keeps Show calls in order
	mode    Mode       // what watch or control asked for; "" when hidden
	present uint32     // the presentation being shown, 0 if none
}

func (n *notice) Show(ctx context.Context, mode Mode) error {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.mode = mode
	return n.inner.Show(ctx, n.text())
}

// text needs mu.
func (n *notice) text() Mode {
	if n.present == 0 {
		return n.mode
	}
	if n.mode == ModeControl {
		return ModePresentControl
	}
	return ModePresent
}

func (n *notice) Visible() bool { return n.inner.Visible() }

// Hide ends the watch, and with it any presentation.
func (n *notice) Hide() {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.mode, n.present = "", 0
	n.inner.Hide()
}

// startPresent returns once the notice says that the screen is shown.
func (n *notice) startPresent(ctx context.Context, id uint32) error {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.mode == "" || !n.inner.Visible() {
		return errNotWatchedNow
	}
	n.present = id
	if err := n.inner.Show(ctx, n.text()); err != nil {
		n.present = 0
		n.inner.Show(ctx, n.text()) // back to the plain notice; the watch checks it
		return err
	}
	return nil
}

// stopPresent reports whether that presentation was on.
func (n *notice) stopPresent(ctx context.Context, id uint32) bool {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.present != id {
		return false
	}
	n.present = 0
	if n.mode != "" {
		n.inner.Show(ctx, n.text())
	}
	return true
}

// present answers the teacher's PresentStart.
func (a *Agent) present(ctx context.Context, c frameConn, n *notice, m protocol.PresentStart) {
	sctx, cancel := context.WithTimeout(ctx, indicatorTimeout)
	err := n.startPresent(sctx, m.PresentID)
	cancel()
	since := time.Now().UnixMilli() // a picture of this millisecond may be older
	if err != nil {
		a.Log.Warn("sınıfa gösterme uyarısı çıkmadı", "hata", err)
	} else {
		a.Log.Info("ekran sınıfa gösteriliyor")
		a.OnPresent(true)
	}
	shown := protocol.PresentShown{PresentID: m.PresentID, OK: err == nil}
	if shown.OK {
		shown.Since = since
	}
	c.Send(ctx, shown)
}

// AskToPresent tells the teacher that the student wants to show its screen,
// or no longer does. It is only a question: the teacher decides.
func (a *Agent) AskToPresent(want bool) {
	select {
	case a.asks <- want:
	default:
	}
}
