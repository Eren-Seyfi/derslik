package e2e

import (
	"bytes"
	"errors"
	"image"
	"image/jpeg"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"derslik/internal/protocol"
	"derslik/internal/teacher"
)

// desk is the teacher's screen. It is still unless the test moves it.
type desk struct {
	captures  atomic.Int64
	uncovered atomic.Int64 // captures while the teacher's window was not hidden
	covered   atomic.Bool
	moving    atomic.Bool
	broken    atomic.Bool
	exposed   atomic.Bool // the teacher's window cannot be hidden
}

func (d *desk) Capture() (*image.RGBA, error) {
	n := d.captures.Add(1)
	if !d.covered.Load() {
		d.uncovered.Add(1)
	}
	if d.broken.Load() {
		return nil, errors.New("locked")
	}
	img := image.NewRGBA(image.Rect(0, 0, 1920, 1080))
	if d.moving.Load() {
		for i := range 4000 {
			img.Pix[i] = byte(int(n)*50 + i)
		}
	}
	return img, nil
}

// wall is the student's broadcast window.
type wall struct {
	mu       sync.Mutex
	visible  bool
	slow     time.Duration
	pictures [][]byte
}

func (w *wall) Show(jpeg []byte) bool {
	w.mu.Lock()
	w.visible = true
	w.pictures = append(w.pictures, jpeg)
	slow := w.slow
	w.mu.Unlock()
	time.Sleep(slow)
	return true
}
func (w *wall) Hide()      { w.mu.Lock(); w.visible = false; w.mu.Unlock() }
func (w *wall) up() bool   { w.mu.Lock(); defer w.mu.Unlock(); return w.visible }
func (w *wall) count() int { w.mu.Lock(); defer w.mu.Unlock(); return len(w.pictures) }

func (l *lab) shows(p *pupil, want bool) {
	l.Helper()
	eventually(l.T, p.name+" broadcast", func() bool { return p.wall.up() == want && l.device(p.name).Showing == want })
}

func TestBroadcast(t *testing.T) {
	l := newLab(t)
	a, b, late := l.pupil("PC-A"), l.pupil("PC-B"), l.pupil("PC-LATE")
	for _, p := range []*pupil{a, b, late} {
		l.pair(p)
	}
	l.run(a)
	l.run(b)
	l.status("PC-A", teacher.StatusOnline)
	l.status("PC-B", teacher.StatusOnline)
	l.screen.moving.Store(true)

	l.ok(l.svc.StartBroadcast())
	l.ok(l.svc.StartBroadcast()) // twice is the same as once
	l.shows(a, true)
	l.shows(b, true)
	eventually(t, "pictures", func() bool { return a.wall.count() >= 5 })
	a.wall.mu.Lock()
	cfg, err := jpeg.DecodeConfig(bytes.NewReader(a.wall.pictures[0]))
	a.wall.mu.Unlock()
	if err != nil || cfg.Width != 1280 || cfg.Height != 720 {
		t.Fatalf("picture %+v, %v", cfg, err)
	}

	// Who connects later sees it too, and so does who comes back.
	l.run(late)
	l.shows(late, true)
	a.stop()
	if a.wall.up() {
		t.Fatal("picture left on a disconnected student")
	}
	l.run(a)
	l.shows(a, true)

	l.ok(l.svc.StopBroadcast())
	for _, p := range []*pupil{a, b, late} {
		l.shows(p, false)
	}
	if st := l.svc.State(); st.Broadcast != teacher.BroadcastOff {
		t.Fatalf("broadcast %s", st.Broadcast)
	}
	eventually(t, "end", func() bool { return l.onAir.Load() == 2 })
	n := l.screen.captures.Load()
	time.Sleep(300 * time.Millisecond)
	if l.screen.captures.Load() != n {
		t.Fatal("captured after the end")
	}

	// A quick restart must not lose the cover of the teacher's window.
	for range 3 {
		l.ok(l.svc.StartBroadcast())
		l.ok(l.svc.StopBroadcast())
	}
	l.ok(l.svc.StartBroadcast())
	l.shows(a, true)
	l.ok(l.svc.StopBroadcast())
	if u := l.screen.uncovered.Load(); u != 0 {
		t.Fatalf("%d captures with the teacher's window in them", u)
	}

	if a.ind.shown+b.ind.shown != 0 || l.frames.Load() != 0 {
		t.Fatal("a broadcast started watching")
	}
	count := map[string]int{}
	for _, e := range l.audit() {
		count[e.Event]++
	}
	if count["broadcast_started"] != 5 || count["broadcast_stopped"] != 5 {
		t.Fatalf("audit: %v", count)
	}
}

// A still screen costs about one picture a second, and is not hidden for it.
func TestStillScreenIsSentRarely(t *testing.T) {
	l := newLab(t)
	p := l.pupil("PC-A")
	l.pair(p)
	l.run(p)
	l.status("PC-A", teacher.StatusOnline)
	l.ok(l.svc.StartBroadcast())
	l.shows(p, true)
	n := p.wall.count()
	time.Sleep(3 * time.Second)
	if got := p.wall.count() - n; got < 2 || got > 4 {
		t.Fatalf("%d pictures in 3 seconds", got)
	}
	if !p.wall.up() {
		t.Fatal("hidden while the broadcast runs")
	}

	// If the teacher's window would be in the picture, nothing is sent.
	l.screen.exposed.Store(true)
	time.Sleep(200 * time.Millisecond) // the last picture may be on its way
	n = p.wall.count()
	l.shows(p, false)
	if p.wall.count() != n {
		t.Fatal("picture sent while the teacher's window was exposed")
	}
	l.screen.exposed.Store(false)
	l.shows(p, true)

	// No pictures: the student gets the screen back until they return.
	l.screen.broken.Store(true)
	l.shows(p, false)
	eventually(t, "broadcast failed", func() bool { return l.svc.State().Broadcast == teacher.BroadcastFailed })
	l.screen.broken.Store(false)
	l.shows(p, true)
	eventually(t, "broadcast on", func() bool { return l.svc.State().Broadcast == teacher.BroadcastOn })
}

// One student draws slowly and one never reads its connection. The others
// still get every picture, and the slow one skips to the newest.
func TestSlowStudentsSkipPictures(t *testing.T) {
	l := newLab(t)
	good, slow, stuck := l.pupil("PC-GOOD"), l.pupil("PC-SLOW"), l.pupil("PC-STUCK")
	for _, p := range []*pupil{good, slow, stuck} {
		l.pair(p)
	}
	slow.wall.slow = 700 * time.Millisecond
	id, err := stuck.store.Identity()
	l.ok(err)
	c, err := l.dial(id)
	l.ok(err)
	defer c.CloseNow()
	l.ok(c.Send(t.Context(), protocol.Hello{Protocol: protocol.Version, Hostname: "PC-STUCK"}))
	l.run(good)
	l.run(slow)
	l.status("PC-GOOD", teacher.StatusOnline)
	l.status("PC-SLOW", teacher.StatusOnline)
	l.status("PC-STUCK", teacher.StatusOnline)
	l.screen.moving.Store(true)

	l.ok(l.svc.StartBroadcast())
	l.shows(good, true)
	l.shows(slow, true)
	n, m, from := good.wall.count(), slow.wall.count(), l.screen.captures.Load()
	time.Sleep(3 * time.Second)
	made := int(l.screen.captures.Load() - from)
	if got := good.wall.count() - n; got < made*3/4 {
		t.Fatalf("good student got %d of %d pictures", got, made)
	}
	if got := slow.wall.count() - m; got > 6 {
		t.Fatalf("slow student got %d pictures", got)
	}

	// Everybody got the same bytes, and the slow one is not behind.
	good.wall.mu.Lock()
	seen := map[string]int{}
	for i, p := range good.wall.pictures {
		seen[string(p)] = i
	}
	last := len(good.wall.pictures) - 1
	good.wall.mu.Unlock()
	slow.wall.mu.Lock()
	newest, ok := seen[string(slow.wall.pictures[len(slow.wall.pictures)-1])]
	slow.wall.mu.Unlock()
	if !ok || last-newest > 12 {
		t.Fatalf("slow student shows picture %d of %d (same bytes: %v)", newest, last, ok)
	}
	l.ok(l.svc.StopBroadcast())
	l.shows(slow, false)
}

// Being watched during a broadcast still needs the notice, and the end of the
// lesson ends both.
func TestBroadcastDuringLesson(t *testing.T) {
	l := newLab(t)
	p := l.pupil("PC-A")
	l.pair(p)
	l.run(p)
	l.status("PC-A", teacher.StatusOnline)
	l.ok(l.svc.StartBroadcast())
	l.ok(l.svc.StartLesson())
	l.status("PC-A", teacher.StatusWatching)
	l.shows(p, true)
	if !p.ind.Visible() || p.cam.uncovered.Load() != 0 {
		t.Fatal("watched without a notice")
	}
	l.ok(l.svc.StopLesson())
	l.shows(p, false)
	eventually(t, "notice gone", func() bool { return !p.ind.Visible() })
	if st := l.svc.State(); st.Broadcast != teacher.BroadcastOff {
		t.Fatalf("broadcast %s", st.Broadcast)
	}
}

func TestBroadcastNeedsPassword(t *testing.T) {
	svc, err := teacher.NewService(teacher.ServerConfig{Dir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	if svc.StartBroadcast() == nil || svc.StopBroadcast() == nil {
		t.Fatal("broadcast without a password")
	}
}
