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
