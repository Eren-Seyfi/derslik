package student

import (
	"context"
	"crypto/tls"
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
	"derslik/internal/pairing"
	"derslik/internal/protocol"
	"derslik/internal/transport"
)

const (
	requestFor  = 4 * time.Second  // teachers repeat their request every second
	rejectQuiet = 30 * time.Second // after "no", nobody may ask again for a while
	popEvery    = 30 * time.Second // the window comes up by itself at most this often
)

// PairState is what the pairing window shows.
type PairState struct {
	Hostname    string `json:"hostname"`
	Problem     string `json:"problem"`    // pairing is impossible, and why
	NoIdentity  bool   `json:"noIdentity"` // setup left the identity to us
	Request     string `json:"request"`    // name of a teacher asking right now
	Code        string `json:"code"`       // empty until someone here wants it
	SecondsLeft int    `json:"secondsLeft"`
	Failures    int    `json:"failures"`
	Saving      bool   `json:"saving"` // waiting for the administrator prompt
	Address     string `json:"address"`
	CurrentName string `json:"currentName"` // teacher paired before
	PairedName  string `json:"pairedName"`  // teacher paired just now
}

// Network says how teachers are reached.
type Network struct {
	Policy   netguard.Policy
	Seeker   discovery.Seeker
	PairPort uint16 // used with a hand-typed address
}

var errClosed = errors.New("eşleştirme penceresi kapatıldı")

func DefaultNetwork() Network {
	p := netguard.Default()
	return Network{p, discovery.Seeker{Port: netguard.UDPPort, Policy: p}, netguard.PairingPort}
}

// PairMode looks for a new teacher while this computer has none, or while the
// pairing window is open. It runs without administrator rights; only Save
// needs them.
type PairMode struct {
	store    Store
	hostname string
	net      Network
	// Prepare creates the missing identity of a computer that was copied from
	// a disk image. Needs an administrator.
	Prepare func() error
	log     *slog.Logger
	issuer  *pairing.Issuer
	save    func(Record) error
	onAsked func()

	mu      sync.Mutex
	id      *identity.Identity
	tls     *tls.Config
	problem string
	noID    bool
	open    bool // the window is on screen
	shown   bool // the code may be seen and used
	address netip.Addr
	current string
	paired  string
	saving  bool
	dialing dialSet
	next    context.CancelFunc // starts the next round early

	// Attempts live as long as the code is on screen.
	consent context.Context
	revoke  context.CancelFunc

	request   string // id of the teacher's request
	asker     string
	askedAt   time.Time
	answer    discovery.Answer
	quietTill time.Time
	popped    time.Time // when the window last came up by itself
}

// NewPairMode prepares pairing. save must store the record permanently. onAsked
// is called when a teacher asks for approval.
func NewPairMode(store Store, hostname string, net Network, log *slog.Logger, save func(Record) error, onAsked func()) *PairMode {
	p := &PairMode{store: store, hostname: hostname, net: net, log: log, save: save, onAsked: onAsked,
		issuer: pairing.NewIssuer(time.Now), next: func() {}, revoke: func() {}}
	if rec, err := store.Pairing(); err != nil {
		log.Warn("eski eşleşme okunamadı", "hata", err)
	} else if rec != nil {
		p.current, p.address = rec.TeacherName, rec.Address
	}
	return p
}

// SetOpen says whether the pairing window is on screen. Closing it takes the
// consent back: the code is replaced and running attempts end. Only a save that
// waits for the administrator goes on, for it has a question of its own.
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
	if p.waiting(time.Now()) { // closing the question is also an answer
		p.quietTill = time.Now().Add(rejectQuiet)
	}
	if p.shown {
		p.shown = false
		if !p.saving {
			p.revoke()
		}
		go p.issuer.Renew() // waits for a running save, which must not hold up the window
	}
	p.request, p.asker, p.answer = "", "", discovery.AnswerNone
}

// waiting reports whether a question is on screen without an answer.
func (p *PairMode) waiting(now time.Time) bool {
	return p.request != "" && p.answer == discovery.AnswerNone && now.Sub(p.askedAt) < requestFor
}

// reveal shows the code and allows attempts until the window is closed.
func (p *PairMode) reveal() {
	if !p.shown {
		p.shown = true
		p.consent, p.revoke = context.WithCancel(context.Background())
	}
}

// ready loads the identity made by setup, and reports whether to look for a
// teacher now.
func (p *PairMode) ready() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.id == nil {
		id, err := p.store.Identity()
		if err == nil {
			p.tls, err = identity.Pairing(id)
		}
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
	}
	if p.paired != "" || p.saving {
		return false
	}
	if p.open {
		return true
	}
	rec, err := p.store.Pairing()
	return err == nil && rec == nil
}

// Run works until ctx ends.
//
//wails:ignore
func (p *PairMode) Run(ctx context.Context) {
	for ctx.Err() == nil {
		if !p.ready() {
			sleep(ctx, 500*time.Millisecond)
			continue
		}
		// Short rounds pick up a replaced code and a new answer.
		code, _ := p.issuer.Current()
		rctx, stop := context.WithTimeout(ctx, 2*time.Second)
		p.mu.Lock()
		p.next = stop
		q := discovery.Query{PairPrefix: code.Prefix, Student: p.id.Fingerprint(), Hostname: p.hostname, Request: p.request, Answer: p.answer}
		seeker, addr, shown := p.net.Seeker, p.address, p.shown
		p.mu.Unlock()
		if addr.IsValid() {
			seeker.Targets = func() []netip.Addr { return []netip.Addr{addr} }
			if shown { // works even where UDP does not
				p.try(ctx, netip.AddrPortFrom(addr, p.net.PairPort))
			}
		}
		err := seeker.Seek(rctx, q, time.Second, func(a netip.AddrPort, r discovery.Reply) {
			if r.Request != "" {
				p.asked(r)
			} else {
				p.try(ctx, a)
			}
		})
		failed := err != nil && rctx.Err() == nil
		stop()
		if failed {
			sleep(ctx, 2*time.Second)
		}
	}
}

// asked notes a teacher's request. Anyone on the network can send one, so it
// does nothing but put a question on the screen.
func (p *PairMode) asked(r discovery.Reply) {
	p.mu.Lock()
	now := time.Now()
	if r.Request == p.request {
		p.askedAt = now
		p.mu.Unlock()
		return
	}
	// The first teacher keeps its turn, answered or not, until it stops asking.
	taken := p.request != "" && p.answer != discovery.AnswerRejected && now.Sub(p.askedAt) < requestFor
	pop := now.Sub(p.popped) >= popEvery
	if taken || now.Before(p.quietTill) || p.paired != "" || p.saving || (!p.open && !pop) {
		p.mu.Unlock()
		return
	}
	if pop {
		p.popped = now
	}
	p.request, p.asker, p.askedAt, p.answer = r.Request, r.Hostname, now, discovery.AnswerNone
	if p.shown { // whoever shows the code has agreed already
		p.answer = discovery.AnswerApproved
	}
	p.mu.Unlock()
	p.log.Info("öğretmen eşleştirme istedi", "ad", r.Hostname)
	if pop {
		p.onAsked()
	}
}

// Approve agrees to the request on screen and shows the code.
func (p *PairMode) Approve() { p.respond(discovery.AnswerApproved) }

// Reject turns the request down.
func (p *PairMode) Reject() { p.respond(discovery.AnswerRejected) }

func (p *PairMode) respond(a discovery.Answer) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.request == "" || p.answer != discovery.AnswerNone {
		return
	}
	p.answer = a
	if a == discovery.AnswerApproved {
		p.reveal()
	} else {
		p.quietTill = time.Now().Add(rejectQuiet)
	}
	p.next()
}

// ShowCode shows the code without a request, for teachers who type it directly.
func (p *PairMode) ShowCode() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.reveal()
	p.next()
}

// try talks to one teacher in the background.
func (p *PairMode) try(ctx context.Context, addr netip.AddrPort) {
	p.mu.Lock()
	defer p.mu.Unlock()
	// Nobody can know a code that is not shown, so there is nothing to try.
	if !p.shown || p.paired != "" || p.saving || !p.dialing.add(addr) {
		return
	}
	id, cfg := p.id, p.tls
	ctx, cancel := context.WithCancel(ctx)
	detach := context.AfterFunc(p.consent, cancel)
	go func() {
		defer func() {
			detach()
			cancel()
			p.mu.Lock()
			p.dialing.remove(addr)
			p.mu.Unlock()
		}()
		c, cs, err := transport.Dial(ctx, addr, cfg, p.net.Policy, protocol.PairFromTeacher)
		if err != nil {
			return // a hand-typed teacher is simply not ready yet
		}
		defer c.CloseNow()
		peer, err := identity.Unverified(cs)
		if err == nil {
			err = pairing.Student{Self: id.Fingerprint(), Hostname: p.hostname, Issuer: p.issuer, Save: p.keep}.Run(ctx, c, peer)
		}
		if err != nil {
			p.log.Info("eşleştirme tamamlanmadı", "adres", addr.Addr(), "hata", err)
			return
		}
		p.log.Info("eşleştirildi", "öğretmen", peer.Fingerprint.Short())
		c.Close(1000, "") // waits until the teacher has read the last message
	}()
}

// keep stores the proven teacher. It may wait for the administrator prompt.
func (p *PairMode) keep(teacher identity.Fingerprint, name string) error {
	p.mu.Lock()
	if !p.shown {
		p.mu.Unlock()
		return errClosed
	}
	p.saving = true
	rec := Record{Teacher: teacher, TeacherName: name, Address: p.address, PairedAt: time.Now().UTC()}
	p.mu.Unlock()
	err := p.save(rec)
	p.mu.Lock()
	defer p.mu.Unlock()
	p.saving = false
	if err != nil {
		p.log.Error("eşleşme kaydedilemedi", "hata", err)
		return err
	}
	p.paired, p.shown = name, false
	return nil
}

func (p *PairMode) State() PairState {
	p.mu.Lock()
	s := PairState{Hostname: p.hostname, Problem: p.problem, NoIdentity: p.noID, CurrentName: p.current, PairedName: p.paired, Saving: p.saving}
	if p.address.IsValid() {
		s.Address = p.address.String()
	}
	if p.waiting(time.Now()) {
		s.Request = p.asker
	}
	shown := p.shown && !p.saving
	p.mu.Unlock()
	// The issuer calls keep while locked, so never enter it while holding mu.
	if shown {
		code, expires := p.issuer.Current()
		s.Code = code.Display()
		s.SecondsLeft = max(0, int(time.Until(expires).Seconds()))
		s.Failures = p.issuer.Failures()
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
