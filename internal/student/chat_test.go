package student

import (
	"sync"
	"testing"
	"time"

	"derslik/internal/protocol"
)

// Ending a session must never wait for a message that another reader took.
func TestChatDisconnectNeverHangs(t *testing.T) {
	for range 200 {
		c := NewChat()
		c.connected()
		c.take(protocol.ChatSettings{Class: true})
		for range 4 {
			c.Send(protocol.ChatToClass, "x")
		}
		var wg sync.WaitGroup
		wg.Go(func() { // the session's writer, still running
			for range 4 {
				select {
				case <-c.out:
				case <-time.After(time.Millisecond):
				}
			}
		})
		done := make(chan struct{})
		go func() { c.disconnected(); close(done) }()
		select {
		case <-done:
		case <-time.After(2 * time.Second):
			t.Fatal("disconnected hung")
		}
		wg.Wait()
		if c.State().Connected {
			t.Fatal("still connected")
		}
	}
}
