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
	maxPacket = 1024
)

const (
	kindPairSeek    = "pair_seek"
	kindPairRequest = "pair_request"
	kindFindTeacher = "find_teacher"
	kindTeacherHere = "teacher_here"
)

// Query is what a student sends: either it looks for its own teacher, or it
// makes itself known to all teachers.
type Query struct {
	Teacher identity.Fingerprint // if set, nothing below is

	Student  identity.Fingerprint
	Hostname string
	Request  string // id of the teacher's request being answered
	Answer   Answer
	Protocol int // filled in by Responder
}

// Answer is what the person at the student computer said to a request.
type Answer string

const (
	AnswerNone     Answer = ""
	AnswerApproved Answer = "approved"
	AnswerRejected Answer = "rejected"
	AnswerFailed   Answer = "failed" // approved, but the rest did not work
)

// Reply is what a teacher says: where to dial and, with a Request, that it asks
// the person at the student computer for approval.
type Reply struct {
	Port uint16

	Request  string
	Teacher  identity.Fingerprint
	Hostname string // of the teacher
}

type packet struct {
	Magic    string                `json:"magic"`
	Protocol int                   `json:"protocol"`
	Kind     string                `json:"kind"`
	Nonce    []byte                `json:"nonce"`
	Teacher  *identity.Fingerprint `json:"teacher,omitempty"`
	Port     uint16                `json:"port,omitempty"`
	Student  *identity.Fingerprint `json:"student,omitempty"`
	Hostname string                `json:"hostname,omitempty"`
	Request  string                `json:"request,omitempty"`
	Answer   Answer                `json:"answer,omitempty"`
}

// valid checks the optional fields.
func (p packet) valid() bool {
	return (p.Hostname == "" || protocol.ValidName(p.Hostname)) &&
		(p.Request == "" || len(p.Request) == protocol.RequestLen) &&
		(p.Answer == AnswerNone || p.Answer == AnswerApproved || p.Answer == AnswerRejected || p.Answer == AnswerFailed)
}

func parse(b []byte) (packet, bool) {
	var p packet
	if len(b) > maxPacket || json.Unmarshal(b, &p) != nil {
		return p, false
	}
	return p, p.Magic == magic && len(p.Nonce) == 16 && p.valid()
}

func (q Query) packet() packet {
	p := packet{Magic: magic, Protocol: protocol.Version, Nonce: make([]byte, 16)}
	rand.Read(p.Nonce)
	if q.Teacher.IsZero() {
		p.Kind, p.Student = kindPairSeek, &q.Student
		p.Hostname, p.Request, p.Answer = q.Hostname, q.Request, q.Answer
	} else {
		p.Kind, p.Teacher = kindFindTeacher, &q.Teacher
	}
	return p
}

// Responder answers students on the teacher computer.
type Responder struct {
	Conn   *net.UDPConn
	Policy netguard.Policy
	// Answer returns what to say to the student at from, or false to stay silent.
	Answer func(q Query, from netip.Addr) (Reply, bool)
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
		case p.Kind == kindPairSeek && p.Student != nil && !p.Student.IsZero() && p.Hostname != "":
			q.Student, q.Hostname, q.Request, q.Answer = *p.Student, p.Hostname, p.Request, p.Answer
			q.Protocol = p.Protocol
			reply.Kind = kindPairRequest
		case p.Kind == kindFindTeacher && p.Teacher != nil && !p.Teacher.IsZero():
			q.Teacher, reply.Kind = *p.Teacher, kindTeacherHere
		default:
			continue
		}
		a, ok := r.Answer(q, from.Addr().Unmap())
		if !ok {
			continue
		}
		reply.Port, reply.Request, reply.Hostname = a.Port, a.Request, a.Hostname
		if !a.Teacher.IsZero() {
			reply.Teacher = &a.Teacher
		}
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
func (s Seeker) Seek(ctx context.Context, q Query, interval time.Duration, found func(netip.AddrPort, Reply)) error {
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
	if q.Teacher.IsZero() {
		want = kindPairRequest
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
			if !ok || string(p.Nonce) != string(ask.Nonce) || !s.Policy.Allows(from.Addr()) {
				continue
			}
			r := Reply{Port: p.Port, Request: p.Request, Hostname: p.Hostname}
			if p.Teacher != nil {
				r.Teacher = *p.Teacher
			}
			if p.Kind != want || p.Port == 0 ||
				(want == kindPairRequest && (r.Request == "" || r.Hostname == "" || r.Teacher.IsZero())) {
				continue
			}
			// Dial where the packet came from, never an address inside it.
			found(netip.AddrPortFrom(from.Addr().Unmap(), p.Port), r)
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
