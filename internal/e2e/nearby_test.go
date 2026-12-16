package e2e

import (
	"fmt"
	"net"
	"net/netip"
	"sync/atomic"
	"testing"
	"time"

	"derslik/internal/identity"
	"derslik/internal/student"
	"derslik/internal/teacher"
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

func TestScanAskApprovePair(t *testing.T) {
	l := newLab(t)
	if _, err := l.svc.Nearby(); err == nil {
		t.Fatal("scan while the dialog is closed")
	}
	a, b := l.pupil("PC-A"), l.pupil("PC-B")
	var askedA, askedB atomic.Int64
	pa := l.pairMode(a, func() { askedA.Add(1) })
	pb := l.pairMode(b, func() { askedB.Add(1) })
	pa.SetOpen(false) // an unpaired computer is found without its window
	go pa.Run(t.Context())
	go pb.Run(t.Context())
	l.ok(l.svc.OpenAdding())
	eventually(t, "both listed", func() bool { return l.nearby("PC-A").ID != "" && l.nearby("PC-B").ID != "" })
	if pa.State().Code != "" || askedA.Load() != 0 {
		t.Fatal("code shown without a request")
	}

	// No code can work while the student has not agreed.
	l.ok(l.svc.Connect(l.nearby("PC-B").ID))
	eventually(t, "question", func() bool { return pb.State().Request == "OGRETMEN" })
	if askedB.Load() != 1 || pa.State().Request != "" || pb.State().Code != "" {
		t.Fatalf("asked %d, %+v", askedB.Load(), pb.State())
	}
	pb.Reject()
	eventually(t, "refusal", func() bool { return l.nearby("PC-B").Answer == "rejected" })
	l.ok(l.svc.Connect(l.nearby("PC-B").ID))
	time.Sleep(2500 * time.Millisecond)
	if askedB.Load() != 1 || pb.State().Request != "" {
		t.Fatal("asked again right after a refusal")
	}

	l.ok(l.svc.Connect(l.nearby("PC-A").ID))
	eventually(t, "question", func() bool { return pa.State().Request == "OGRETMEN" })
	if d := l.nearby("PC-A"); !d.Asked || d.Answer != "" || d.Known {
		t.Fatalf("%+v", d)
	}
	pa.Approve()
	eventually(t, "approval", func() bool { return l.nearby("PC-A").Answer == "approved" })
	if len(l.svc.State().Devices) != 0 {
		t.Fatal("approval alone paired the computer")
	}
	r, err := l.svc.AddDevice(pa.State().Code)
	if err != nil || r.Added != "PC-A" || pa.State().PairedName != "OGRETMEN" {
		t.Fatalf("%+v, %v", r, err)
	}
	pa.SetOpen(false)
	l.run(a)
	l.status("PC-A", teacher.StatusOnline)
	eventually(t, "paired computer stops calling", func() bool { return l.nearby("PC-A").ID == "" })
}

// Saving waits for an administrator, longer than any other step.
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
	pm.ShowCode()
	go pm.Run(t.Context())
	l.ok(l.svc.OpenAdding())
	add := func() chan error {
		done := make(chan error, 1)
		code := pm.State().Code
		go func() { _, err := l.svc.AddDevice(code); done <- err }()
		eventually(t, "saving", func() bool { return pm.State().Saving })
		return done
	}
	done := add()
	gate <- net.ErrClosed // refused
	if <-done == nil || len(l.svc.State().Devices) != 0 || pm.State().PairedName != "" {
		t.Fatal("paired without permission")
	}
	done = add()
	time.Sleep(11 * time.Second)
	if pm.State().Code != "" {
		t.Fatal("code shown while saving")
	}
	gate <- nil
	if err := <-done; err != nil || len(l.svc.State().Devices) != 1 {
		t.Fatal(err)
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
		`{"magic":"SINIF","kind":"pair_seek","nonce":"AAAAAAAAAAAAAAAAAAAAAA==","prefix":"K7","student":"00","hostname":"KOTU"}`,
		`{"magic":"SINIF","kind":"pair_seek","nonce":"AAAAAAAAAAAAAAAAAAAAAA==","prefix":"K7","student":"` + identity.Fingerprint{9}.String() + `","hostname":"KOTU\nAD"}`,
		`{"magic":"SINIF","kind":"pair_seek","nonce":"AAAAAAAAAAAAAAAAAAAAAA==","prefix":"K7","student":"` + identity.Fingerprint{9}.String() + `","hostname":"KOTU","answer":"evet"}`,
	} {
		c.Write([]byte(bad))
	}
	for i := range 300 {
		fp := identity.Fingerprint{1, byte(i), byte(i >> 8)}
		fmt.Fprintf(c, `{"magic":"SINIF","kind":"pair_seek","nonce":"AAAAAAAAAAAAAAAAAAAAAA==","prefix":"K7","student":"%s","hostname":"SAHTE"}`, fp)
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

// Closing the window takes the consent back, even in the middle of an attempt.
func TestClosingWindowRevokesConsent(t *testing.T) {
	l := newLab(t)
	a := l.pupil("PC-A")
	pm := l.pairMode(a, func() {})
	go pm.Run(t.Context())
	l.ok(l.svc.OpenAdding())
	pm.ShowCode()
	code := pm.State().Code
	pm.SetOpen(false)
	if pm.State().Code != "" {
		t.Fatal("code still shown")
	}
	if r, err := l.svc.AddDevice(code); err == nil && r.Added != "" {
		t.Fatal("paired with the window closed")
	}
	pm.SetOpen(true)
	pm.ShowCode()
	if pm.State().Code == code {
		t.Fatal("old code is back")
	}
	if rec, _ := a.store.Pairing(); rec != nil {
		t.Fatal("teacher stored")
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
		l.ok(l.svc.Connect(l.nearby("PC-A").ID)) // a new id each time
		time.Sleep(1200 * time.Millisecond)
	}
	if asked.Load() != 1 || pm.State().Request != "" {
		t.Fatalf("came up %d times", asked.Load())
	}
}
