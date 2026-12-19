package e2e

import (
	"bytes"
	"fmt"
	"image/jpeg"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"derslik/internal/student"
	"derslik/internal/teacher"
)

// hands records injected input, and any that came without the right notice.
type hands struct {
	ind       *indicator
	mu        sync.Mutex
	events    []string
	uncovered int
	red       bool // the cursor
}

func (h *hands) Mark(on bool) { h.mu.Lock(); h.red = on; h.mu.Unlock() }
func (h *hands) isRed() bool  { h.mu.Lock(); defer h.mu.Unlock(); return h.red }

func (h *hands) add(format string, args ...any) error {
	h.ind.mu.Lock()
	ok := h.ind.visible && h.ind.mode == student.ModeControl
	h.ind.mu.Unlock()
	h.mu.Lock()
	defer h.mu.Unlock()
	e := fmt.Sprintf(format, args...)
	if !ok && !strings.HasSuffix(e, "up") { // letting go is always allowed
		h.uncovered++
	}
	h.events = append(h.events, e)
	return nil
}

func upDown(down bool) string {
	if down {
		return "down"
	}
	return "up"
}

func (h *hands) Move(x, y float64) error          { return h.add("move %g %g", x, y) }
func (h *hands) Button(b int, down bool) error    { return h.add("button %d %s", b, upDown(down)) }
func (h *hands) Wheel(dx, dy int) error           { return h.add("wheel %d %d", dx, dy) }
func (h *hands) Key(code uint16, down bool) error { return h.add("key %x %s", code, upDown(down)) }

func (h *hands) has(want ...string) func() bool {
	return func() bool { h.mu.Lock(); defer h.mu.Unlock(); return slices.Equal(h.events, want) }
}

func (l *lab) control(want teacher.Control) {
	l.Helper()
	eventually(l.T, "control "+string(want), func() bool { return l.svc.State().Control == want })
}

// controlled returns a lab with one student whose mouse and keyboard are taken.
func controlled(t *testing.T) (*lab, *pupil) {
	l := newLab(t)
	p := l.pupil("PC-A")
	l.pair(p)
	l.run(p)
	l.status("PC-A", teacher.StatusOnline)
	l.ok(l.svc.StartLesson())
	l.status("PC-A", teacher.StatusWatching)
	if l.svc.StartControl() == nil {
		t.Fatal("control without enlarging")
	}
	l.ok(l.svc.Enlarge(l.device("PC-A").ID))
	if l.svc.SendInput(nil) == nil {
		t.Fatal("input accepted before control")
	}
	l.ok(l.svc.StartControl())
	l.control(teacher.ControlOn)
	eventually(t, "red cursor", p.hands.isRed)
	return l, p
}

var ctrlDown = teacher.InputEvent{Kind: "key", Code: "ControlLeft", Down: true}

func TestEnlarge(t *testing.T) {
	l := newLab(t)
	a, b := l.pupil("PC-A"), l.pupil("PC-B")
	for _, p := range []*pupil{a, b} {
		l.pair(p)
		l.run(p)
		l.status(p.name, teacher.StatusOnline)
	}
	idA, idB := l.device("PC-A").ID, l.device("PC-B").ID
	if l.svc.Enlarge(idA) == nil {
		t.Fatal("enlarged without a lesson")
	}
	l.ok(l.svc.StartLesson())
	l.status("PC-A", teacher.StatusWatching)
	l.status("PC-B", teacher.StatusWatching)
	width := func(id string) int {
		cfg, _ := jpeg.DecodeConfig(bytes.NewReader(l.picture(id).Body.Bytes()))
		return cfg.Width
	}

	l.ok(l.svc.Enlarge(idA))
	eventually(t, "full size", func() bool { return width(idA) == 640 })
	before, start := l.device("PC-A").Seq, time.Now()
	time.Sleep(2 * time.Second)
	if fps := float64(l.device("PC-A").Seq-before) / time.Since(start).Seconds(); fps < 10 || fps > 17 {
		t.Fatalf("%.1f pictures per second", fps)
	}
	if width(idB) != 320 {
		t.Fatal("the other student must stay small")
	}
	l.ok(l.svc.Enlarge(idB))
	eventually(t, "switched", func() bool { return width(idB) == 640 && width(idA) == 320 })
	l.ok(l.svc.Shrink())
	eventually(t, "grid again", func() bool { return width(idB) == 320 })

	// Changing size neither restarts the watch nor lets the notice blink.
	if a.ind.shown != 1 || b.ind.shown != 1 {
		t.Fatalf("indicator shown %d and %d times", a.ind.shown, b.ind.shown)
	}

	// After a break the student comes back enlarged.
	l.ok(l.svc.Enlarge(idA))
	a.stop()
	l.status("PC-A", teacher.StatusOffline)
	l.run(a)
	eventually(t, "enlarged after reconnect", func() bool { return width(idA) == 640 })
	l.ok(l.svc.StopLesson())
	if st := l.svc.State(); st.Enlarged != "" || l.device("PC-A").Status != teacher.StatusOnline {
		t.Fatalf("after the lesson: %+v", st)
	}
}

func TestControl(t *testing.T) {
	l, p := controlled(t)
	if p.status.Load() != student.StatusControlled {
		t.Fatalf("student status %v", p.status.Load())
	}
	l.ok(l.svc.SendInput([]teacher.InputEvent{
		{Kind: "move", X: 0.25, Y: 0.5}, {Kind: "button", Button: 2, Down: true}, {Kind: "button", Button: 2},
		{Kind: "wheel", DY: -120}, ctrlDown, {Kind: "key", Code: "MediaPlayPause", Down: true}, {Kind: "key", Code: "ArrowUp", Down: true},
	}))
	want := []string{"move 0.25 0.5", "button 2 down", "button 2 up", "wheel 0 -120", "key 1d down", "key e048 down"}
	eventually(t, "input", p.hands.has(want...))
	if l.svc.SendInput([]teacher.InputEvent{{Kind: "move", X: 2}}) == nil {
		t.Fatal("accepted a position outside the screen")
	}

	l.ok(l.svc.StopControl())
	want = append(want, "key e048 up", "key 1d up")
	eventually(t, "keys released", p.hands.has(want...))
	eventually(t, "watched again", func() bool { return p.status.Load() == student.StatusWatched })
	if l.svc.SendInput([]teacher.InputEvent{ctrlDown}) == nil {
		t.Fatal("input accepted after control")
	}
	l.status("PC-A", teacher.StatusWatching) // the watch itself goes on
	if p.hands.uncovered != 0 {
		t.Fatalf("%d inputs without the right notice", p.hands.uncovered)
	}

	var events []string
	for _, e := range l.audit() {
		if strings.HasPrefix(e.Event, "control") {
			events = append(events, e.Event+" "+e.Name+" "+e.Reason)
		}
	}
	if !slices.Equal(events, []string{"control_started PC-A ", "control_stopped PC-A requested"}) {
		t.Fatalf("audit: %q", events)
	}
}

// However control ends, nothing may stay pressed.
func TestKeysAreReleased(t *testing.T) {
	for name, end := range map[string]func(*lab, *pupil){
		"connection lost": func(l *lab, p *pupil) { p.stop() },
		"lesson stopped":  func(l *lab, p *pupil) { l.ok(l.svc.StopLesson()) },
		"back to grid":    func(l *lab, p *pupil) { l.ok(l.svc.Shrink()) },
		"device removed":  func(l *lab, p *pupil) { l.ok(l.svc.RemoveDevice(l.device("PC-A").ID)) },
		"teacher closed":  func(l *lab, p *pupil) { l.svc.Close() },
		"teacher silent":  func(l *lab, p *pupil) { l.control(teacher.ControlFailed) },
		"indicator gone":  func(l *lab, p *pupil) { p.ind.setFails(true) },
	} {
		t.Run(name, func(t *testing.T) {
			l, p := controlled(t)
			l.ok(l.svc.SendInput([]teacher.InputEvent{ctrlDown}))
			eventually(t, "key down", p.hands.has("key 1d down"))
			end(l, p)
			eventually(t, "key up", p.hands.has("key 1d down", "key 1d up"))
			eventually(t, "own cursor back", func() bool { return !p.hands.isRed() })
			if p.hands.uncovered != 0 {
				t.Fatal("input without the right notice")
			}
		})
	}
}

func TestNoIndicatorNoControl(t *testing.T) {
	l := newLab(t)
	p := l.pupil("PC-A")
	l.pair(p)
	l.run(p)
	l.ok(l.svc.StartLesson())
	l.status("PC-A", teacher.StatusWatching)
	l.ok(l.svc.Enlarge(l.device("PC-A").ID))
	p.ind.setFails(true)
	l.svc.StartControl() // may already be refused: the watch ends too
	time.Sleep(500 * time.Millisecond)
	if l.svc.State().Control == teacher.ControlOn || !p.hands.has()() {
		t.Fatal("controlled without an indicator")
	}
}

// Regular signs of life keep control going without any input.
func TestPingsKeepControl(t *testing.T) {
	l, p := controlled(t)
	l.ok(l.svc.SendInput([]teacher.InputEvent{ctrlDown}))
	for range 6 {
		time.Sleep(500 * time.Millisecond)
		l.ok(l.svc.SendInput(nil))
	}
	if !p.hands.has("key 1d down")() || l.svc.State().Control != teacher.ControlOn {
		t.Fatal("control ended although the teacher was there")
	}
}
