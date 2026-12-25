package input

import "sync/atomic"

// Blocker holds back the keyboard and mouse of the person at the computer. It
// sees each event only to decide whether it passes; nothing about a key is
// kept or logged. Releasing a key or a button always passes, so nothing
// pressed before the lock stays pressed.
type Blocker struct {
	teacher atomic.Bool // the teacher's own input passes
	impl    blockImpl
}

// AllowTeacher lets injected input through: that is how the teacher's remote
// control arrives. While it does, the cover steps aside, or the teacher's
// clicks would land on it.
func (b *Blocker) AllowTeacher(on bool) {
	b.teacher.Store(on)
	b.followTeacher()
}

// Windows message numbers of low-level mouse events that let something go.
const (
	wmLButtonUp = 0x0202
	wmRButtonUp = 0x0205
	wmMButtonUp = 0x0208
	wmXButtonUp = 0x020C
)

// passKey decides one keyboard event.
func (b *Blocker) passKey(up, injected bool) bool {
	return up || (injected && b.teacher.Load())
}

// passMouse decides one mouse event.
func (b *Blocker) passMouse(message uintptr, injected bool) bool {
	switch message {
	case wmLButtonUp, wmRButtonUp, wmMButtonUp, wmXButtonUp:
		return true
	}
	return injected && b.teacher.Load()
}
