package student

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"derslik/internal/input"
	"derslik/internal/protocol"
)

// inputTimeout ends control when the teacher goes silent. The teacher's window
// sends something every second, so this notices a dead network or a frozen
// window long before the connection itself is given up.
const inputTimeout = 5 * time.Second

// Pointer makes the mouse cursor red while the teacher moves it.
type Pointer interface{ Mark(on bool) }

// control lets the teacher use mouse and keyboard. It belongs to one watch and
// never outlives it. Like capture, it needs the indicator on screen, and the
// indicator has to say "controlled", not just "watched".
type control struct {
	ctx       context.Context // of the watch
	session   context.Context // for sending, see watch
	conn      frameConn
	indicator Indicator
	keyboard  *input.Keyboard
	pointer   Pointer
	log       *slog.Logger
	onChange  func(active bool)
	timeout   time.Duration

	mu      sync.Mutex
	open    bool   // the watch is running
	id      uint32 // zero while the teacher is not in control
	last    time.Time
	timer   *time.Timer
	refused bool // logged once per control
}

// allow is called when the watch has started.
func (c *control) allow() {
	c.mu.Lock()
	c.open = true
	c.mu.Unlock()
}

// begin answers a ControlStart.
func (c *control) begin(id uint32) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.id != 0 {
		c.end(protocol.ReasonRequested)
	}
	if !c.open || c.show(ModeControl) != nil || !c.indicator.Visible() {
		c.log.Warn("kontrol başlatılmadı, gösterge hazır değil")
		if c.open {
			c.show(ModeWatch)
		}
		c.conn.Send(c.session, protocol.ControlStopped{ControlID: id, Reason: protocol.ReasonIndicator})
		return
	}
	if c.conn.Send(c.session, protocol.ControlStarted{ControlID: id}) != nil {
		return
	}
	c.id, c.last, c.refused = id, time.Now(), false
	c.timer = time.AfterFunc(c.timeout, func() { c.expire(id) })
	c.pointer.Mark(true)
	c.log.Info("kontrol başladı")
	c.onChange(true)
}

func (c *control) show(m Mode) error {
	ctx, cancel := context.WithTimeout(c.ctx, indicatorTimeout)
	defer cancel()
	return c.indicator.Show(ctx, m)
}

// apply injects events. Those of an older control are dropped.
func (c *control) apply(m protocol.Input) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.id == 0 || m.ControlID != c.id {
		return
	}
	if !c.indicator.Visible() {
		c.end(protocol.ReasonIndicator)
		return
	}
	c.last = time.Now()
	for _, e := range m.Events {
		// Windows refuses input while an administrator prompt is open. Which
		// event it was is nobody's business, so it is not logged.
		if err := c.keyboard.Apply(e); err != nil && !c.refused {
			c.refused = true
			c.log.Warn("girdi uygulanamadı", "hata", err)
		}
	}
}

func (c *control) expire(id uint32) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.id != id {
		return
	}
	if left := c.timeout - time.Since(c.last); left > 0 {
		c.timer = time.AfterFunc(left, func() { c.expire(id) })
		return
	}
	c.end(protocol.ReasonTimeout)
}

// stop answers a ControlStop.
func (c *control) stop(id uint32) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.id != 0 && c.id == id {
		c.end(protocol.ReasonRequested)
	}
}

// end needs mu. Keys are released before anything that could block.
func (c *control) end(reason string) {
	id := c.release()
	c.conn.Send(c.session, protocol.ControlStopped{ControlID: id, Reason: reason})
	c.show(ModeWatch)
	c.onChange(false)
}

func (c *control) release() (id uint32) {
	id, c.id = c.id, 0
	c.timer.Stop()
	c.keyboard.ReleaseAll()
	c.pointer.Mark(false)
	c.log.Info("kontrol bitti")
	return id
}

// close runs when the watch is over, while the indicator is still up. The
// teacher learns it from WatchStopped.
func (c *control) close() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.open = false
	if c.id != 0 {
		c.release()
		c.onChange(false) // the teacher's input loses its pass through a lock
	}
}
