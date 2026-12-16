// Package input injects mouse and keyboard events on the student computer.
package input

import (
	"slices"
	"sync"
	"time"

	"derslik/internal/protocol"
)

// Injector is the operating system's way to create input. Positions are 0..1 of
// the primary screen, so DPI scaling and different resolutions do not matter to
// the sender.
type Injector interface {
	Move(x, y float64) error
	Button(button int, down bool) error
	Wheel(dx, dy int) error
	// Key takes the scan code of a physical key; the student's own keyboard
	// layout decides which letter that is.
	Key(code uint16, down bool) error
}

// Absolute turns a 0..1 position into the 0..65535 range Windows spreads over
// the primary screen.
func Absolute(ratio float64) int32 {
	return int32(min(max(ratio, 0), 1) * 65535)
}

// held is a key or a mouse button that is down.
type held struct {
	mouse bool
	code  uint16
}

// releaseRetry covers the moments in which Windows refuses input, such as an
// administrator prompt.
const (
	releaseRetry    = 250 * time.Millisecond
	releaseAttempts = 40
)

// Keyboard remembers what it pressed, so that everything can be let go when
// control ends in the middle of a click or a shortcut.
type Keyboard struct {
	inj Injector

	mu       sync.Mutex
	down     []held
	retrying bool
}

func NewKeyboard(inj Injector) *Keyboard { return &Keyboard{inj: inj} }

// Apply injects one validated event.
func (k *Keyboard) Apply(e protocol.InputEvent) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	switch e.Kind {
	case protocol.InputMove:
		return k.inj.Move(e.X, e.Y)
	case protocol.InputWheel:
		return k.inj.Wheel(e.DX, e.DY)
	case protocol.InputButton:
		return k.press(held{true, uint16(e.Button)}, e.Down)
	case protocol.InputKey:
		return k.press(held{false, e.Key}, e.Down)
	case protocol.InputRelease:
		k.release()
	}
	return nil
}

func (k *Keyboard) press(h held, down bool) error {
	i := slices.Index(k.down, h)
	if !down && i < 0 {
		return nil // never pressed by us: the student may be holding it
	}
	// Remember a press even if it seems to fail; releasing once too often is
	// harmless, a stuck key is not.
	if down && i < 0 {
		k.down = append(k.down, h)
	}
	if err := k.send(h, down); err != nil {
		return err
	}
	if !down {
		k.down = slices.Delete(k.down, i, i+1)
	}
	return nil
}

func (k *Keyboard) send(h held, down bool) error {
	if h.mouse {
		return k.inj.Button(int(h.code), down)
	}
	return k.inj.Key(h.code, down)
}

// ReleaseAll lets go of everything still held down, last pressed first. What
// Windows refuses now is tried again in the background.
func (k *Keyboard) ReleaseAll() {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.release()
}

func (k *Keyboard) release() {
	if k.releaseOnce() || k.retrying {
		return
	}
	k.retrying = true
	go func() {
		for range releaseAttempts {
			time.Sleep(releaseRetry)
			k.mu.Lock()
			done := k.releaseOnce()
			k.mu.Unlock()
			if done {
				break
			}
		}
		k.mu.Lock()
		k.retrying = false
		k.mu.Unlock()
	}()
}

func (k *Keyboard) releaseOnce() bool {
	var left []held
	for _, h := range slices.Backward(k.down) {
		if k.send(h, false) != nil {
			left = append(left, h)
		}
	}
	slices.Reverse(left)
	k.down = left
	return len(left) == 0
}
