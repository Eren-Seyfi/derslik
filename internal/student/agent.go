package student

import (
	"context"
	"errors"
	"log/slog"
	"net/netip"
	"strings"
	"time"

	"github.com/coder/websocket"

	"derslik/internal/backoff"
	"derslik/internal/capture"
	"derslik/internal/discovery"
	"derslik/internal/identity"
	"derslik/internal/input"
	"derslik/internal/netguard"
	"derslik/internal/protocol"
	"derslik/internal/transport"
)

type Status string

const (
	StatusUnpaired   Status = "unpaired"
	StatusSearching  Status = "searching"
	StatusConnected  Status = "connected"
	StatusWatched    Status = "watched"
	StatusControlled Status = "controlled"
	StatusRejected   Status = "rejected"
	StatusUpdate     Status = "update"
	StatusUpdating   Status = "updating"
)

var (
	errRejected = errors.New("öğretmen bu bilgisayarı tanımıyor")
	errUpdate   = errors.New("sürümler farklı")
	errNotFound = errors.New("öğretmen bulunamadı")
)

const (
	searchTime    = 5 * time.Second // one round of broadcasts
	candidateTime = 3 * time.Second // for one answer to prove itself
)

// Agent keeps the student connected to its teacher.
type Agent struct {
	Store     Store
	Hostname  string
	Policy    netguard.Policy
	Seeker    discovery.Seeker
	Capturer  capture.Capturer
	Indicator Indicator
	Projector Projector
	Keyboard  *input.Keyboard
	Pointer   Pointer
	Locker    Locker
	Inbox     Inbox // where files from the teacher go
	Log       *slog.Logger
	OnStatus  func(Status)
	// OnPresent tells when the screen starts and stops being shown to the class.
	OnPresent func(on bool)
	// Chat is the hand and the messages of the current session.
	Chat *Chat

	// AppVersion is the version told to the teacher; empty is config.Version.
	AppVersion string
	Update     UpdateInbox
	OnUpdate   func(UpdateState)

	// RecheckPairing is how often the pairing file is checked for changes.
	RecheckPairing time.Duration
	// LongWait follows a rejection or a version mismatch.
	LongWait time.Duration
	Wait     func(failures int) time.Duration
	// InputTimeout ends control when the teacher goes silent.
	InputTimeout time.Duration
	// PictureTimeout hides a broadcast that sends nothing.
	PictureTimeout time.Duration

	wake    chan struct{}
	request chan struct{}
	asks    chan bool // to present, see present.go
}

// NewAgent fills in the production settings.
func NewAgent(store Store, hostname string, c capture.Capturer, inj input.Injector, ptr Pointer, ind Indicator, pro Projector, lk Locker, log *slog.Logger) *Agent {
	policy := netguard.Default()
	return &Agent{
		Store: store, Hostname: hostname, Policy: policy, Capturer: c, Indicator: ind, Projector: pro, Log: log,
		Keyboard:       input.NewKeyboard(inj),
		Pointer:        ptr,
		Locker:         lk,
		Seeker:         discovery.Seeker{Port: netguard.UDPPort, Policy: policy},
		OnStatus:       func(Status) {},
		OnPresent:      func(bool) {},
		Chat:           NewChat(),
		OnUpdate:       func(UpdateState) {},
		RecheckPairing: 2 * time.Second,
		LongWait:       5 * time.Minute,
		Wait:           backoff.Reconnect,
		InputTimeout:   inputTimeout,
		PictureTimeout: pictureTimeout,
		wake:           make(chan struct{}, 1),
		request:        make(chan struct{}, 1),
		asks:           make(chan bool, 1),
	}
}

// RequestUpdate asks the teacher to offer its update again.
func (a *Agent) RequestUpdate() {
	select {
	case a.request <- struct{}{}:
	default:
	}
}

// Wake makes a waiting agent connect now. A working connection stays.
func (a *Agent) Wake() {
	select {
	case a.wake <- struct{}{}:
	default:
	}
}

// Run works until ctx ends. A changed pairing file restarts it at once.
func (a *Agent) Run(ctx context.Context) {
	failures := 0
	for ctx.Err() == nil {
		round, cancel := context.WithCancel(ctx)
		go a.cancelOnNewPairing(round, cancel)
		wait := time.NewTimer(a.round(round, &failures))
		select {
		case <-round.Done():
		case <-wait.C:
		case <-a.wake:
		}
		wait.Stop()
		if round.Err() != nil {
			failures = 0
		}
		cancel()
	}
}

func (a *Agent) cancelOnNewPairing(ctx context.Context, cancel func()) {
	start := a.Store.stamp()
	for sleep(ctx, a.RecheckPairing) {
		if a.Store.stamp() != start {
			cancel()
			return
		}
	}
}

// round makes one connection and returns how long to wait before the next.
func (a *Agent) round(ctx context.Context, failures *int) time.Duration {
	rec, err := a.Store.Pairing()
	if err != nil || rec == nil {
		a.logError("eşleşme okunamadı", err)
		a.OnStatus(StatusUnpaired)
		return a.RecheckPairing
	}
	id, err := a.Store.Identity()
	if err != nil {
		a.logError("kimlik okunamadı", err)
		a.OnStatus(StatusUnpaired)
		return a.RecheckPairing
	}
	a.OnStatus(StatusSearching)
	conn, err := a.connect(ctx, id, rec)
	if err == nil {
		*failures = 0
		err = a.session(ctx, conn)
	}
	switch {
	case errors.Is(err, errRejected):
		a.logError("bağlantı durdu", err)
		a.OnStatus(StatusRejected)
		return a.LongWait
	case errors.Is(err, errUpdate):
		a.logError("bağlantı durdu", err)
		a.OnStatus(StatusUpdate)
		return a.LongWait
	}
	if ctx.Err() == nil {
		a.OnStatus(StatusSearching)
	}
	*failures++
	return a.Wait(*failures)
}

func (a *Agent) logError(msg string, err error) {
	if err != nil {
		a.Log.Warn(msg, "hata", err)
	}
}

// connect finds and dials the teacher. Everybody may answer a broadcast, so
// the answers are tried side by side until one proves to be our teacher.
func (a *Agent) connect(ctx context.Context, id *identity.Identity, rec *Record) (*transport.Conn, error) {
	cfg, err := identity.Client(id, rec.Teacher)
	if err != nil {
		return nil, err
	}
	dial := func(ctx context.Context, addr netip.AddrPort) (*transport.Conn, error) {
		cfg, verified := identity.WatchVerified(cfg)
		c, _, err := transport.Dial(ctx, addr, cfg, a.Policy, protocol.FromTeacher)
		if err != nil && verified() && strings.Contains(err.Error(), "remote error: tls:") {
			return nil, errRejected // our teacher refused our certificate
		}
		return c, err
	}
	if rec.Address.IsValid() {
		return dial(ctx, netip.AddrPortFrom(rec.Address, netguard.SessionPort))
	}

	sctx, stop := context.WithTimeout(ctx, searchTime)
	defer stop()
	answers := make(chan netip.AddrPort)
	go a.Seeker.Seek(sctx, discovery.Query{Teacher: rec.Teacher}, time.Second, func(addr netip.AddrPort, _ discovery.Reply) {
		select {
		case answers <- addr:
		case <-sctx.Done():
		}
	})
	type result struct {
		addr netip.AddrPort
		conn *transport.Conn
		err  error
	}
	results := make(chan result)
	last := errNotFound
	var calls dialSet
	for {
		select {
		case <-sctx.Done():
			return nil, last
		case addr := <-answers:
			if !calls.add(addr) {
				continue // a later broadcast brings it back
			}
			go func() {
				dctx, cancel := context.WithTimeout(sctx, candidateTime)
				defer cancel()
				c, err := dial(dctx, addr)
				select {
				case results <- result{addr, c, err}:
				case <-sctx.Done(): // another one was our teacher
					if c != nil {
						c.CloseNow()
					}
				}
			}()
		case r := <-results:
			calls.remove(r.addr)
			if r.err == nil || errors.Is(r.err, errRejected) {
				return r.conn, r.err
			}
			a.Log.Info("bağlanılamadı", "adres", r.addr, "hata", r.err)
			last = r.err
		}
	}
}

// session serves one teacher connection until it ends.
func (a *Agent) session(ctx context.Context, c *transport.Conn) error {
	defer c.CloseNow()
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	hello := protocol.Hello{Protocol: protocol.Version, AppVersion: a.appVersion(), Hostname: a.Hostname, LastUpdate: a.Update.lastOutcome()}
	if err := c.Send(ctx, hello); err != nil {
		return sessionError(err)
	}
	welcome, err := transport.RecvMessage[protocol.Welcome](ctx, c)
	if err != nil {
		return sessionError(err)
	}
	go func() {
		c.KeepAlive(ctx)
		cancel()
	}()

	// One watch at a time: stop waits for the indicator to go away before the
	// next watch may show it again.
	var now *running
	var cast *broadcast
	var first early                      // a picture that came before its broadcast
	shown := &notice{inner: a.Indicator} // watch and control speak through it
	held := &lock{locker: a.Locker, conn: c, log: a.Log}
	files := &receiver{inbox: a.Inbox, conn: c, log: a.Log}
	update := &updater{inbox: a.Update, conn: c, log: a.Log, version: hello.AppVersion,
		busy: func() bool { return held.id != 0 || cast != nil }, notify: a.noteUpdate}
	defer files.stop() // after the deferred cancel below: nothing waits on the network
	defer update.stop()
	update.greet(welcome.AppVersion)
	go a.sendRequests(ctx, c)
	if welcome.Protocol != protocol.Version {
		// A teacher of another protocol may only update us.
		a.OnStatus(StatusUpdate)
		return update.updateOnly(ctx, c)
	}
	a.OnStatus(StatusConnected)
	a.Log.Info("öğretmene bağlanıldı")
	a.Chat.connected()
	defer a.Chat.disconnected()
	defer func() {
		cancel() // a hanging send must not keep keys pressed or a window up
		now.stop()
		cast.stop()
		held.stop()
		a.Locker.AllowTeacher(false) // whatever happened to control
	}()
	for {
		m, f, err := c.Recv(ctx)
		if err != nil {
			return sessionError(err)
		}
		switch f := f.(type) {
		case *protocol.Frame:
			// Pictures of a stopped broadcast may still be on their way, and
			// the first of a new one may come before its start.
			if cast != nil && f.ID == cast.id {
				cast.put(f.Picture)
			} else {
				first.keep(f)
			}
			continue
		case *protocol.Chunk:
			if err := files.chunk(ctx, f); err != nil {
				return err
			}
			continue
		case *protocol.UpdateChunk:
			if err := update.chunk(ctx, f); err != nil {
				return err
			}
			continue
		}
		if a.Chat.take(m) {
			continue
		}
		switch m := m.(type) {
		case protocol.WatchStart:
			now.stop()
			now = a.startWatch(ctx, c, shown, protocol.WatchView(m))
		case protocol.WatchView:
			if now != nil && m.WatchID == now.id {
				now.view.set(m)
			}
		case protocol.WatchStop:
			if now != nil && m.WatchID == now.id {
				now.stop()
				now = nil
			}
		case protocol.ControlStart:
			if now != nil {
				now.control.begin(m.ControlID)
			} else {
				c.Send(ctx, protocol.ControlStopped{ControlID: m.ControlID, Reason: protocol.ReasonIndicator})
			}
		case protocol.ControlStop:
			if now != nil {
				now.control.stop(m.ControlID)
			}
		case protocol.Input:
			if now != nil {
				now.control.apply(m)
			}
		case protocol.BroadcastStart:
			cast.stop()
			cast = a.startBroadcast(ctx, c, m.BroadcastID)
			if p := first.take(m.BroadcastID); p != nil {
				cast.put(p)
			}
		case protocol.BroadcastAlive:
			if cast != nil && m.BroadcastID == cast.id {
				cast.alive()
			}
		case protocol.PresentStart:
			a.present(ctx, c, shown, m)
		case protocol.PresentStop:
			if shown.stopPresent(ctx, m.PresentID) {
				a.OnPresent(false)
			}
		case protocol.Lock:
			held.start(ctx, m)
		case protocol.Unlock:
			held.end(m.LockID)
		case protocol.FilesStart:
			files.start(ctx, m)
		case protocol.FileEntry:
			if err := files.entry(ctx, m); err != nil {
				return err
			}
		case protocol.FilesEnd:
			if err := files.end(ctx, m); err != nil {
				return err
			}
		case protocol.FilesCancel:
			files.cancel(m)
		case protocol.UpdateOffer, protocol.UpdateEnd, protocol.UpdateCancel:
			if err := update.handle(ctx, m); err != nil {
				return err
			}
		case protocol.BroadcastStop:
			if cast != nil && m.BroadcastID == cast.id {
				cast.stop()
				cast = nil
			}
		}
	}
}

// noteUpdate passes the update state on; an update being installed is also
// the agent's status.
func (a *Agent) noteUpdate(s UpdateState) {
	a.OnUpdate(s)
	if s.State == UpdateInstallingState {
		a.OnStatus(StatusUpdating)
	}
}

// sendRequests passes RequestUpdate on to the teacher of this session.
func (a *Agent) sendRequests(ctx context.Context, c frameConn) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-a.request:
			c.Send(ctx, protocol.UpdateRequest{})
		case want := <-a.asks:
			c.Send(ctx, protocol.PresentRequest{Want: want})
		case m := <-a.Chat.out:
			c.Send(ctx, m)
		}
	}
}

// running is the watch the teacher asked for last.
type running struct {
	id      uint32
	view    *view
	control *control
	cancel  context.CancelFunc
	done    chan struct{}
}

func (r *running) stop() {
	if r != nil {
		r.cancel()
		<-r.done
	}
}

func (a *Agent) startWatch(session context.Context, c frameConn, ind Indicator, m protocol.WatchView) *running {
	ctx, cancel := context.WithCancel(session)
	r := &running{id: m.WatchID, view: newView(m), cancel: cancel, done: make(chan struct{})}
	r.control = &control{ctx: ctx, session: session, conn: c, indicator: ind, keyboard: a.Keyboard, pointer: a.Pointer, log: a.Log, timeout: a.InputTimeout,
		onChange: func(active bool) {
			a.Locker.AllowTeacher(active)
			if active {
				a.OnStatus(StatusControlled)
			} else {
				a.OnStatus(StatusWatched)
			}
		}}
	go func() {
		defer close(r.done)
		watch{session, c, a.Capturer, ind, a.Log, m.WatchID, r.view,
			func() { a.OnStatus(StatusWatched); r.control.allow() }, r.control.close}.run(ctx)
		a.OnStatus(StatusConnected)
	}()
	return r
}

func sessionError(err error) error {
	if websocket.CloseStatus(err) == transport.CloseUpdateRequired {
		return errUpdate
	}
	if strings.Contains(err.Error(), "remote error: tls:") {
		return errRejected
	}
	return err
}

// sleep reports false if ctx ended first.
func sleep(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}
