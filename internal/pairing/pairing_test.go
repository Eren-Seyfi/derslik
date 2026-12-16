package pairing

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/netip"
	"strings"
	"sync"
	"testing"
	"time"

	"derslik/internal/identity"
	"derslik/internal/netguard"
	"derslik/internal/protocol"
	"derslik/internal/transport"
)

func TestCodeFormat(t *testing.T) {
	seen := map[string]bool{}
	for range 2000 {
		c := newCode()
		d := c.Display()
		if len(d) != 7 || d[3] != '-' || strings.ContainsAny(d, "0O1I") {
			t.Fatalf("bad code %q", d)
		}
		back, err := ParseCode(" " + strings.ToLower(d))
		if err != nil || !back.equal(c) {
			t.Fatalf("%q did not survive typing: %v", d, err)
		}
		seen[d] = true
	}
	if len(seen) < 1990 {
		t.Fatalf("only %d distinct codes", len(seen))
	}
	for _, s := range []string{"", "K7M4X", "K7M4XPP", "K7M-4X0", "K7M-4Xi", "K7M-4Xı", "K7M-4Xş", "K7M_4XP"} {
		if _, err := ParseCode(s); err == nil {
			t.Errorf("accepted %q", s)
		}
	}
}

func TestSecretNeverPrints(t *testing.T) {
	c, _ := ParseCode("K7M4XP")
	var log strings.Builder
	slog.New(slog.NewJSONHandler(&log, nil)).Info("x", "code", c, "secret", c.secret)
	slog.New(slog.NewTextHandler(&log, nil)).Info("x", "code", c, "secret", c.secret)
	j, _ := json.Marshal(c)
	out := log.String() + string(j) + fmt.Sprintf("%v %+v %#v %+v %s %q %x %d", c, c, c, pakeInput{code: c}, c.secret, c.secret, c.secret, c.secret)
	if strings.Contains(out, "M4XP") || strings.Contains(out, "4d345850") {
		t.Fatalf("secret leaked: %s", out)
	}
}

type clock struct {
	mu sync.Mutex
	t  time.Time
}

func newClock() *clock                   { return &clock{t: time.Unix(1e9, 0)} }
func (c *clock) now() time.Time          { c.mu.Lock(); defer c.mu.Unlock(); return c.t }
func (c *clock) advance(d time.Duration) { c.mu.Lock(); c.t = c.t.Add(d); c.mu.Unlock() }

func TestIssuerExpiry(t *testing.T) {
	ck := newClock()
	i := NewIssuer(ck.now)
	first, _ := i.Current()
	ck.advance(CodeLifetime - time.Second)
	if c, _ := i.Current(); !c.equal(first) {
		t.Fatal("code changed too early")
	}
	try, err := i.begin()
	if err != nil {
		t.Fatal(err)
	}
	ck.advance(time.Second)
	if err := try.confirm(func() error { t.Fatal("stored with an expired code"); return nil }); !errors.Is(err, errExpired) {
		t.Fatalf("expired code confirmed: %v", err)
	}
	try.end()
	if c, _ := i.Current(); c.equal(first) {
		t.Fatal("expired code still shown")
	}
}

func TestIssuerLimitsGuesses(t *testing.T) {
	ck := newClock()
	i := NewIssuer(ck.now)
	first, _ := i.Current()
	var last time.Duration
	for n := 1; n <= MaxAttempts; n++ {
		if c, _ := i.Current(); !c.equal(first) {
			t.Fatalf("code replaced after %d attempts", n-1)
		}
		try, err := i.begin()
		if err != nil {
			t.Fatal(err)
		}
		if _, err := i.begin(); !errors.Is(err, errBusy) {
			t.Fatalf("parallel attempt: %v", err)
		}
		try.end() // a dropped connection counts as a failure
		_, err = i.begin()
		wait, ok := errors.AsType[*WaitError](err)
		if !ok || time.Duration(wait.Seconds)*time.Second < last {
			t.Fatalf("attempt %d: no growing wait (%v)", n, err)
		}
		last = time.Duration(wait.Seconds) * time.Second
		ck.advance(last)
	}
	if c, _ := i.Current(); c.equal(first) {
		t.Fatal("code survived five failures")
	}
	if i.Failures() != MaxAttempts {
		t.Fatalf("new code reset the wait: %d", i.Failures())
	}
	try, err := i.begin()
	if err != nil {
		t.Fatal(err)
	}
	before, _ := i.Current()
	if err := try.confirm(func() error { return nil }); err != nil {
		t.Fatal(err)
	}
	try.end()
	if c, _ := i.Current(); c.equal(before) || i.Failures() != 0 {
		t.Fatal("success must retire the code and reset failures")
	}
}

// --- whole exchange over real TLS ---

var loopback = netguard.Policy{AllowLoopback: true}

type result struct {
	err  error
	peer identity.Fingerprint
}

func newID(t *testing.T) *identity.Identity {
	id, err := identity.Generate()
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func pairingConfig(t *testing.T, id *identity.Identity) *tls.Config {
	c, err := identity.Pairing(id)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// teacherServer runs the teacher side with code on every connection.
func teacherServer(t *testing.T, id *identity.Identity, code Code) (netip.AddrPort, chan result) {
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	out := make(chan result, 10)
	go transport.Serve(ln, pairingConfig(t, id), loopback, protocol.PairFromStudent,
		func(ctx context.Context, c *transport.Conn, cs *tls.ConnectionState, _ netip.Addr) {
			peer, err := identity.Unverified(cs)
			if err == nil {
				_, err = Greet(ctx, c)
			}
			if err == nil {
				err = Teacher(ctx, c, id.Fingerprint(), peer, code, "OGRETMEN")
			}
			out <- result{err, peer.Fingerprint}
		})
	return netip.MustParseAddrPort(ln.Addr().String()), out
}

func runStudent(t *testing.T, id *identity.Identity, issuer *Issuer, addr netip.AddrPort) (saved identity.Fingerprint, err error) {
	c, cs, err := transport.Dial(t.Context(), addr, pairingConfig(t, id), loopback, protocol.PairFromTeacher)
	if err != nil {
		t.Fatal(err)
	}
	defer c.CloseNow()
	peer, err := identity.Unverified(cs)
	if err != nil {
		t.Fatal(err)
	}
	err = Student{Self: id.Fingerprint(), Hostname: "PC-1", Issuer: issuer,
		Save: func(fp identity.Fingerprint, host string) error { saved = fp; return nil }}.Run(t.Context(), c, peer)
	return saved, err
}

func TestPairing(t *testing.T) {
	teacher, student, issuer := newID(t), newID(t), NewIssuer(time.Now)
	code, _ := issuer.Current()
	addr, out := teacherServer(t, teacher, code)
	saved, err := runStudent(t, student, issuer, addr)
	if err != nil || saved != teacher.Fingerprint() {
		t.Fatalf("student: %v", err)
	}
	if r := <-out; r.err != nil || r.peer != student.Fingerprint() {
		t.Fatalf("teacher: %v", r.err)
	}
	if c, _ := issuer.Current(); c.equal(code) {
		t.Fatal("used code still valid")
	}
}

func TestWrongCode(t *testing.T) {
	teacher, student, issuer := newID(t), newID(t), NewIssuer(time.Now)
	code, _ := issuer.Current()
	wrong := makeCode(code.Prefix + "2222")
	if wrong.equal(code) {
		wrong = makeCode(code.Prefix + "3333")
	}
	addr, out := teacherServer(t, teacher, wrong)
	if saved, err := runStudent(t, student, issuer, addr); err == nil || !saved.IsZero() {
		t.Fatal("student paired with a wrong code")
	}
	if r := <-out; !errors.Is(r.err, ErrWrongCode) {
		t.Fatalf("teacher: %v", r.err)
	}
	if issuer.Failures() != 1 {
		t.Fatalf("failures = %d", issuer.Failures())
	}
	// Straight after a failure the student makes the teacher wait.
	addr, out = teacherServer(t, teacher, code)
	runStudent(t, student, issuer, addr)
	if _, ok := errors.AsType[*WaitError]((<-out).err); !ok {
		t.Fatal("no wait after a wrong code")
	}
}

// The attacker terminates TLS on both sides and relays every byte. Teacher and
// student both use the right code, and pairing must still fail.
func TestManInTheMiddleFailsWithRightCode(t *testing.T) {
	teacher, student, mallory, issuer := newID(t), newID(t), newID(t), NewIssuer(time.Now)
	code, _ := issuer.Current()
	teacherAddr, out := teacherServer(t, teacher, code)

	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go transport.Serve(ln, pairingConfig(t, mallory), loopback, protocol.PairFromStudent,
		func(ctx context.Context, down *transport.Conn, _ *tls.ConnectionState, _ netip.Addr) {
			up, _, err := transport.Dial(ctx, teacherAddr, pairingConfig(t, mallory), loopback, protocol.PairFromTeacher)
			if err != nil {
				return
			}
			defer up.CloseNow()
			go relay(ctx, up, down)
			relay(ctx, down, up)
		})
	saved, err := runStudent(t, student, issuer, netip.MustParseAddrPort(ln.Addr().String()))
	if err == nil || !saved.IsZero() {
		t.Fatal("student paired through a man in the middle")
	}
	if r := <-out; r.err == nil {
		t.Fatal("teacher paired through a man in the middle")
	}
}

func relay(ctx context.Context, from, to *transport.Conn) {
	defer to.CloseNow()
	for {
		m, _, err := from.Recv(ctx)
		if err != nil || to.Send(ctx, m) != nil {
			return
		}
	}
}

// Session messages mean nothing on a pairing connection.
func TestPairingConnectionRefusesSessionMessages(t *testing.T) {
	issuer := NewIssuer(time.Now)
	code, _ := issuer.Current()
	addr, out := teacherServer(t, newID(t), code)
	c, _, err := transport.Dial(t.Context(), addr, pairingConfig(t, newID(t)), loopback, protocol.PairFromTeacher)
	if err != nil {
		t.Fatal(err)
	}
	defer c.CloseNow()
	if err := c.Send(t.Context(), protocol.Hello{Protocol: 1, Hostname: "x"}); err != nil {
		t.Fatal(err)
	}
	if r := <-out; !errors.Is(r.err, protocol.ErrInvalid) {
		t.Fatalf("session message on pairing port: %v", r.err)
	}
}
