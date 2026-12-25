package input

import (
	"testing"
	"time"
)

// The hooks go in and out again, and a second Start or Stop changes nothing.
func TestBlockerStartStop(t *testing.T) {
	var b Blocker
	for range 2 {
		if err := b.Start(); err != nil {
			t.Fatal(err)
		}
		if err := b.Start(); err != nil {
			t.Fatal(err)
		}
		done := make(chan struct{})
		go func() { b.Stop(); b.Stop(); close(done) }()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Fatal("Stop hangs")
		}
	}
	var other Blocker
	if err := b.Start(); err != nil {
		t.Fatal(err)
	}
	defer b.Stop()
	if other.Start() == nil {
		other.Stop()
		t.Fatal("two blockers at once")
	}
}

var isWindowVisible = user32.NewProc("IsWindowVisible")

// coverVisible waits a moment for the cover to reach want, since it is shown
// and hidden on its own thread.
func coverVisible(b *Blocker, want bool) bool {
	for range 100 {
		b.impl.mu.Lock()
		h := b.impl.cover
		b.impl.mu.Unlock()
		v, _, _ := isWindowVisible.Call(h)
		if (h != 0 && v != 0) == want {
			return true
		}
		time.Sleep(20 * time.Millisecond)
	}
	return false
}

// The cover catches what the hooks cannot see, such as touchpad scrolling,
// and steps aside while the teacher is in control so the teacher's clicks
// reach the windows behind it.
func TestCoverStepsAsideForTeacher(t *testing.T) {
	var b Blocker
	if err := b.Start(); err != nil {
		t.Fatal(err)
	}
	if !coverVisible(&b, true) {
		t.Fatal("cover not shown while locked")
	}
	b.AllowTeacher(true)
	if !coverVisible(&b, false) {
		t.Fatal("cover still shown while the teacher is in control")
	}
	b.AllowTeacher(false)
	if !coverVisible(&b, true) {
		t.Fatal("cover not back after control")
	}
	b.Stop()
	if b.impl.cover != 0 {
		t.Fatal("cover left after Stop")
	}

	// A lock that starts during control starts with the cover aside.
	b.AllowTeacher(true)
	if err := b.Start(); err != nil {
		t.Fatal(err)
	}
	defer b.Stop()
	if !coverVisible(&b, false) {
		t.Fatal("cover shown over the teacher's control")
	}
	b.AllowTeacher(false)
}
