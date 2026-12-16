package teacher

import (
	"context"
	"crypto/tls"
	"errors"
	"net"
	"net/netip"
	"time"

	"derslik/internal/discovery"
	"derslik/internal/identity"
	"derslik/internal/pairing"
	"derslik/internal/protocol"
	"derslik/internal/transport"
)

const (
	findTimeout   = 10 * time.Second
	settleTime    = 1500 * time.Millisecond // students repeat their call every second
	chooseTimeout = 4 * time.Minute         // includes the administrator prompt on the student
	maxCandidates = 16
)

var (
	ErrNotFound     = errors.New("Bu kodla bekleyen bilgisayar bulunamadı. Kodu ve öğrenci ekranının açık olduğunu denetleyin.")
	ErrAddingClosed = errors.New("Cihaz ekleme kapalı.")
	errCancelled    = errors.New("İşlem iptal edildi.")
)

// addition is the open "add device" screen. The pairing port listens only
// while one exists.
type addition struct {
	ln     net.Listener
	ctx    context.Context
	cancel context.CancelFunc
	try    *tryAdd // the code being worked on
	nearby nearby  // see nearby.go
}

// tryAdd is one typed code and the computers that answered to it.
type tryAdd struct {
	code       pairing.Code
	ctx        context.Context
	cancel     context.CancelFunc
	arrived    chan struct{} // signalled for each new candidate
	candidates []*candidate  // guarded by Server.mu
	outdated   bool
	settled    bool // no more candidates
}

type candidate struct {
	hostname string
	addr     netip.Addr
	conn     *transport.Conn
	peer     identity.UnverifiedPeer
}

// CandidateView lets the teacher pick between computers with equal prefixes.
type CandidateView struct {
	ID       string `json:"id"`
	Hostname string `json:"hostname"`
	Address  string `json:"address"`
}

// AddResult is either a finished pairing or a list to choose from.
type AddResult struct {
	Added      string          `json:"added"` // device name
	Candidates []CandidateView `json:"candidates"`
}

// OpenAdding opens the pairing port.
func (s *Server) OpenAdding() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.adding != nil {
		return nil
	}
	cfg, err := identity.Pairing(s.id)
	if err != nil {
		return err
	}
	ln, err := s.listen(s.cfg.Ports.Pairing)
	if err != nil {
		return err
	}
	a := &addition{ln: ln, nearby: nearby{seen: map[identity.Fingerprint]*sighting{}}}
	a.ctx, a.cancel = context.WithCancel(s.ctx)
	s.adding = a
	go transport.Serve(ln, cfg, s.cfg.Policy, protocol.PairFromStudent, s.serveCandidate)
	return nil
}

// CloseAdding closes the pairing port and drops everyone on it.
func (s *Server) CloseAdding() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.adding != nil {
		s.adding.cancel()
		s.adding.ln.Close()
		s.adding = nil
	}
}

func (s *Server) current() *tryAdd {
	if s.adding == nil {
		return nil
	}
	return s.adding.try
}

// offerPairing answers a student's broadcast if its code is being typed here.
func (s *Server) offerPairing(q discovery.Query, from netip.Addr) (discovery.Reply, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.adding == nil {
		return discovery.Reply{}, false
	}
	request, asking := s.adding.nearby.meet(q, from, time.Now())
	t := s.current()
	if t == nil || t.settled || t.ctx.Err() != nil || t.code.Prefix != q.PairPrefix {
		return discovery.Reply{Request: request, Hostname: s.cfg.Hostname}, asking
	}
	return discovery.Reply{Port: uint16(s.adding.ln.Addr().(*net.TCPAddr).Port)}, true
}

// serveCandidate holds a pairing connection open until its turn comes. All it
// may ever do is take part in the PAKE.
func (s *Server) serveCandidate(ctx context.Context, c *transport.Conn, cs *tls.ConnectionState, from netip.Addr) {
	peer, err := identity.Unverified(cs)
	if err != nil {
		return
	}
	hello, err := pairing.Greet(ctx, c)
	if err != nil && !errors.Is(err, pairing.ErrVersion) {
		return
	}
	s.mu.Lock()
	t := s.current()
	if t == nil || t.settled || t.ctx.Err() != nil || hello.Prefix != t.code.Prefix || len(t.candidates) >= maxCandidates {
		s.mu.Unlock()
		return
	}
	if err != nil {
		t.outdated = true
	} else {
		for _, other := range t.candidates {
			if other.peer.Fingerprint == peer.Fingerprint {
				s.mu.Unlock()
				return
			}
		}
		t.candidates = append(t.candidates, &candidate{hello.Hostname, from, c, peer})
	}
	s.mu.Unlock()
	select {
	case t.arrived <- struct{}{}:
	default:
	}
	if err == nil {
		<-t.ctx.Done() // returning would close the connection
	}
}

// AddDevice looks for the student showing this code and pairs with it. If
// several match, it returns them and waits for ChooseDevice.
func (s *Server) AddDevice(input string) (AddResult, error) {
	code, err := pairing.ParseCode(input)
	if err != nil {
		return AddResult{}, errors.New("Kod 6 karakter olmalı. 0, O, 1 ve I kullanılmaz.")
	}
	s.mu.Lock()
	if s.adding == nil {
		s.mu.Unlock()
		return AddResult{}, ErrAddingClosed
	}
	if s.adding.try != nil {
		s.adding.try.cancel()
	}
	t := &tryAdd{code: code, arrived: make(chan struct{}, 1)}
	t.ctx, t.cancel = context.WithTimeout(s.adding.ctx, findTimeout+chooseTimeout)
	s.adding.try = t
	s.mu.Unlock()

	select {
	case <-t.arrived:
		select { // give computers with the same prefix a chance to show up
		case <-time.After(settleTime):
		case <-t.ctx.Done():
		}
	case <-time.After(findTimeout):
	case <-t.ctx.Done():
	}
	s.mu.Lock()
	t.settled = true
	found, outdated := t.candidates, t.outdated
	s.mu.Unlock()
	switch {
	case t.ctx.Err() != nil:
		return AddResult{}, errCancelled
	case len(found) == 1:
		return s.pair(t, found[0])
	case len(found) > 1:
		var r AddResult
		for _, c := range found {
			r.Candidates = append(r.Candidates, CandidateView{c.peer.Fingerprint.String(), c.hostname, c.addr.String()})
		}
		return r, nil
	}
	t.cancel()
	if outdated {
		return AddResult{}, pairing.ErrVersion
	}
	return AddResult{}, ErrNotFound
}

// ChooseDevice continues with one of the returned candidates.
func (s *Server) ChooseDevice(id string) (AddResult, error) {
	s.mu.Lock()
	t := s.current()
	var chosen *candidate
	if t != nil && t.settled && t.ctx.Err() == nil {
		for _, c := range t.candidates {
			if c.peer.Fingerprint.String() == id {
				chosen = c
			}
		}
	}
	s.mu.Unlock()
	if chosen == nil {
		return AddResult{}, ErrNotFound
	}
	return s.pair(t, chosen)
}

// pair uses up the typed code: whatever happens, it has to be typed again.
func (s *Server) pair(t *tryAdd, c *candidate) (AddResult, error) {
	defer t.cancel()
	if err := pairing.Teacher(t.ctx, c.conn, s.id.Fingerprint(), c.peer, t.code, s.cfg.Hostname); err != nil {
		s.cfg.Log.Warn("eşleştirme başarısız", "cihaz", c.hostname, "hata", err)
		return AddResult{}, err
	}
	d, err := s.store.Add(c.peer.Fingerprint, c.hostname)
	if err != nil {
		return AddResult{}, err
	}
	s.audit.write(EventPaired, d, "")
	s.cfg.OnChange()
	return AddResult{Added: d.Name}, nil
}
