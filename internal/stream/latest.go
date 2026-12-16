// Package stream holds the newest value for a slow consumer.
package stream

import (
	"context"
	"sync"
)

// Latest is a one-slot queue: Put replaces a value nobody has taken yet, so a
// slow receiver skips frames instead of falling behind.
type Latest[T any] struct {
	mu    sync.Mutex
	value T
	ready chan struct{}
}

func NewLatest[T any]() *Latest[T] { return &Latest[T]{ready: make(chan struct{}, 1)} }

// Put never blocks. It reports whether an unread value was dropped.
func (l *Latest[T]) Put(v T) (dropped bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.value = v
	select {
	case l.ready <- struct{}{}:
		return false
	default:
		return true
	}
}

// Get waits for a value that has not been read yet.
func (l *Latest[T]) Get(ctx context.Context) (T, error) {
	var zero T
	select {
	case <-ctx.Done():
		return zero, ctx.Err()
	case <-l.ready:
		l.mu.Lock()
		defer l.mu.Unlock()
		// A Put between the receive above and this lock signalled again for
		// the value we are about to return; take that signal with it.
		select {
		case <-l.ready:
		default:
		}
		v := l.value
		l.value = zero
		return v, nil
	}
}
