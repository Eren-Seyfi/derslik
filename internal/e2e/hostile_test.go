package e2e

import (
	"net"
	"net/netip"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"derslik/internal/discovery"
	"derslik/internal/student"
	"derslik/internal/teacher"
)

// impostor answers every broadcast before the teacher does. Its TCP port
// treats each caller with handle.
func (l *lab) impostor(ip string, handle func(net.Conn)) {
	l.Helper()
	ln, err := net.Listen("tcp4", ip+":0")
	l.ok(err)
	l.Cleanup(func() { ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go handle(c)
		}
	}()
	port := uint16(ln.Addr().(*net.TCPAddr).Port)
	conn, err := net.ListenUDP("udp4", net.UDPAddrFromAddrPort(netip.AddrPortFrom(netip.MustParseAddr(ip), l.net.Seeker.Port)))
	l.ok(err)
	l.Cleanup(func() { conn.Close() })
	go discovery.Responder{Conn: conn, Policy: policy, Answer: func(discovery.Query, netip.Addr) (discovery.Reply, bool) { return discovery.Reply{Port: port}, true }}.Run()

	l.hostile = append(l.hostile, netip.MustParseAddr(ip))
}

// impostorsFirst leaves the teacher out of the first broadcast, so the answers
// of the impostors are always the first to arrive.
func (l *lab) impostorsFirst() {
	teacher := l.net.Seeker.Targets()
	var asked atomic.Bool
	l.net.Seeker.Targets = func() []netip.Addr {
		if !asked.Swap(true) {
			return l.hostile
		}
		return slices.Concat(l.hostile, teacher)
	}
}

// stall accepts and then never says anything.
func stall(c net.Conn) { time.Sleep(time.Minute); c.Close() }

// alert sends a plaintext TLS "bad certificate" without proving any identity.
func alert(c net.Conn) {
	defer c.Close()
	c.Read(make([]byte, 4096))
	c.Write([]byte{21, 3, 3, 0, 2, 2, 42})
	time.Sleep(100 * time.Millisecond)
}

func TestForgedRejectionIsIgnored(t *testing.T) {
	l := newLab(t)
	p := l.pupil("PC-A")
	l.pair(p)
	l.impostor("127.0.0.2", alert)
	l.impostorsFirst()
	l.run(p)
	l.status("PC-A", teacher.StatusOnline)
	if p.status.Load() == student.StatusRejected {
		t.Fatal("a stranger's alert counted as the teacher's refusal")
	}
}

func TestStallingImpostorsDoNotHideTheTeacher(t *testing.T) {
	l := newLab(t)
	p := l.pupil("PC-A")
	l.pair(p)
	l.impostor("127.0.0.2", stall)
	l.impostor("127.0.0.3", stall)
	l.impostorsFirst()
	start := time.Now()
	l.run(p)
	l.status("PC-A", teacher.StatusOnline)
	if d := time.Since(start); d > 2500*time.Millisecond {
		t.Fatalf("connecting took %s", d)
	}
}
