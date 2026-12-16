// Package discovery finds a teacher with UDP broadcast. The student always
// asks, so it never needs an open port. Nothing learned here is trusted: it
// only says where to dial, and TLS decides who is there.
package discovery

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"net"
	"net/netip"
	"time"

	"derslik/internal/identity"
	"derslik/internal/netguard"
	"derslik/internal/protocol"
)

const (
	magic     = "SINIF"
	maxPacket = 512
)

const (
	kindPairSeek    = "pair_seek"
	kindPairOffer   = "pair_offer"
	kindFindTeacher = "find_teacher"
	kindTeacherHere = "teacher_here"
)

// Query is what a student asks: either a code prefix or a known teacher.
type Query struct {
	PairPrefix string
	Teacher    identity.Fingerprint
}

type packet struct {
	Magic    string                `json:"magic"`
	Protocol int                   `json:"protocol"`
	Kind     string                `json:"kind"`
	Nonce    []byte                `json:"nonce"`
	Prefix   string                `json:"prefix,omitempty"`
	Teacher  *identity.Fingerprint `json:"teacher,omitempty"`
	Port     uint16                `json:"port,omitempty"`
}

func parse(b []byte) (packet, bool) {
	var p packet
	if len(b) > maxPacket || json.Unmarshal(b, &p) != nil {
		return p, false
	}
	return p, p.Magic == magic && len(p.Nonce) == 16
}

func (q Query) packet() packet {
	p := packet{Magic: magic, Protocol: protocol.Version, Nonce: make([]byte, 16)}
	rand.Read(p.Nonce)
	if q.PairPrefix != "" {
		p.Kind, p.Prefix = kindPairSeek, q.PairPrefix
	} else {
		p.Kind, p.Teacher = kindFindTeacher, &q.Teacher
	}
	return p
}

// Responder answers students on the teacher computer.
type Responder struct {
	Conn   *net.UDPConn
	Policy netguard.Policy
	// Answer returns the TCP port to offer, or false to stay silent.
	Answer func(Query) (port uint16, ok bool)
}

// Run answers until the connection is closed.
func (r Responder) Run() error {
	buf := make([]byte, maxPacket+1)
	for {
		n, from, err := r.Conn.ReadFromUDPAddrPort(buf)
		if errors.Is(err, net.ErrClosed) {
			return nil
		}
		if err != nil { // Windows reports earlier unreachable replies here
			time.Sleep(10 * time.Millisecond)
			continue
		}
		p, ok := parse(buf[:n])
		if !ok || !r.Policy.Allows(from.Addr()) {
			continue
		}
		var q Query
		reply := packet{Magic: magic, Protocol: protocol.Version, Nonce: p.Nonce}
		switch {
		case p.Kind == kindPairSeek && len(p.Prefix) == 2:
			q.PairPrefix, reply.Kind = p.Prefix, kindPairOffer
		case p.Kind == kindFindTeacher && p.Teacher != nil:
			q.Teacher, reply.Kind = *p.Teacher, kindTeacherHere
		default:
			continue
		}
		port, ok := r.Answer(q)
		if !ok {
			continue
		}
		reply.Port = port
		if b, err := json.Marshal(reply); err == nil {
			r.Conn.WriteToUDPAddrPort(b, from)
		}
	}
}

// Seeker broadcasts queries from the student computer.
type Seeker struct {
	Port    uint16
	Policy  netguard.Policy
	Targets func() []netip.Addr // nil means every local broadcast address
}

// Seek sends the query every interval and calls found for each teacher that
// answers, until ctx ends. Teachers may be reported repeatedly. The short
// interval matters on Windows, whose firewall only lets replies to a broadcast
// in for three seconds.
func (s Seeker) Seek(ctx context.Context, q Query, interval time.Duration, found func(netip.AddrPort)) error {
	conn, err := net.ListenUDP("udp4", nil)
	if err != nil {
		return err
	}
	defer conn.Close()
	ask := q.packet()
	out, err := json.Marshal(ask)
	if err != nil {
		return err
	}
	targets := s.Targets
	if targets == nil {
		targets = func() []netip.Addr { return Broadcasts(s.Policy) }
	}
	want := kindTeacherHere
	if q.PairPrefix != "" {
		want = kindPairOffer
	}
	buf := make([]byte, maxPacket+1)
	for ctx.Err() == nil {
		for _, t := range targets() {
			conn.WriteToUDPAddrPort(out, netip.AddrPortFrom(t, s.Port)) // an unplugged card may fail; others still work
		}
		next := time.Now().Add(interval)
		for ctx.Err() == nil && time.Now().Before(next) {
			// Wake up often enough to notice cancellation.
			conn.SetReadDeadline(minTime(next, time.Now().Add(200*time.Millisecond)))
			n, from, err := conn.ReadFromUDPAddrPort(buf)
			if err != nil {
				if ne, ok := errors.AsType[net.Error](err); !ok || !ne.Timeout() {
					time.Sleep(10 * time.Millisecond)
				}
				continue
			}
			p, ok := parse(buf[:n])
			if !ok || p.Kind != want || string(p.Nonce) != string(ask.Nonce) || p.Port == 0 || !s.Policy.Allows(from.Addr()) {
				continue
			}
			// Dial where the packet came from, never an address inside it.
			found(netip.AddrPortFrom(from.Addr().Unmap(), p.Port))
		}
	}
	return ctx.Err()
}

func minTime(a, b time.Time) time.Time {
	if a.Before(b) {
		return a
	}
	return b
}

// Broadcasts lists the broadcast address of every active local network.
func Broadcasts(policy netguard.Policy) []netip.Addr {
	var out []netip.Addr
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil
	}
	for _, ifc := range ifaces {
		if ifc.Flags&net.FlagUp == 0 {
			continue
		}
		addrs, err := ifc.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			ipn, ok := a.(*net.IPNet)
			if !ok {
				continue
			}
			ip, ok := netip.AddrFromSlice(ipn.IP)
			if !ok || !policy.Allows(ip) {
				continue
			}
			if ip = ip.Unmap(); ip.IsLoopback() {
				out = append(out, ip)
			} else if ifc.Flags&net.FlagBroadcast != 0 {
				ones, _ := ipn.Mask.Size()
				out = append(out, broadcast(ip, ones))
			}
		}
	}
	return out
}

func broadcast(ip netip.Addr, bits int) netip.Addr {
	b := ip.As4()
	for i := bits; i < 32; i++ {
		b[i/8] |= 1 << (7 - i%8)
	}
	return netip.AddrFrom4(b)
}
