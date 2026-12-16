package stream

import (
	"context"
	"testing"
	"time"
)

func TestSlowReaderGetsOnlyNewest(t *testing.T) {
	l := NewLatest[int]()
	for i := 1; i <= 100; i++ {
		l.Put(i)
	}
	if v, err := l.Get(t.Context()); err != nil || v != 100 {
		t.Fatalf("got %d, %v; want 100", v, err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
	defer cancel()
	if v, err := l.Get(ctx); err == nil {
		t.Fatalf("stale value %d returned twice", v)
	}
}

func TestSlowReaderDoesNotBlockOthers(t *testing.T) {
	slow, fast := NewLatest[int](), NewLatest[int]()
	for i := 1; i <= 50; i++ {
		slow.Put(i) // never read
		fast.Put(i)
		if v, err := fast.Get(t.Context()); err != nil || v != i {
			t.Fatalf("fast reader got %d, %v; want %d", v, err, i)
		}
	}
}

func TestConcurrentOrder(t *testing.T) {
	l := NewLatest[int]()
	const n = 10000
	go func() {
		for i := 1; i <= n; i++ {
			l.Put(i)
		}
	}()
	for last := 0; last < n; {
		v, err := l.Get(t.Context())
		if err != nil || v <= last {
			t.Fatalf("got %d after %d (%v)", v, last, err)
		}
		last = v
	}
}
