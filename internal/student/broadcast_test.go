package student

import (
	"bytes"
	"testing"

	"derslik/internal/protocol"
)

// The teacher writes messages and pictures from two goroutines, so the first
// picture of a broadcast may come before the message that starts it. A still
// screen sends no other, so that picture must not be lost.
func TestPictureBeforeStart(t *testing.T) {
	var e early
	e.keep(&protocol.Frame{ID: 4, Picture: []byte("old")})
	e.keep(&protocol.Frame{ID: 5, Picture: []byte("first")})
	if got := e.take(6); got != nil {
		t.Fatalf("another broadcast got %q", got)
	}
	e.keep(&protocol.Frame{ID: 5, Picture: []byte("first")})
	if got := e.take(5); !bytes.Equal(got, []byte("first")) {
		t.Fatalf("got %q", got)
	}
	if got := e.take(5); got != nil {
		t.Fatalf("taken twice: %q", got)
	}
}
