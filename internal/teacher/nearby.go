package teacher

import (
	"context"
	"crypto/rand"
	"errors"
	"net"
	"net/netip"
	"slices"
	"strings"
	"time"

	"derslik/internal/discovery"
	"derslik/internal/identity"
	"derslik/internal/protocol"
)

const (
	nearbyFor   = 5 * time.Second // students call every second
	maxNearby   = 200
	maxAddrs    = 8
	addressWait = 6 * time.Second
)

var (
	ErrAddingClosed  = errors.New("Cihaz ekleme kapalı.")
	errNotNearby     = errors.New("Bu bilgisayar artık görünmüyor. Açık olduğunu ve öğrenci programının çalıştığını denetleyin.")
	errNoneAtAddress = errors.New("Bu adreste öğrenci programı bulunamadı. IP adresini denetleyin. Öğrenci bilgisayarı açık ve aynı ağda olmalı, programın öğrenci sürümü kurulu olmalı.")
	errManyAtAddress = errors.New("Bu adreste birden fazla bilgisayar görünüyor. Ağı tarayıp listeden seçin.")
	errOutdated      = errors.New("Bu bilgisayardaki program farklı sürümde. İki bilgisayara da aynı sürümü kurun.")
)

// nearby holds the computers that make themselves known, and what they were
// asked. It comes from UDP and may be made up, so it only decides whom to ask.
// What counts happens in adding.go.
type nearby struct {
	seen  map[identity.Fingerprint]*sighting
	asked map[identity.Fingerprint]*ask
}

type sighting struct {
	hostname string
	addrs    map[netip.Addr]time.Time // a computer with two network cards has two
	at       time.Time
	outdated bool
}

func (v *sighting) has(addr netip.Addr) bool { return time.Since(v.addrs[addr]) <= nearbyFor }

// address picks one to show, always the same one.
func (v *sighting) address() (best netip.Addr) {
	for a := range v.addrs {
		if v.has(a) && (!best.IsValid() || best.IsLoopback() || (a.Less(best) && !a.IsLoopback())) {
			best = a
		}
	}
	return best
}

// ask is one request for approval. It lives as long as the dialog is open.
type ask struct {
	request string
	addr    netip.Addr // if the teacher typed one
	state   AskState
	busy    bool // the student is connected and stores its teacher
}

// AskState is what became of a request.
type AskState string

const (
	AskWaiting  AskState = "waiting"
	AskApproved AskState = "approved" // not stored yet
	AskRejected AskState = "rejected"
	AskFailed   AskState = "failed"
	AskAdded    AskState = "added"
)

// meet notes a student's call and returns the request to send it, if any.
func (n *nearby) meet(q discovery.Query, from netip.Addr, now time.Time) (request string, asking bool) {
	if n.seen[q.Student] == nil && len(n.seen) >= maxNearby {
		for fp, s := range n.seen {
			if now.Sub(s.at) > nearbyFor {
				delete(n.seen, fp)
			}
		}
		if len(n.seen) >= maxNearby {
			return "", false
		}
	}
	v := n.seen[q.Student]
	if v == nil {
		v = &sighting{addrs: map[netip.Addr]time.Time{}}
		n.seen[q.Student] = v
	}
	v.hostname, v.at, v.outdated = q.Hostname, now, q.Protocol != protocol.Version
	if _, ok := v.addrs[from]; ok || len(v.addrs) < maxAddrs {
		v.addrs[from] = now
	}
	a := n.asked[q.Student]
	if a == nil {
		return "", false
	}
	if q.Request == a.request && !a.busy && (a.state == AskWaiting || a.state == AskApproved) {
		switch q.Answer {
		case discovery.AnswerApproved:
			a.state = AskApproved
		case discovery.AnswerRejected:
			a.state = AskRejected
		case discovery.AnswerFailed:
			a.state = AskFailed
		}
	}
	return a.request, a.state == AskWaiting || a.state == AskApproved
}

// answerCall answers a student that makes itself known. Outside the dialog it
// stays silent.
func (s *Server) answerCall(q discovery.Query, from netip.Addr) (discovery.Reply, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.adding == nil {
		return discovery.Reply{}, false
	}
	request, asking := s.adding.nearby.meet(q, from, time.Now())
	return discovery.Reply{Port: uint16(s.adding.ln.Addr().(*net.TCPAddr).Port),
		Request: request, Teacher: s.id.Fingerprint(), Hostname: s.cfg.Hostname}, asking
}

// NearbyDevice is one computer in the scan list.
type NearbyDevice struct {
	ID       string   `json:"id"`
	Hostname string   `json:"hostname"`
	Address  string   `json:"address"`
	Known    bool     `json:"known"`    // in the device list
	Online   bool     `json:"online"`   // known and connected
	Outdated bool     `json:"outdated"` // runs another version
	State    AskState `json:"state"`    // empty when it was not asked
}

// Nearby lists every computer on the network that runs the student program.
func (s *Server) Nearby() ([]NearbyDevice, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.adding == nil {
		return nil, ErrAddingClosed
	}
	out := []NearbyDevice{}
	for fp, v := range s.adding.nearby.seen {
		if time.Since(v.at) > nearbyFor {
			continue
		}
		d := NearbyDevice{ID: fp.String(), Hostname: v.hostname, Address: v.address().String(),
			Known: s.store.Has(fp), Online: s.sessions[fp] != nil, Outdated: v.outdated}
		if a := s.adding.nearby.asked[fp]; a != nil {
			d.State = a.state
		}
		out = append(out, d)
	}
	slices.SortFunc(out, func(a, b NearbyDevice) int {
		return strings.Compare(a.Hostname+a.ID, b.Hostname+b.ID)
	})
	return out, nil
}

// Connect asks the person at one student computer for approval. Several
// computers may be asked at the same time.
func (s *Server) Connect(fp identity.Fingerprint) error { return s.ask(fp, netip.Addr{}) }

// ask sends a request. With an address, only a computer there may accept it.
func (s *Server) ask(fp identity.Fingerprint, addr netip.Addr) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.adding == nil {
		return ErrAddingClosed
	}
	n := &s.adding.nearby
	v := n.seen[fp]
	switch {
	case v == nil || time.Since(v.at) > nearbyFor:
		return errNotNearby
	case v.outdated:
		return errOutdated
	}
	if a := n.asked[fp]; a != nil && (a.busy || a.state == AskWaiting || a.state == AskApproved) {
		return nil // already under way
	}
	n.asked[fp] = &ask{request: rand.Text(), addr: addr, state: AskWaiting}
	return nil
}

// ConnectAddress asks the computer with this IP address and returns its id.
// Students open no port, so the request leaves with the answer to their next
// call.
func (s *Server) ConnectAddress(ctx context.Context, address string) (string, error) {
	addr, err := s.cfg.Policy.ParseManual(strings.TrimSpace(address))
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(ctx, addressWait)
	defer cancel()
	for {
		fp, err := s.at(addr)
		if err != nil {
			return "", err
		}
		if !fp.IsZero() {
			return fp.String(), s.ask(fp, addr)
		}
		select {
		case <-ctx.Done():
			return "", errNoneAtAddress
		case <-time.After(100 * time.Millisecond):
		}
	}
}

func (s *Server) at(addr netip.Addr) (found identity.Fingerprint, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.adding == nil {
		return found, ErrAddingClosed
	}
	for fp, v := range s.adding.nearby.seen {
		if !v.has(addr) {
			continue
		}
		if !found.IsZero() {
			return found, errManyAtAddress
		}
		found = fp
	}
	return found, nil
}
