package student

import (
	"context"
	"crypto/tls"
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

// maxDials limits how many teachers may talk to --pair at once.
const maxDials = 4

// PairState is what the --pair screen shows.
type PairState struct {
	Code        string `json:"code"`
	SecondsLeft int    `json:"secondsLeft"`
	Failures    int    `json:"failures"`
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

func DefaultNetwork() Network {
	p := netguard.Default()
	return Network{p, discovery.Seeker{Port: netguard.UDPPort, Policy: p}, netguard.PairingPort}
}

// PairMode runs `sinif.exe --pair`.
type PairMode struct {
	store    Store
	hostname string
	net      Network
	log      *slog.Logger
	issuer   *pairing.Issuer
	id       *identity.Identity
	tls      *tls.Config

	mu      sync.Mutex
	address netip.Addr
	current string
	paired  string
	dialing map[netip.AddrPort]bool
	done    context.CancelFunc
}

// NewPairMode prepares the data directory, so it needs administrator rights.
func NewPairMode(store Store, hostname string, net Network, log *slog.Logger) (*PairMode, error) {
	if err := store.Prepare(); err != nil {
		return nil, err
	}
	id, err := store.CreateIdentity()
	if err != nil {
		return nil, err
	}
	cfg, err := identity.Pairing(id)
	if err != nil {
		return nil, err
	}
	p := &PairMode{
		store: store, hostname: hostname, net: net, log: log, id: id, tls: cfg,
		issuer:  pairing.NewIssuer(time.Now),
		dialing: map[netip.AddrPort]bool{},
	}
	if rec, err := store.Pairing(); err != nil {
		log.Warn("eski eşleşme okunamadı", "hata", err)
	} else if rec != nil {
		p.current, p.address = rec.TeacherName, rec.Address
	}
	return p, nil
}

// Run offers the code until a pairing succeeds or ctx ends.
//
//wails:ignore
func (p *PairMode) Run(ctx context.Context) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	p.mu.Lock()
	p.done = cancel
	p.mu.Unlock()
	for ctx.Err() == nil {
		p.mu.Lock()
		addr := p.address
		p.mu.Unlock()
		if addr.IsValid() {
			p.try(ctx, netip.AddrPortFrom(addr, p.net.PairPort))
			sleep(ctx, 2*time.Second)
			continue
		}
		// Short rounds pick up a replaced code.
		code, _ := p.issuer.Current()
		sctx, stop := context.WithTimeout(ctx, 2*time.Second)
		err := p.net.Seeker.Seek(sctx, discovery.Query{PairPrefix: code.Prefix}, time.Second,
			func(a netip.AddrPort) { p.try(ctx, a) })
		stop()
		if err != nil && sctx.Err() == nil {
			sleep(ctx, 2*time.Second)
		}
	}
}

// try talks to one teacher in the background.
func (p *PairMode) try(ctx context.Context, addr netip.AddrPort) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.dialing[addr] || len(p.dialing) >= maxDials || p.paired != "" {
		return
	}
	p.dialing[addr] = true
	go func() {
		defer func() {
			p.mu.Lock()
			delete(p.dialing, addr)
			p.mu.Unlock()
		}()
		c, cs, err := transport.Dial(ctx, addr, p.tls, p.net.Policy, protocol.PairFromTeacher)
		if err != nil {
			return // a hand-typed teacher is simply not ready yet
		}
		defer c.CloseNow()
		peer, err := identity.Unverified(cs)
		if err == nil {
			err = pairing.Student{Self: p.id.Fingerprint(), Hostname: p.hostname, Issuer: p.issuer, Save: p.save}.Run(ctx, c, peer)
		}
		if err != nil {
			p.log.Info("eşleştirme tamamlanmadı", "adres", addr.Addr(), "hata", err)
			return
		}
		p.log.Info("eşleştirildi", "öğretmen", peer.Fingerprint.Short())
		c.Close(1000, "") // waits until the teacher has read the last message
		p.mu.Lock()
		p.done()
		p.mu.Unlock()
	}()
}

func (p *PairMode) save(teacher identity.Fingerprint, name string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if err := p.store.SavePairing(Record{Teacher: teacher, TeacherName: name, Address: p.address, PairedAt: time.Now().UTC()}); err != nil {
		p.log.Error("eşleşme kaydedilemedi", "hata", err)
		return err
	}
	p.paired = name
	return nil
}

func (p *PairMode) State() PairState {
	// The issuer calls save while locked, so never enter it while holding mu.
	code, expires := p.issuer.Current()
	failures := p.issuer.Failures()
	p.mu.Lock()
	defer p.mu.Unlock()
	s := PairState{CurrentName: p.current, PairedName: p.paired, Failures: failures}
	if p.address.IsValid() {
		s.Address = p.address.String()
	}
	if p.paired == "" {
		s.Code = code.Display()
		s.SecondsLeft = max(0, int(time.Until(expires).Seconds()))
	}
	return s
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
	return nil
}
