package e2e

import (
	"fmt"
	"net"
	"net/netip"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"derslik/internal/identity"
	"derslik/internal/protocol"
	"derslik/internal/student"
	"derslik/internal/teacher"
	"derslik/internal/transport"
)

func (l *lab) nearby(name string) teacher.NearbyDevice {
	ds, err := l.svc.Nearby()
	l.ok(err)
	for _, d := range ds {
		if d.Hostname == name {
			return d
		}
	}
	return teacher.NearbyDevice{}
}

func TestScanAskApprove(t *testing.T) {
	l := newLab(t)
	if _, err := l.svc.Nearby(); err == nil {
		t.Fatal("scan while the dialog is closed")
	}
	a, b := l.pupil("PC-A"), l.pupil("PC-B")
	var askedA, askedB atomic.Int64
	pa := l.pairMode(a, func() { askedA.Add(1) })
	pb := l.pairMode(b, func() { askedB.Add(1) })
	pa.SetOpen(false) // found without its window
	go pa.Run(t.Context())
	go pb.Run(t.Context())
	l.ok(l.svc.OpenAdding())
	eventually(t, "both listed", func() bool { return l.nearby("PC-A").ID != "" && l.nearby("PC-B").ID != "" })
	if askedA.Load() != 0 || l.nearby("PC-A").State != "" {
		t.Fatal("asked by the scan alone")
	}

	// Both are asked at the same time; a computer not seen is counted.
	gone := strings.Repeat("ab", 32)
	failed, err := l.svc.ConnectMany([]string{l.nearby("PC-B").ID, l.nearby("PC-A").ID, gone, "x"})
	l.ok(err)
	if failed != 2 {
		t.Fatalf("%d failed", failed)
	}
	for _, pm := range []*student.PairMode{pa, pb} {
		eventually(t, "question", func() bool { return pm.State().Request == "OGRETMEN" })
		if st := pm.State(); st.RequestPrint != l.svc.State().Fingerprint || st.RequestFrom != "127.0.0.1" {
			t.Fatalf("%+v", st)
		}
	}
	if askedA.Load() != 1 || askedB.Load() != 1 || l.nearby("PC-A").State != teacher.AskWaiting || len(l.svc.State().Devices) != 0 {
		t.Fatalf("asked %d and %d times, %+v", askedA.Load(), askedB.Load(), l.nearby("PC-A"))
	}
	pb.Reject()
	eventually(t, "refusal", func() bool { return l.nearby("PC-B").State == teacher.AskRejected })
	l.ok(l.svc.Connect(l.nearby("PC-B").ID))
	time.Sleep(2500 * time.Millisecond)
	if askedB.Load() != 1 || pb.State().Request != "" {
		t.Fatal("asked again right after a refusal")
	}
	pb.Invite() // somebody opened the window
	eventually(t, "question", func() bool { return pb.State().Request == "OGRETMEN" })

	pa.SetOpen(true)
	pa.Approve("another request")
	time.Sleep(200 * time.Millisecond)
	if len(l.svc.State().Devices) != 0 {
		t.Fatal("approved a request that was not on screen")
	}
	l.approve(pa)
	eventually(t, "added", func() bool { return l.nearby("PC-A").State == teacher.AskAdded })
	// The teacher adds the computer when it reads PairDone; the student
	// finishes only after the connection has closed.
	eventually(t, "paired", func() bool { s := pa.State(); return s.PairedName == "OGRETMEN" && !s.Linking })
	if len(l.svc.State().Devices) != 1 {
		t.Fatalf("%+v", pa.State())
	}
	l.run(a)
	l.status("PC-A", teacher.StatusOnline)
	if d := l.nearby("PC-A"); !d.Known || !d.Online {
		t.Fatalf("a paired computer stays in the list: %+v", d)
	}
}

func TestConnectByAddress(t *testing.T) {
	l := newLab(t)
	p := l.pupil("PC-A")
	pm := l.pairMode(p, func() {})
	if _, err := l.svc.ConnectAddress("127.0.0.1"); err == nil {
		t.Fatal("asked while the dialog is closed")
	}
	l.ok(l.svc.OpenAdding())
	for _, bad := range []string{"", "PC-A", "8.8.8.8", "127.0.0.9"} { // the last one is valid but silent
		if id, err := l.svc.ConnectAddress(bad); err == nil || id != "" {
			t.Fatalf("%q: %v, %v", bad, id, err)
		}
	}
	go pm.Run(t.Context())
	id, err := l.svc.ConnectAddress(" 127.0.0.1 ")
	l.ok(err)
	l.approve(pm)
	eventually(t, "added", func() bool { return l.nearby("PC-A").State == teacher.AskAdded })
	if id != l.nearby("PC-A").ID || l.device("PC-A").ID != id {
		t.Fatal("another computer was added")
	}

	// Two programs behind one address: no guessing.
	q := l.pupil("PC-B")
	go l.pairMode(q, func() {}).Run(t.Context())
	eventually(t, "listed", func() bool { return l.nearby("PC-B").ID != "" })
	if _, err := l.svc.ConnectAddress("127.0.0.1"); err == nil {
		t.Fatal("chose one of two")
	}
}

// Replacing the teacher waits for an administrator, longer than any other step.
func TestSlowAdministratorPrompt(t *testing.T) {
	l := newLab(t)
	p := l.pupil("PC-A")
	l.ok(p.store.Prepare())
	_, err := p.store.CreateIdentity()
	l.ok(err)
	gate := make(chan error)
	pm := student.NewPairMode(p.store, p.name, l.net, discard(), func(r student.Record) error {
		if err := <-gate; err != nil {
			return err
		}
		return p.store.SavePairing(r)
	}, func() {})
	pm.SetOpen(true)
	go pm.Run(t.Context())
	l.ok(l.svc.OpenAdding())
	eventually(t, "listed", func() bool { return l.nearby("PC-A").ID != "" })
	ask := func() { l.ok(l.svc.Connect(l.nearby("PC-A").ID)); l.approve(pm) }
	ask()
	gate <- net.ErrClosed // refused
	eventually(t, "failure", func() bool { return l.nearby("PC-A").State == teacher.AskFailed && pm.State().Failed })
	if len(l.svc.State().Devices) != 0 || pm.State().PairedName != "" {
		t.Fatal("paired without permission")
	}
	ask()
	time.Sleep(11 * time.Second)
	if !pm.State().Linking || l.nearby("PC-A").State != teacher.AskApproved {
		t.Fatalf("%+v, %+v", pm.State(), l.nearby("PC-A"))
	}
	pm.SetOpen(false) // the administrator's answer still counts
	gate <- nil
	eventually(t, "added", func() bool { return len(l.svc.State().Devices) == 1 })
}

// Closing the teacher's dialog or the student's window ends a request.
func TestRequestsCanBeWithdrawn(t *testing.T) {
	l := newLab(t)
	p := l.pupil("PC-A")
	pm := l.pairMode(p, func() {})
	go pm.Run(t.Context())
	l.ok(l.svc.OpenAdding())
	eventually(t, "listed", func() bool { return l.nearby("PC-A").ID != "" })
	l.ok(l.svc.Connect(l.nearby("PC-A").ID))
	eventually(t, "question", func() bool { return pm.State().Request != "" })
	id := pm.State().RequestID
	l.ok(l.svc.CloseAdding())
	eventually(t, "question gone", func() bool { return pm.State().Request == "" })
	pm.Approve(id)
	l.ok(l.svc.OpenAdding())
	eventually(t, "listed", func() bool { return l.nearby("PC-A").ID != "" })
	l.ok(l.svc.Connect(l.nearby("PC-A").ID))
	eventually(t, "question", func() bool { return pm.State().Request != "" })
	pm.SetOpen(false)
	eventually(t, "refusal", func() bool { return l.nearby("PC-A").State == teacher.AskRejected })
	if rec, _ := p.store.Pairing(); rec != nil || len(l.svc.State().Devices) != 0 {
		t.Fatal("paired without an approval")
	}
}

// Computers nobody asked, and those that cannot name the request, stay out.
func TestUninvitedStudentIsRefused(t *testing.T) {
	l := newLab(t)
	p := l.pupil("PC-A")
	pm := l.pairMode(p, func() {})
	go pm.Run(t.Context())
	l.ok(l.svc.OpenAdding())
	eventually(t, "listed", func() bool { return l.nearby("PC-A").ID != "" })

	call := func(id *identity.Identity, request string) error {
		teacherCert, port := l.teacher(), l.pairPort()
		cfg, err := identity.Client(id, teacherCert)
		l.ok(err)
		c, _, err := transport.Dial(t.Context(), port, cfg, policy, protocol.PairFromTeacher)
		if err != nil {
			return err
		}
		defer c.CloseNow()
		if err := c.Send(t.Context(), protocol.PairHello{Protocol: protocol.Version, Hostname: "PC-X", Request: request}); err != nil {
			return err
		}
		_, err = transport.RecvMessage[protocol.PairAccept](t.Context(), c)
		return err
	}
	stranger, err := identity.Generate()
	l.ok(err)
	mine, err := p.store.Identity()
	l.ok(err)
	guess := strings.Repeat("A", protocol.RequestLen)
	if call(mine, guess) == nil {
		t.Fatal("not asked, but accepted")
	}
	l.ok(l.svc.Connect(l.nearby("PC-A").ID))
	eventually(t, "question", func() bool { return pm.State().Request != "" })
	if call(stranger, pm.State().RequestID) == nil {
		t.Fatal("a stranger answered for the student")
	}
	if call(mine, guess) == nil {
		t.Fatal("accepted without the request")
	}
	l.approve(pm) // the attempts did not use the request up
	eventually(t, "added", func() bool { return l.nearby("PC-A").State == teacher.AskAdded })
}

// The first teacher needs no administrator, every other one does.
func TestFirstTeacherIsFinal(t *testing.T) {
	l := newLab(t)
	p := l.pupil("PC-A")
	l.ok(p.store.Prepare())
	first := student.Record{Teacher: identity.Fingerprint{1}, TeacherName: "A", PairedAt: time.Now()}
	l.ok(p.store.SaveFirst(first))
	if p.store.SaveFirst(student.Record{Teacher: identity.Fingerprint{2}, TeacherName: "B"}) == nil {
		t.Fatal("replaced without an administrator")
	}
	if rec, err := p.store.Pairing(); err != nil || rec.Teacher != first.Teacher {
		t.Fatalf("%+v, %v", rec, err)
	}
	l.ok(p.store.SavePairing(student.Record{Teacher: identity.Fingerprint{3}, TeacherName: "C"}))
	if rec, err := p.store.Pairing(); err != nil || rec.TeacherName != "C" {
		t.Fatalf("%+v, %v", rec, err)
	}
}

// Made-up calls must neither fill the memory nor break the list.
func TestForgedCalls(t *testing.T) {
	l := newLab(t)
	l.ok(l.svc.OpenAdding())
	to := net.UDPAddrFromAddrPort(netip.AddrPortFrom(netip.MustParseAddr("127.0.0.1"), l.net.Seeker.Port))
	c, err := net.DialUDP("udp4", nil, to)
	l.ok(err)
	defer c.Close()
	for _, bad := range []string{
		`{"magic":"SINIF","kind":"pair_seek","nonce":"AAAAAAAAAAAAAAAAAAAAAA==","student":"00","hostname":"KOTU"}`,
		`{"magic":"SINIF","kind":"pair_seek","nonce":"AAAAAAAAAAAAAAAAAAAAAA==","student":"` + identity.Fingerprint{9}.String() + `","hostname":"KOTU\nAD"}`,
		`{"magic":"SINIF","kind":"pair_seek","nonce":"AAAAAAAAAAAAAAAAAAAAAA==","student":"` + identity.Fingerprint{9}.String() + `","hostname":"KOTU","answer":"evet"}`,
		`{"magic":"SINIF","kind":"pair_seek","nonce":"AAAAAAAAAAAAAAAAAAAAAA==","hostname":"KOTU"}`,
	} {
		c.Write([]byte(bad))
	}
	for i := range 300 {
		fp := identity.Fingerprint{1, byte(i), byte(i >> 8)}
		fmt.Fprintf(c, `{"magic":"SINIF","kind":"pair_seek","nonce":"AAAAAAAAAAAAAAAAAAAAAA==","student":"%s","hostname":"SAHTE"}`, fp)
		time.Sleep(time.Millisecond)
	}
	time.Sleep(200 * time.Millisecond)
	ds, err := l.svc.Nearby()
	l.ok(err)
	if len(ds) == 0 || len(ds) > 200 {
		t.Fatalf("%d devices listed", len(ds))
	}
	for _, d := range ds {
		if d.Hostname != "SAHTE" {
			t.Fatalf("listed %q", d.Hostname)
		}
	}
}

// Made-up requests with ever new ids must not keep bringing the window up.
func TestRequestsCannotNag(t *testing.T) {
	l := newLab(t)
	a := l.pupil("PC-A")
	var asked atomic.Int64
	pm := l.pairMode(a, func() { asked.Add(1) })
	pm.SetOpen(false)
	go pm.Run(t.Context())
	l.ok(l.svc.OpenAdding())
	eventually(t, "listed", func() bool { return l.nearby("PC-A").ID != "" })
	l.ok(l.svc.Connect(l.nearby("PC-A").ID))
	eventually(t, "question", func() bool { return pm.State().Request != "" })
	pm.SetOpen(true)
	pm.SetOpen(false) // closed without an answer
	for range 3 {
		eventually(t, "refusal", func() bool { return l.nearby("PC-A").State == teacher.AskRejected || pm.State().Request == "" })
		l.ok(l.svc.CloseAdding())
		l.ok(l.svc.OpenAdding())
		eventually(t, "listed", func() bool { return l.nearby("PC-A").ID != "" })
		l.ok(l.svc.Connect(l.nearby("PC-A").ID)) // a new id each time
		time.Sleep(1200 * time.Millisecond)
	}
	if asked.Load() != 1 || pm.State().Request != "" {
		t.Fatalf("came up %d times", asked.Load())
	}
}
