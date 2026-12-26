// Package e2e runs both roles against each other over real sockets.
package e2e

import (
	"bytes"
	"cmp"
	"context"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"image"
	"image/jpeg"
	"log/slog"
	"math/rand/v2"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"derslik/internal/discovery"
	"derslik/internal/identity"
	"derslik/internal/netguard"
	"derslik/internal/protocol"
	"derslik/internal/student"
	"derslik/internal/teacher"
	"derslik/internal/transport"
)

const password = "öğretmen-parolası"

var policy = netguard.Policy{AllowLoopback: true}

// freePort stays below the range the system uses for outgoing connections, so
// that none of those can take the port before the test does.
func freePort(t *testing.T) int {
	for range 100 {
		port := 20000 + rand.IntN(10000)
		at := net.JoinHostPort("127.0.0.1", itoa(port))
		tcp, err := net.Listen("tcp4", at)
		if err != nil {
			continue
		}
		udp, err := net.ListenPacket("udp4", at)
		tcp.Close()
		if err != nil {
			continue
		}
		udp.Close()
		return port
	}
	t.Fatal("no free port")
	return 0
}

func eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(15 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		if ok() {
			return
		}
	}
	t.Fatalf("zaman aşımı: %s", what)
}

type lab struct {
	*testing.T
	dir          string
	svc          *teacher.Service
	net          student.Network
	session      int
	udp          int
	pairing      int
	file         string // what PickFile returns
	frames       atomic.Int64
	hostile      []netip.Addr
	screen       *desk
	filesTimeout time.Duration // zero: the program's own
	chatGap      time.Duration // zero: the program's own
	user         string        // the Windows user's own folder; empty: l.dir/kullanici
	devPassword  string        // set in a development build
	onAir        atomic.Int64  // calls of OnBroadcast
	releaseKey   ed25519.PublicKey
	updateFile   string // what PickUpdate returns
}

func newLab(t *testing.T, set ...func(*lab)) *lab {
	l := &lab{T: t, dir: t.TempDir(), session: freePort(t), udp: freePort(t), pairing: freePort(t), screen: &desk{}}
	for _, f := range set {
		f(l)
	}
	l.net = student.Network{Policy: policy, Seeker: discovery.Seeker{Port: uint16(l.udp), Policy: policy,
		Targets: func() []netip.Addr { return []netip.Addr{netip.MustParseAddr("127.0.0.1")} }}}
	l.open()
	if st := l.svc.State(); st.Phase != teacher.PhaseSetup {
		t.Fatalf("first phase %s", st.Phase)
	}
	l.ok(l.svc.SetPassword(password))
	return l
}

// reopen starts the teacher program on the same network with other files.
func (l *lab) reopen(dir string) *lab {
	n := &lab{T: l.T, dir: dir, session: l.session, udp: l.udp, pairing: l.pairing, net: l.net, screen: &desk{}}
	n.open()
	return n
}

func (l *lab) open() {
	var err error
	l.svc, err = teacher.NewService(teacher.ServerConfig{Dir: l.dir, Hostname: "OGRETMEN", Host: "127.0.0.1",
		Ports: teacher.Ports{UDP: l.udp, Session: l.session, Pairing: l.pairing}, Policy: policy, Log: slog.New(slog.DiscardHandler),
		OnChange: func() {}, OnFrame: func(string, uint32) { l.frames.Add(1) },
		Screen: l.screen, OnBroadcast: func(on bool) { l.screen.covered.Store(on); l.onAir.Add(1) },
		Covered:  func() bool { return l.screen.covered.Load() && !l.screen.exposed.Load() },
		PickFile: func(bool, string) (string, error) { return l.file, nil }, FilesTimeout: l.filesTimeout, ChatGap: l.chatGap,
		RememberDir: cmp.Or(l.user, filepath.Join(l.dir, "kullanici")), DevPassword: l.devPassword,
		ReleaseKey: l.releaseKey, PickUpdate: func() (string, error) { return l.updateFile, nil }})
	l.ok(err)
	l.Cleanup(l.svc.Close)
}

func (l *lab) ok(err error) {
	l.Helper()
	if err != nil {
		l.Fatal(err)
	}
}

func (l *lab) device(name string) teacher.DeviceView {
	for _, d := range l.svc.State().Devices {
		if d.Hostname == name {
			return d
		}
	}
	return teacher.DeviceView{}
}

func (l *lab) status(name string, want teacher.Status) {
	l.Helper()
	eventually(l.T, name+" "+string(want), func() bool { return l.device(name).Status == want })
}

// indicator is a notice the test can break. It also records every capture
// made while it was not visible.
type indicator struct {
	mu             sync.Mutex
	visible, fails bool
	failPresent    bool          // only the notice of being shown to the class fails
	presentWait    chan struct{} // holds that notice back until closed
	shown          int
	mode           student.Mode
}

func (i *indicator) Show(_ context.Context, m student.Mode) error {
	i.mu.Lock()
	wait := i.presentWait
	i.mu.Unlock()
	if wait != nil && (m == student.ModePresent || m == student.ModePresentControl) {
		<-wait
	}
	i.mu.Lock()
	defer i.mu.Unlock()
	if i.failPresent && (m == student.ModePresent || m == student.ModePresentControl) {
		return errors.New("gösterge zamanında görünmedi")
	}
	i.visible = !i.fails
	i.mode = m
	i.shown++
	return nil
}
func (i *indicator) Visible() bool { i.mu.Lock(); defer i.mu.Unlock(); return i.visible }
func (i *indicator) Hide()         { i.mu.Lock(); i.visible = false; i.mu.Unlock() }
func (i *indicator) setFails(b bool) {
	i.mu.Lock()
	i.fails = b
	i.visible = i.visible && !b
	i.mu.Unlock()
}

type camera struct {
	ind       *indicator
	uncovered atomic.Int64 // captures without an indicator
}

func (c *camera) Capture() (*image.RGBA, error) {
	if !c.ind.Visible() {
		c.uncovered.Add(1)
	}
	img := image.NewRGBA(image.Rect(0, 0, 640, 360))
	if c.ind.is(student.ModePresent)() { // what the class may see is white
		for i := range img.Pix {
			img.Pix[i] = 0xff
		}
	}
	return img, nil
}

type pupil struct {
	name   string
	store  student.Store
	ind    *indicator
	cam    *camera
	hands  *hands
	wall   *wall
	bolt   *bolt
	inbox  string
	post   *post
	status atomic.Value
	stop   context.CancelFunc
	agent  atomic.Pointer[student.Agent]

	version  string // empty: config.Version
	update   student.UpdateInbox
	onUpdate func(student.UpdateState)
}

func (l *lab) pupil(name string) *pupil {
	p := &pupil{name: name, store: student.Store{Dir: filepath.Join(l.T.TempDir(), "student")}, ind: &indicator{}, wall: &wall{}, bolt: &bolt{}, inbox: filepath.Join(l.T.TempDir(), "Sınıf"), post: &post{}}
	p.cam = &camera{ind: p.ind}
	p.hands = &hands{ind: p.ind}
	p.status.Store(student.Status(""))
	return p
}

// pairMode is the pairing window of a computer where setup has run.
func (l *lab) pairMode(p *pupil, onAsked func()) *student.PairMode {
	l.Helper()
	l.ok(p.store.Prepare())
	_, err := p.store.CreateIdentity()
	l.ok(err)
	pm := student.NewPairMode(p.store, p.name, l.net, slog.New(slog.DiscardHandler), p.store.SavePairing, onAsked)
	pm.SetOpen(true)
	return pm
}

// pair connects the pupil the way people do: the teacher asks, the person at
// the student computer approves, and nothing else.
func (l *lab) pair(p *pupil) {
	l.Helper()
	pm := l.pairMode(p, func() {})
	pm.OnPaired = func() {
		if a := p.agent.Load(); a != nil {
			a.Wake()
		}
	}
	ctx, cancel := context.WithCancel(l.Context())
	defer cancel()
	go pm.Run(ctx)
	l.ok(l.svc.OpenAdding())
	eventually(l.T, p.name+" listed", func() bool { return l.nearby(p.name).ID != "" })
	l.ok(l.svc.Connect(l.nearby(p.name).ID))
	l.approve(pm)
	eventually(l.T, p.name+" added", func() bool { return l.nearby(p.name).State == teacher.AskAdded })
	// The student finishes a moment after the teacher.
	eventually(l.T, p.name+" pair screen", func() bool { s := pm.State(); return s.PairedName == "OGRETMEN" && s.Request == "" && !s.Linking })
}

// approve presses the button once the question is on screen.
func (l *lab) approve(pm *student.PairMode) {
	l.Helper()
	eventually(l.T, "question", func() bool { return pm.State().Request == "OGRETMEN" })
	pm.Approve(pm.State().RequestID)
}

func (l *lab) run(p *pupil) {
	a := student.NewAgent(p.store, p.name, p.cam, p.hands, p.hands, p.ind, p.wall, p.bolt, slog.New(slog.DiscardHandler))
	a.Policy, a.Seeker = policy, l.net.Seeker
	a.Inbox = student.Inbox{Dir: p.inbox, Notice: p.post, Free: p.post.free}
	a.OnStatus = func(s student.Status) { p.status.Store(s) }
	a.AppVersion, a.Update = p.version, p.update
	if p.onUpdate != nil {
		a.OnUpdate = p.onUpdate
	}
	a.Wait = func(int) time.Duration { return 50 * time.Millisecond }
	a.RecheckPairing = 100 * time.Millisecond
	a.InputTimeout = 1500 * time.Millisecond
	a.PictureTimeout = 1500 * time.Millisecond
	p.agent.Store(a)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { a.Run(ctx); close(done) }()
	p.stop = func() { cancel(); <-done }
	l.Cleanup(func() { p.stop() })
}

func (l *lab) picture(id string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	l.svc.FrameHandler(http.NotFoundHandler()).ServeHTTP(w, httptest.NewRequest("GET", teacher.FramesPath+id, nil))
	return w
}

func (l *lab) audit() []teacher.AuditEntry {
	data, err := os.ReadFile(filepath.Join(l.dir, "logs", "audit.jsonl"))
	l.ok(err)
	var out []teacher.AuditEntry
	for line := range strings.Lines(string(data)) {
		var e teacher.AuditEntry
		l.ok(json.Unmarshal([]byte(line), &e))
		out = append(out, e)
	}
	return out
}

func TestLesson(t *testing.T) {
	l := newLab(t)
	a, b := l.pupil("PC-A"), l.pupil("PC-B")
	l.pair(a)
	l.pair(b)
	l.run(a)
	l.run(b)
	l.status("PC-A", teacher.StatusOnline)
	l.status("PC-B", teacher.StatusOnline)

	// Being connected is not being watched.
	time.Sleep(300 * time.Millisecond)
	if l.frames.Load() != 0 || a.ind.shown != 0 {
		t.Fatal("watched before the lesson started")
	}
	if w := l.picture(l.device("PC-A").ID); w.Code != http.StatusNotFound {
		t.Fatalf("picture before the lesson: %d", w.Code)
	}

	l.ok(l.svc.StartLesson())
	for _, p := range []*pupil{a, b} {
		l.status(p.name, teacher.StatusWatching)
		eventually(t, "picture of "+p.name, func() bool { return l.device(p.name).Seq > 0 })
		if !p.ind.Visible() || p.status.Load() != student.StatusWatched {
			t.Fatalf("%s is watched without an indicator", p.name)
		}
		w := l.picture(l.device(p.name).ID)
		cfg, err := jpeg.DecodeConfig(bytes.NewReader(w.Body.Bytes()))
		if err != nil || cfg.Width != 320 || cfg.Height != 180 || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("picture %+v, %v", cfg, err)
		}
	}

	l.svc.StopLesson()
	for _, p := range []*pupil{a, b} {
		l.status(p.name, teacher.StatusOnline)
		eventually(t, "indicator gone", func() bool { return !p.ind.Visible() })
		if l.picture(l.device(p.name).ID).Code != http.StatusNotFound {
			t.Fatal("picture kept after the lesson")
		}
		if n := p.cam.uncovered.Load(); n != 0 {
			t.Fatalf("%d captures without indicator", n)
		}
	}
	after := l.frames.Load()
	time.Sleep(1200 * time.Millisecond)
	if l.frames.Load() != after {
		t.Fatal("pictures after the lesson")
	}

	count := map[string]int{}
	for _, e := range l.audit() {
		count[e.Event]++
	}
	if count["paired"] != 2 || count["watch_started"] != 2 || count["watch_stopped"] != 2 || count["lesson_started"] != 1 || count["lesson_stopped"] != 1 {
		t.Fatalf("audit: %v", count)
	}
}

func TestNoIndicatorNoPicture(t *testing.T) {
	l := newLab(t)
	p := l.pupil("PC-A")
	p.ind.setFails(true)
	l.pair(p)
	l.run(p)
	l.status("PC-A", teacher.StatusOnline)
	l.ok(l.svc.StartLesson())
	l.status("PC-A", teacher.StatusProblem)
	if l.frames.Load() != 0 || p.cam.uncovered.Load() != 0 {
		t.Fatal("screen captured without an indicator")
	}

	// It also has to stop when the indicator disappears halfway.
	p.ind.setFails(false)
	l.status("PC-A", teacher.StatusWatching) // the teacher asks again
	eventually(t, "picture", func() bool { return l.device("PC-A").Seq > 0 })
	p.ind.setFails(true)
	l.status("PC-A", teacher.StatusProblem)
	if p.cam.uncovered.Load() != 0 {
		t.Fatal("captured after the indicator disappeared")
	}
}

func TestLateArrivalAndReconnect(t *testing.T) {
	l := newLab(t)
	p := l.pupil("PC-A")
	l.pair(p)
	l.ok(l.svc.StartLesson())
	l.run(p)
	l.status("PC-A", teacher.StatusWatching)
	p.stop()
	l.status("PC-A", teacher.StatusOffline)
	if p.ind.Visible() {
		t.Fatal("indicator left behind")
	}
	l.run(p)
	l.status("PC-A", teacher.StatusWatching)
}

func TestRemovedStudentIsRejected(t *testing.T) {
	l := newLab(t)
	p := l.pupil("PC-A")
	l.pair(p)
	l.run(p)
	l.status("PC-A", teacher.StatusOnline)
	l.ok(l.svc.StartLesson())
	l.status("PC-A", teacher.StatusWatching)
	l.ok(l.svc.RemoveDevice(l.device("PC-A").ID))
	eventually(t, "rejection", func() bool { return p.status.Load() == student.StatusRejected })
	if p.ind.Visible() || len(l.svc.State().Devices) != 0 {
		t.Fatal("still watched after removal")
	}
	// A new approval brings it back without a restart, despite the long wait.
	l.pair(p)
	l.status("PC-A", teacher.StatusWatching)
}

func TestNamesAndOrderSurviveRestart(t *testing.T) {
	l := newLab(t)
	a, b := l.pupil("PC-A"), l.pupil("PC-B")
	l.pair(a)
	l.pair(b)
	idA, idB := l.device("PC-A").ID, l.device("PC-B").ID
	l.ok(l.svc.RenameDevice(idA, "  Pencere kenarı "))
	l.ok(l.svc.ReorderDevices([]string{idB, idA}))
	for _, bad := range [][]string{{idA}, {idA, idA}, {idA, "x"}} {
		if l.svc.ReorderDevices(bad) == nil {
			t.Errorf("accepted order %v", bad)
		}
	}
	if l.svc.RenameDevice(idA, " ") == nil || l.svc.RenameDevice(idA, "a\nb") == nil {
		t.Error("accepted a bad name")
	}
	l.svc.Close()

	svc, err := teacher.NewService(teacher.ServerConfig{Dir: l.dir, Host: "127.0.0.1", Policy: policy,
		Log: slog.New(slog.DiscardHandler), OnChange: func() {}, OnFrame: func(string, uint32) {}})
	l.ok(err)
	if st := svc.State(); st.Phase != teacher.PhaseLocked || len(st.Devices) != 0 {
		t.Fatalf("restart must ask for the password: %+v", st)
	}
	if svc.StartLesson() == nil || svc.OpenAdding() == nil {
		t.Fatal("usable without a password")
	}
	if svc.Unlock("yanlış-parola") == nil {
		t.Fatal("wrong password accepted")
	}
	if err := svc.Unlock(password); err == nil || !strings.Contains(err.Error(), "saniye") {
		t.Fatalf("no wait after a wrong password: %v", err)
	}
	time.Sleep(1100 * time.Millisecond)
	l.ok(svc.Unlock(password))
	defer svc.Close()
	ds := svc.State().Devices
	if len(ds) != 2 || ds[0].ID != idB || ds[1].Name != "Pencere kenarı" {
		t.Fatalf("after restart: %+v", ds)
	}
}

func (l *lab) teacher() identity.Fingerprint {
	var vault struct{ Certificate []byte }
	data, err := os.ReadFile(filepath.Join(l.dir, "identity.json"))
	l.ok(err)
	l.ok(json.Unmarshal(data, &vault))
	return sha(vault.Certificate)
}

func (l *lab) pairPort() netip.AddrPort {
	return netip.AddrPortFrom(netip.MustParseAddr("127.0.0.1"), uint16(l.pairing))
}

func (l *lab) dial(id *identity.Identity) (*transport.Conn, error) {
	cfg, err := identity.Client(id, l.teacher())
	l.ok(err)
	c, _, err := transport.Dial(l.Context(), netip.MustParseAddrPort(net.JoinHostPort("127.0.0.1", itoa(l.session))), cfg, policy, protocol.FromTeacher)
	return c, err
}

func TestUnpairedClientCannotOpenSession(t *testing.T) {
	l := newLab(t)
	id, err := identity.Generate()
	l.ok(err)
	if c, err := l.dial(id); err == nil {
		c.CloseNow()
		t.Fatal("unpaired client connected")
	}
}

func TestOutdatedStudent(t *testing.T) {
	l := newLab(t)
	p := l.pupil("PC-A")
	l.pair(p)
	id, err := p.store.Identity()
	l.ok(err)
	c, err := l.dial(id)
	l.ok(err)
	defer c.CloseNow()
	l.ok(c.Send(t.Context(), protocol.Hello{Protocol: protocol.Version + 1, Hostname: "PC-A"}))
	if _, _, err := c.Recv(t.Context()); err == nil {
		t.Fatal("outdated student was welcomed")
	}
	l.status("PC-A", teacher.StatusUpdate)
}

// A student that never reads must not delay the others.
func TestStuckStudentDoesNotBlockOthers(t *testing.T) {
	l := newLab(t)
	stuck, good := l.pupil("PC-STUCK"), l.pupil("PC-GOOD")
	l.pair(stuck)
	l.pair(good)
	id, err := stuck.store.Identity()
	l.ok(err)
	c, err := l.dial(id)
	l.ok(err)
	defer c.CloseNow()
	l.ok(c.Send(t.Context(), protocol.Hello{Protocol: protocol.Version, Hostname: "PC-STUCK"}))
	l.run(good)
	l.status("PC-GOOD", teacher.StatusOnline)
	l.ok(l.svc.StartLesson())
	l.status("PC-GOOD", teacher.StatusWatching)
	eventually(t, "pictures", func() bool { return l.device("PC-GOOD").Seq >= 2 })
	if s := l.device("PC-STUCK").Status; s != teacher.StatusStarting {
		t.Fatalf("stuck student is %s", s)
	}
}

// Roles stay separate.
func TestPackageBoundaries(t *testing.T) {
	out, err := exec.Command("go", "list", "-f", `{{.ImportPath}}:{{join .Imports " "}}`, "derslik/...").Output()
	if err != nil {
		t.Skip("go tool yok:", err)
	}
	for line := range strings.Lines(string(out)) {
		pkg, imports, _ := strings.Cut(strings.TrimSpace(line), ":")
		for imp := range strings.FieldsSeq(imports) {
			switch {
			case pkg == "derslik/internal/student" && imp == "derslik/internal/teacher",
				pkg == "derslik/internal/teacher" && imp == "derslik/internal/student":
				t.Errorf("%s imports %s", pkg, imp)
			}
		}
	}
}
