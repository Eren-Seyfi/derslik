package e2e

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"

	"derslik/internal/teacher"
)

// bolt is the student's lock: what it shows, and whether the teacher's own
// input may pass.
type bolt struct {
	mu      sync.Mutex
	locked  bool
	screen  bool
	teacher bool
	fails   bool
}

func (b *bolt) Lock(_ context.Context, screen bool) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.fails {
		return errors.New("kilit penceresi açılmadı")
	}
	b.locked, b.screen = true, screen
	return nil
}

func (b *bolt) Unlock()              { b.mu.Lock(); b.locked, b.screen = false, false; b.mu.Unlock() }
func (b *bolt) AllowTeacher(on bool) { b.mu.Lock(); b.teacher = on; b.mu.Unlock() }

// is reports whether the student shows the given lock: none, "input" or "screen".
func (b *bolt) is(want teacher.Lock) func() bool {
	return func() bool {
		b.mu.Lock()
		defer b.mu.Unlock()
		switch want {
		case teacher.LockScreen:
			return b.locked && b.screen
		case teacher.LockInput:
			return b.locked && !b.screen
		}
		return !b.locked
	}
}

func (l *lab) lock(name string, want teacher.DeviceLock) {
	l.Helper()
	eventually(l.T, name+" lock "+string(want), func() bool { return l.device(name).Lock == want })
}

func TestLock(t *testing.T) {
	l := newLab(t)
	a, b := l.pupil("PC-A"), l.pupil("PC-B")
	for _, p := range []*pupil{a, b} {
		l.pair(p)
		l.run(p)
		l.status(p.name, teacher.StatusOnline)
	}

	l.ok(l.svc.SetLock(teacher.LockScreen))
	for _, p := range []*pupil{a, b} {
		eventually(t, p.name+" screen locked", p.bolt.is(teacher.LockScreen))
		l.lock(p.name, teacher.DeviceLocked)
	}
	if l.svc.State().Lock != teacher.LockScreen {
		t.Fatal("teacher does not show the lock")
	}

	// A broadcast must stay visible: covered screens turn into locked input.
	l.ok(l.svc.StartBroadcast())
	eventually(t, "input lock during broadcast", a.bolt.is(teacher.LockInput))
	l.ok(l.svc.StopBroadcast())
	eventually(t, "screen lock after broadcast", a.bolt.is(teacher.LockScreen))
	l.lock("PC-A", teacher.DeviceLocked)

	// Somebody who comes later is locked too; one whose notice fails says so.
	c := l.pupil("PC-C")
	c.bolt.fails = true
	l.pair(c)
	l.run(c)
	l.lock("PC-C", teacher.DeviceLockFailed)

	l.ok(l.svc.SetLock(teacher.LockInput))
	eventually(t, "input lock", b.bolt.is(teacher.LockInput))

	// A student whose connection ends is never left locked.
	b.stop()
	eventually(t, "unlocked without teacher", b.bolt.is(teacher.LockOff))

	l.ok(l.svc.SetLock(teacher.LockOff))
	eventually(t, "unlocked", a.bolt.is(teacher.LockOff))
	l.lock("PC-A", teacher.DeviceUnlocked)
	if l.svc.State().Lock != teacher.LockOff {
		t.Fatal("teacher still shows a lock")
	}
	if l.svc.SetLock("everything") == nil {
		t.Fatal("unknown lock accepted")
	}

	var events []string
	for _, e := range l.audit() {
		events = append(events, e.Event)
	}
	if slices.Index(events, teacher.EventLockStarted) < 0 || slices.Index(events, teacher.EventLockStopped) < 0 {
		t.Fatalf("lock not logged: %v", events)
	}
}

// The teacher's remote control passes a lock, the student's own input not.
func TestControlPassesLock(t *testing.T) {
	l, p := controlled(t)
	l.ok(l.svc.SetLock(teacher.LockInput))
	eventually(t, "locked", p.bolt.is(teacher.LockInput))
	eventually(t, "teacher allowed", func() bool { p.bolt.mu.Lock(); defer p.bolt.mu.Unlock(); return p.bolt.teacher })
	l.ok(l.svc.StopControl())
	eventually(t, "teacher no longer allowed", func() bool { p.bolt.mu.Lock(); defer p.bolt.mu.Unlock(); return !p.bolt.teacher })
	if !p.bolt.is(teacher.LockInput)() {
		t.Fatal("ending control ended the lock")
	}
}

// Ending the lesson lets everything go.
func TestLessonEndUnlocks(t *testing.T) {
	l := newLab(t)
	p := l.pupil("PC-A")
	l.pair(p)
	l.run(p)
	l.status("PC-A", teacher.StatusOnline)
	l.ok(l.svc.StartLesson())
	l.ok(l.svc.SetLock(teacher.LockScreen))
	eventually(t, "locked", p.bolt.is(teacher.LockScreen))
	l.ok(l.svc.StopLesson())
	eventually(t, "unlocked", p.bolt.is(teacher.LockOff))
}

// However control ends, the teacher's input loses its pass: otherwise any
// program on the student computer could fake input through a later lock.
func TestControlEndRevokesPass(t *testing.T) {
	for name, end := range map[string]func(*lab, *pupil){
		"connection lost": func(l *lab, p *pupil) { p.stop() },
		"lesson stopped":  func(l *lab, p *pupil) { l.ok(l.svc.StopLesson()) },
		"back to grid":    func(l *lab, p *pupil) { l.ok(l.svc.Shrink()) },
		"teacher closed":  func(l *lab, p *pupil) { l.svc.Close() },
		"teacher silent":  func(l *lab, p *pupil) { l.control(teacher.ControlFailed) },
		"indicator gone":  func(l *lab, p *pupil) { p.ind.setFails(true) },
	} {
		t.Run(name, func(t *testing.T) {
			l, p := controlled(t)
			allowed := func() bool { p.bolt.mu.Lock(); defer p.bolt.mu.Unlock(); return p.bolt.teacher }
			eventually(t, "teacher allowed", allowed)
			end(l, p)
			eventually(t, "teacher no longer allowed", func() bool { return !allowed() })
		})
	}
}
