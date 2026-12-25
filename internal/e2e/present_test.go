package e2e

import (
	"bytes"
	"image"
	"testing"
	"time"

	"derslik/internal/student"
	"derslik/internal/teacher"
)

func (i *indicator) is(m student.Mode) func() bool {
	return func() bool { i.mu.Lock(); defer i.mu.Unlock(); return i.visible && i.mode == m }
}

func (l *lab) presentLab(t *testing.T) (a, b *pupil) {
	a, b = l.pupil("PC-A"), l.pupil("PC-B")
	l.pair(a)
	l.pair(b)
	l.run(a)
	l.run(b)
	l.status("PC-A", teacher.StatusOnline)
	l.status("PC-B", teacher.StatusOnline)
	l.ok(l.svc.StartLesson())
	l.status("PC-A", teacher.StatusWatching)
	l.status("PC-B", teacher.StatusWatching)
	return a, b
}

// A student asks; the teacher shows that screen to everybody else. The shown
// student is told first, and never gets its own screen back.
func TestPresent(t *testing.T) {
	l := newLab(t)
	a, b := l.presentLab(t)
	late := l.pupil("PC-LATE")
	l.pair(late)

	a.agent.Load().AskToPresent(true)
	eventually(t, "request", func() bool { return l.device("PC-A").WantsToPresent })

	id := l.device("PC-A").ID
	l.ok(l.svc.Present(id))
	eventually(t, "notice", a.ind.is(student.ModePresent))
	l.shows(b, true)
	eventually(t, "pictures", func() bool { return b.wall.count() >= 1 })
	b.wall.mu.Lock()
	cfg, _, err := image.DecodeConfig(bytes.NewReader(b.wall.pictures[len(b.wall.pictures)-1]))
	b.wall.mu.Unlock()
	if err != nil || cfg.Width != 640 || cfg.Height != 360 {
		t.Fatalf("picture %+v, %v", cfg, err)
	}
	st := l.svc.State()
	if st.Broadcast != teacher.BroadcastStudent || st.Presenting != id {
		t.Fatalf("state %s %q", st.Broadcast, st.Presenting)
	}
	if d := l.device("PC-A"); d.WantsToPresent || !d.Presenting {
		t.Fatalf("device %+v", d)
	}
	if a.wall.up() {
		t.Fatal("the shown student got its own screen")
	}

	// The class is locked, the one showing is not.
	l.ok(l.svc.SetLock(teacher.LockInput))
	eventually(t, "class locked", b.bolt.is(teacher.LockInput))
	time.Sleep(200 * time.Millisecond)
	if a.bolt.is(teacher.LockOff)() == false {
		t.Fatal("the shown student was locked")
	}
	l.run(late)
	l.shows(late, true)

	l.ok(l.svc.StopBroadcast())
	l.shows(b, false)
	l.shows(late, false)
	eventually(t, "notice back", a.ind.is(student.ModeWatch))
	eventually(t, "shown student locked after", a.bolt.is(teacher.LockInput))
	l.ok(l.svc.SetLock(teacher.LockOff))

	var started, stopped bool
	for _, e := range l.audit() {
		started = started || e.Event == teacher.EventPresentStarted
		stopped = stopped || e.Event == teacher.EventPresentStopped
	}
	if !started || !stopped {
		t.Fatal("presentation not in the log")
	}
}

// A picture taken before the notice said so never goes to the class, even
// though the teacher already has it.
func TestPresentOnlyLaterPictures(t *testing.T) {
	l := newLab(t)
	a, b := l.presentLab(t)
	wait := make(chan struct{})
	a.ind.mu.Lock()
	a.ind.presentWait = wait
	a.ind.mu.Unlock()
	l.ok(l.svc.Present(l.device("PC-A").ID))
	time.Sleep(300 * time.Millisecond) // the teacher gets pictures of before
	close(wait)
	eventually(t, "pictures", func() bool { return b.wall.count() >= 1 })
	b.wall.mu.Lock()
	defer b.wall.mu.Unlock()
	for _, p := range b.wall.pictures {
		img, _, err := image.Decode(bytes.NewReader(p))
		if err != nil {
			t.Fatal(err)
		}
		if r, _, _, _ := img.At(0, 0).RGBA(); r < 0x8000 {
			t.Fatal("the class saw a picture taken before the notice")
		}
	}
}

// Nothing of a student goes to the class unless its notice says so.
func TestPresentNeedsNotice(t *testing.T) {
	l := newLab(t)
	a, b := l.presentLab(t)
	a.ind.mu.Lock()
	a.ind.failPresent = true
	a.ind.mu.Unlock()
	l.ok(l.svc.Present(l.device("PC-A").ID))
	eventually(t, "given up", func() bool { return l.svc.State().Presenting == "" && l.svc.State().PresentFailed })
	time.Sleep(300 * time.Millisecond)
	if b.wall.count() != 0 || b.wall.up() {
		t.Fatal("the class saw a screen whose owner was not told")
	}
}

// The presentation ends with the shown student's connection, and a student who
// is not watched cannot be shown.
func TestPresentEnds(t *testing.T) {
	l := newLab(t)
	a, b := l.presentLab(t)
	if err := l.svc.Present("nobody"); err == nil {
		t.Fatal("presented nobody")
	}
	l.ok(l.svc.Present(l.device("PC-A").ID))
	l.shows(b, true)
	a.stop()
	l.shows(b, false)
	if st := l.svc.State(); st.Broadcast != teacher.BroadcastOff || st.Presenting != "" {
		t.Fatalf("state %s %q", st.Broadcast, st.Presenting)
	}
	l.ok(l.svc.StopLesson())
	if err := l.svc.Present(l.device("PC-B").ID); err == nil {
		t.Fatal("presented without a lesson")
	}
}

// Stopping before the student's notice is up means the class sees nothing,
// even when the notice comes up later.
func TestPresentStoppedWhileAsking(t *testing.T) {
	l := newLab(t)
	a, b := l.presentLab(t)
	wait := make(chan struct{})
	a.ind.mu.Lock()
	a.ind.presentWait = wait
	a.ind.mu.Unlock()
	l.ok(l.svc.Present(l.device("PC-A").ID))
	eventually(t, "asking", func() bool { return l.svc.State().PresentPending })
	l.ok(l.svc.StopBroadcast())
	close(wait)
	eventually(t, "notice back", a.ind.is(student.ModeWatch))
	time.Sleep(300 * time.Millisecond)
	if st := l.svc.State(); st.Broadcast != teacher.BroadcastOff || st.Presenting != "" || b.wall.up() {
		t.Fatalf("shown after stop: %s %q", st.Broadcast, st.Presenting)
	}
}
