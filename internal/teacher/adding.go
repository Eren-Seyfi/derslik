package teacher

import (
	"context"
	"crypto/tls"
	"net"
	"net/netip"
	"time"

	"derslik/internal/identity"
	"derslik/internal/protocol"
	"derslik/internal/transport"
)

const pairStep = 5 * time.Second

// addition is the open "add device" screen. The pairing port listens only
// while one exists.
type addition struct {
	ln     net.Listener
	ctx    context.Context
	cancel context.CancelFunc
	nearby nearby // see nearby.go
}

// OpenAdding opens the pairing port. Only computers that were asked get past
// the TLS handshake.
func (s *Server) OpenAdding() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.adding != nil {
		return nil
	}
	cfg, err := identity.Server(s.id, s.isAsked)
	if err != nil {
		return err
	}
	ln, err := s.listen(s.cfg.Ports.Pairing)
	if err != nil {
		return err
	}
	a := &addition{ln: ln, nearby: nearby{seen: map[identity.Fingerprint]*sighting{}, asked: map[identity.Fingerprint]*ask{}}}
	a.ctx, a.cancel = context.WithCancel(s.ctx)
	s.adding = a
	go transport.Serve(ln, cfg, s.cfg.Policy, protocol.PairFromStudent, func(ctx context.Context, c *transport.Conn, cs *tls.ConnectionState, from netip.Addr) {
		ctx, cancel := context.WithCancel(ctx)
		defer cancel()
		defer context.AfterFunc(a.ctx, cancel)()
		s.acceptStudent(ctx, c, cs, from)
	})
	return nil
}

// CloseAdding closes the pairing port and withdraws every request.
func (s *Server) CloseAdding() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.adding != nil {
		s.adding.cancel()
		s.adding.ln.Close()
		s.adding = nil
	}
}

func (s *Server) isAsked(fp identity.Fingerprint) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.adding != nil && s.adding.nearby.asked[fp] != nil
}

// claim returns the request that this student has approved. If the teacher chose
// the computer by its address, the student must come from there: unlike a UDP
// sender, a TCP peer cannot make its address up.
func (s *Server) claim(fp identity.Fingerprint, request string, from netip.Addr) *ask {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.adding == nil {
		return nil
	}
	a := s.adding.nearby.asked[fp]
	if a == nil || a.busy || a.request != request || (a.addr.IsValid() && a.addr != from) || (a.state != AskWaiting && a.state != AskApproved) {
		return nil
	}
	a.busy, a.state = true, AskApproved
	return a
}

// acceptStudent finishes a pairing that was approved on the student's screen.
// The student stores its teacher first, so a lost connection never leaves a
// device in the list that does not know us.
func (s *Server) acceptStudent(ctx context.Context, c *transport.Conn, cs *tls.ConnectionState, from netip.Addr) {
	peer, err := identity.Verified(cs, s.isAsked)
	if err != nil {
		return
	}
	hctx, cancel := context.WithTimeout(ctx, pairStep)
	defer cancel()
	hello, err := transport.RecvMessage[protocol.PairHello](hctx, c)
	if err != nil || hello.Protocol != protocol.Version {
		return
	}
	a := s.claim(peer.Fingerprint, hello.Request, from)
	if a == nil {
		return
	}
	d, err := s.finish(ctx, c, peer, hello.Hostname)
	s.mu.Lock()
	a.busy, a.state = false, AskAdded
	if err != nil {
		a.state = AskFailed
	}
	s.mu.Unlock()
	if err != nil {
		s.cfg.Log.Warn("eşleştirme tamamlanmadı", "cihaz", hello.Hostname, "hata", err)
		return
	}
	s.audit.write(EventPaired, d, "")
	s.cfg.OnChange()
}

func (s *Server) finish(ctx context.Context, c *transport.Conn, peer identity.VerifiedPeer, hostname string) (Device, error) {
	if err := c.Send(ctx, protocol.PairAccept{Hostname: s.cfg.Hostname}); err != nil {
		return Device{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, protocol.SaveLimit+2*pairStep)
	defer cancel()
	if _, err := transport.RecvMessage[protocol.PairDone](ctx, c); err != nil {
		return Device{}, err
	}
	return s.store.Add(peer.Fingerprint, hostname)
}
