package student

import (
	"context"
	"errors"
	"io/fs"
	"log/slog"
	"net/netip"
	"strings"
	"sync"
	"time"

	"derslik/internal/discovery"
	"derslik/internal/identity"
	"derslik/internal/netguard"
	"derslik/internal/protocol"
	"derslik/internal/transport"
)

const (
	requestFor = 4 * time.Second // teachers repeat their request every second
	// After "no", or no answer at all, nobody may ask for a while. The pause
	// doubles each time, so that made-up requests cannot keep interrupting.
	firstQuiet  = 30 * time.Second
	maxQuiet    = 16 * time.Minute
	popEvery    = 30 * time.Second // the window comes up by itself at most this often
	linkTries   = 3
	answerTime  = 5 * time.Second // for one message of the teacher
	failedShown = 8 * time.Second
)

// PairState is what the pairing window shows.
type PairState struct {
	Hostname   string `json:"hostname"`
	Problem    string `json:"problem"`    // pairing is impossible, and why
	NoIdentity bool   `json:"noIdentity"` // setup left the identity to us

	RequestID    string `json:"requestId"`
	Request      string `json:"request"`      // name of a teacher asking right now
	RequestFrom  string `json:"requestFrom"`  // its IP address
	RequestPrint string `json:"requestPrint"` // its fingerprint, for people to compare

	Linking     bool   `json:"linking"` // approved, not finished
	Failed      bool   `json:"failed"`
	Address     string `json:"address"`
	CurrentName string `json:"currentName"` // teacher paired before
	// SameTeacher: the request comes from the teacher this computer has.
	SameTeacher bool `json:"sameTeacher"`
	// ChangeNeedsAdmin: replacing the current teacher asks Windows for an
	// administrator. Not in the portable version.
	ChangeNeedsAdmin bool   `json:"changeNeedsAdmin"`
	PairedName       string `json:"pairedName"` // teacher paired just now
}

// Network says how teachers are reached.
type Network struct {
	Policy netguard.Policy
	Seeker discovery.Seeker
}

func DefaultNetwork() Network {
	p := netguard.Default()
	return Network{p, discovery.Seeker{Port: netguard.UDPPort, Policy: p}}
}

// request is a teacher's wish to be connected. All of it comes from UDP. Only
// the fingerprint matters later: the connection works with nobody else.
type request struct {
	id      string
	name    string
	teacher identity.Fingerprint
	addr    netip.AddrPort
	at      time.Time
	answer  discovery.Answer
}

// PairMode makes this computer known to teachers and asks the person at the
// screen before one may connect. It runs without administrator rights.
type PairMode struct {
	// Prepare creates the missing identity of a computer that was copied from
	// a disk image. Needs an administrator.
	Prepare func() error
	// OnPaired runs after a teacher was stored or confirmed.
	OnPaired func()
	// Portable stores any teacher without an administrator.
	Portable bool

	store    Store
	hostname string
	net      Network
	log      *slog.Logger
	save     func(Record) error
	onAsked  func()

	mu       sync.Mutex
	id       *identity.Identity
	problem  string
	noID     bool
	open     bool // the window is on screen
	address  netip.Addr
	current  string
	paired   string
	teacher  identity.Fingerprint // of current, or of paired once it is set
	failedAt time.Time
	next     context.CancelFunc // starts the next round early

	request   request
	revoke    context.CancelFunc // ends the running link, nil while there is none
	saving    bool
	ignored   int // requests turned down in a row
	quietTill time.Time
	popped    time.Time // when the window last came up by itself
}

// NewPairMode prepares pairing. save must store the record permanently. onAsked
// is called when a teacher asks for approval.
func NewPairMode(store Store, hostname string, net Network, log *slog.Logger, save func(Record) error, onAsked func()) *PairMode {
	p := &PairMode{store: store, hostname: hostname, net: net, log: log, save: save, onAsked: onAsked,
		OnPaired: func() {}, next: func() {}}
	if rec, err := store.Pairing(); err != nil {
		log.Warn("eski eşleşme okunamadı", "hata", err)
	} else if rec != nil {
		p.current, p.address, p.teacher = rec.TeacherName, rec.Address, rec.Teacher
	}
	return p
}

// SetOpen says whether the pairing window is on screen. Closing it takes the
// approval back. Only a save that waits for the administrator goes on, for it
// has a question of its own.
//
//wails:ignore
func (p *PairMode) SetOpen(open bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.open = open
	if open {
		return
	}
	if p.paired != "" {
		p.current, p.paired = p.paired, ""
	}
	p.failedAt = time.Time{}
	if p.waiting(time.Now()) { // closing the question is also an answer
		p.turnDown()
	}
	if p.revoke != nil && !p.saving {
		p.revoke()
	}
}

// Invite forgets earlier refusals. It is for a person who opens the window.
//
//wails:ignore
func (p *PairMode) Invite() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.ignored, p.quietTill = 0, time.Time{}
}

// waiting reports whether a question is on screen without an answer.
func (p *PairMode) waiting(now time.Time) bool {
	return p.request.id != "" && p.request.answer == discovery.AnswerNone && now.Sub(p.request.at) < requestFor
}

func (p *PairMode) turnDown() {
	p.request.answer = discovery.AnswerRejected
	p.quietTill = time.Now().Add(min(firstQuiet<<min(p.ignored, 10), maxQuiet))
	p.ignored++
	p.next()
}

// ready loads the identity made by setup.
func (p *PairMode) ready() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.id != nil {
		return true
	}
	id, err := p.store.Identity()
	if err != nil {
		p.noID = errors.Is(err, fs.ErrNotExist)
		p.problem = ""
		if !p.noID {
			p.log.Warn("kimlik okunamadı", "hata", err)
			p.problem = "Bu bilgisayarın kimliği okunamıyor. Programı kaldırıp yeniden kurun."
		}
		return false
	}
	p.id, p.problem, p.noID = id, "", false
	return true
}

// Run works until ctx ends. It never stops calling, paired or not: a teacher
// who scans the network sees every computer.
//
//wails:ignore
func (p *PairMode) Run(ctx context.Context) {
	for ctx.Err() == nil {
		if !p.ready() {
			sleep(ctx, 500*time.Millisecond)
			continue
		}
		// Short rounds pick up a new answer.
		rctx, stop := context.WithTimeout(ctx, 2*time.Second)
		p.mu.Lock()
		p.next = stop
		q := discovery.Query{Student: p.id.Fingerprint(), Hostname: p.hostname, Request: p.request.id, Answer: p.request.answer}
		seeker, addr := p.net.Seeker, p.address
		p.mu.Unlock()
		if addr.IsValid() {
			seeker.Targets = func() []netip.Addr { return []netip.Addr{addr} }
		}
		err := seeker.Seek(rctx, q, time.Second, p.asked)
		failed := err != nil && rctx.Err() == nil
		stop()
		if failed {
			sleep(ctx, 2*time.Second)
		}
	}
}

// asked notes a teacher's request. Anyone on the network can send one, so it
// does nothing but put a question on the screen.
func (p *PairMode) asked(addr netip.AddrPort, r discovery.Reply) {
	p.mu.Lock()
	now := time.Now()
	if r.Request == p.request.id {
		p.request.at = now
		p.mu.Unlock()
		return
	}
	// The first teacher keeps its turn until it gets an answer or stops asking.
	pop := now.Sub(p.popped) >= popEvery
	if p.waiting(now) || p.revoke != nil || now.Before(p.quietTill) || (!p.open && !pop) {
		p.mu.Unlock()
		return
	}
	if pop {
		p.popped = now
	}
	if p.paired != "" { // another teacher, right after the last one
		p.current, p.paired = p.paired, ""
	}
	p.failedAt = time.Time{}
	p.request = request{id: r.Request, name: r.Hostname, teacher: r.Teacher, addr: addr, at: now}
	p.mu.Unlock()
	p.log.Info("öğretmen bağlanmak istedi", "ad", r.Hostname, "adres", addr.Addr(), "öğretmen", r.Teacher.Short())
	if pop {
		p.onAsked()
	}
}

// Approve agrees to the request on screen. Nothing else is needed. The window
// names the request it showed, for another one may have taken its place.
func (p *PairMode) Approve(id string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.waiting(time.Now()) || p.request.id != id {
		return
	}
	p.request.answer, p.ignored = discovery.AnswerApproved, 0
	ctx, cancel := context.WithCancel(context.Background())
	p.revoke = cancel
	p.next()
	go p.link(ctx, cancel, p.id, p.request)
}

// Reject turns the request down.
func (p *PairMode) Reject() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.waiting(time.Now()) {
		p.turnDown()
	}
}

// link connects to the approved teacher and stores it.
func (p *PairMode) link(ctx context.Context, cancel func(), id *identity.Identity, r request) {
	defer cancel()
	var err error
	for try := range linkTries {
		if try > 0 && !sleep(ctx, time.Second) {
			break
		}
		var connected bool
		if connected, err = p.connect(ctx, id, r); connected || err == nil {
			break // after the teacher has answered, a new try needs a new request
		}
	}
	p.mu.Lock()
	p.revoke, p.saving = nil, false
	if err != nil {
		p.request.answer = discovery.AnswerFailed
		if ctx.Err() == nil {
			p.failedAt = time.Now()
		}
	} else {
		p.paired, p.teacher = r.name, r.teacher
		if !p.open { // closed while the administrator was asked
			p.current, p.paired = r.name, ""
		}
	}
	p.next()
	p.mu.Unlock()
	if err != nil {
		p.log.Warn("eşleştirme tamamlanmadı", "adres", r.addr, "hata", err)
		return
	}
	p.log.Info("eşleştirildi", "öğretmen", r.teacher.Short())
	p.OnPaired()
}

// connect reports whether the teacher took part at all.
func (p *PairMode) connect(ctx context.Context, id *identity.Identity, r request) (connected bool, err error) {
	cfg, err := identity.Client(id, r.teacher)
	if err != nil {
		return false, err
	}
	c, _, err := transport.Dial(ctx, r.addr, cfg, p.net.Policy, protocol.PairFromTeacher)
	if err != nil {
		return false, err
	}
	defer c.CloseNow()
	if err := c.Send(ctx, protocol.PairHello{Protocol: protocol.Version, Hostname: p.hostname, Request: r.id}); err != nil {
		return false, err
	}
	actx, cancel := context.WithTimeout(ctx, answerTime)
	defer cancel()
	accept, err := transport.RecvMessage[protocol.PairAccept](actx, c)
	if err != nil {
		return false, err
	}
	if accept.Hostname != r.name { // the question on screen showed another name
		return true, errors.New("öğretmenin adı istektekinden farklı")
	}
	if err := p.keep(ctx, r); err != nil {
		return true, err
	}
	if err := c.Send(ctx, protocol.PairDone{}); err != nil {
		return true, err
	}
	c.Close(1000, "") // waits until the teacher has read the last message
	return true, nil
}

// keep stores the teacher. It may wait for an administrator.
func (p *PairMode) keep(ctx context.Context, r request) error {
	if rec, err := p.store.Pairing(); err == nil && rec != nil && rec.Teacher == r.teacher {
		return nil // the teacher had only removed us from its list
	}
	p.mu.Lock()
	if ctx.Err() != nil {
		p.mu.Unlock()
		return ctx.Err()
	}
	p.saving = true
	rec := Record{Teacher: r.teacher, TeacherName: r.name, Address: p.address, PairedAt: time.Now().UTC()}
	p.mu.Unlock()
	return p.save(rec)
}

func (p *PairMode) State() PairState {
	p.mu.Lock()
	defer p.mu.Unlock()
	now := time.Now()
	s := PairState{Hostname: p.hostname, Problem: p.problem, NoIdentity: p.noID, CurrentName: p.current, PairedName: p.paired, ChangeNeedsAdmin: !p.Portable,
		Linking: p.revoke != nil, Failed: now.Sub(p.failedAt) < failedShown}
	if p.address.IsValid() {
		s.Address = p.address.String()
	}
	if p.waiting(now) {
		s.RequestID, s.Request, s.RequestFrom, s.RequestPrint = p.request.id, p.request.name, p.request.addr.Addr().String(), p.request.teacher.Display()
		s.SameTeacher = p.current != "" && p.request.teacher == p.teacher
	}
	return s
}

// CreateIdentity asks for an administrator and gives this computer its own
// identity.
func (p *PairMode) CreateIdentity() error {
	if err := p.Prepare(); err != nil {
		p.log.Error("kimlik oluşturulamadı", "hata", err)
		return errors.New("Kimlik oluşturulamadı. Windows izin istediğinde Evet deyin.")
	}
	return nil
}

// SetAddress switches to a teacher typed by hand; empty returns to broadcast.
func (p *PairMode) SetAddress(s string) error {
	var addr netip.Addr
	if s = strings.TrimSpace(s); s != "" {
		var err error
		if addr, err = p.net.Policy.ParseManual(s); err != nil {
			return err
		}
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.address = addr
	p.next()
	return nil
}
