package input

import (
	"errors"
	"fmt"
	"slices"
	"sync"
	"testing"
	"time"

	"derslik/internal/protocol"
)

// Windows turns an absolute position back into a pixel with p = a*size/65536.
// Pointing into the middle of a pixel must hit exactly that pixel.
func TestAbsoluteHitsThePixel(t *testing.T) {
	for _, size := range []int{768, 1080, 1366, 1920, 2560, 3840, 7680} {
		for p := range size {
			a := Absolute((float64(p) + 0.5) / float64(size))
			if got := int(a) * size / 65536; got != p {
				t.Fatalf("size %d: pixel %d became %d", size, p, got)
			}
		}
		if last := int(Absolute(1)) * size / 65536; last != size-1 || Absolute(0) != 0 {
			t.Fatalf("size %d: edges wrong, last pixel %d", size, last)
		}
	}
	if Absolute(-3) != 0 || Absolute(7) != 65535 {
		t.Fatal("outside positions must stay on the screen")
	}
}

func TestScanCodesAreValidAndUnique(t *testing.T) {
	seen := map[uint16]string{}
	for name, code := range scanCodes {
		if err := (protocol.InputEvent{Kind: protocol.InputKey, Key: code}).Validate(); err != nil {
			t.Errorf("%s: %v", name, err)
		}
		if other := seen[code]; other != "" {
			t.Errorf("%s and %s share a code", name, other)
		}
		seen[code] = name
	}
}

type recorder struct {
	mu      sync.Mutex
	events  []string
	refuses bool
}

func (r *recorder) add(format string, args ...any) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.refuses {
		return errors.New("refused")
	}
	r.events = append(r.events, fmt.Sprintf(format, args...))
	return nil
}
func (r *recorder) take() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := r.events
	r.events = nil
	return out
}
func (r *recorder) setRefuses(b bool)                { r.mu.Lock(); r.refuses = b; r.mu.Unlock() }
func (r *recorder) Move(x, y float64) error          { return r.add("move %g %g", x, y) }
func (r *recorder) Button(b int, down bool) error    { return r.add("button %d %t", b, down) }
func (r *recorder) Wheel(dx, dy int) error           { return r.add("wheel %d %d", dx, dy) }
func (r *recorder) Key(code uint16, down bool) error { return r.add("key %x %t", code, down) }

func key(code uint16, down bool) protocol.InputEvent {
	return protocol.InputEvent{Kind: protocol.InputKey, Key: code, Down: down}
}

func TestReleaseAll(t *testing.T) {
	r := &recorder{}
	k := NewKeyboard(r)
	k.Apply(key(0x1d, true))
	k.Apply(key(0x2e, true))
	k.Apply(key(0x2e, true)) // repeats while held
	k.Apply(key(0x2e, false))
	k.Apply(key(0x38, true))
	k.Apply(protocol.InputEvent{Kind: protocol.InputButton, Button: 2, Down: true})
	k.Apply(key(0x10, false)) // never pressed here
	r.take()
	k.ReleaseAll()
	if got, want := r.take(), []string{"button 2 false", "key 38 false", "key 1d false"}; !slices.Equal(got, want) {
		t.Fatalf("released %v, want %v", got, want)
	}
	k.ReleaseAll()
	if got := r.take(); len(got) != 0 {
		t.Fatalf("released twice: %v", got)
	}
}

func TestReleaseIsRetriedWhenRefused(t *testing.T) {
	r := &recorder{}
	k := NewKeyboard(r)
	k.Apply(key(0x1d, true))
	r.take()
	r.setRefuses(true) // an administrator prompt is open
	k.ReleaseAll()
	time.Sleep(2 * releaseRetry)
	r.setRefuses(false)
	for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		if got := r.take(); slices.Equal(got, []string{"key 1d false"}) {
			return
		}
	}
	t.Fatal("the key stayed down")
}
