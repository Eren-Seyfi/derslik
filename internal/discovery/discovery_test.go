package discovery

import (
	"context"
	"encoding/json"
	"net"
	"net/netip"
	"strings"
	"testing"
	"time"

	"derslik/internal/identity"
	"derslik/internal/netguard"
	"derslik/internal/protocol"
)

var (
	loop  = netip.MustParseAddr("127.0.0.1")
	pupil = Query{Student: identity.Fingerprint{7}, Hostname: "PC-7"}
)

func listen(t *testing.T) (*net.UDPConn, uint16) {
	c, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	return c, uint16(c.LocalAddr().(*net.UDPAddr).Port)
}

func seek(t *testing.T, port uint16, p netguard.Policy, q Query) (netip.AddrPort, bool) {
	ctx, cancel := context.WithTimeout(t.Context(), 500*time.Millisecond)
	defer cancel()
	var got netip.AddrPort
	s := Seeker{Port: port, Policy: p, Targets: func() []netip.Addr { return []netip.Addr{loop} }}
	s.Seek(ctx, q, 100*time.Millisecond, func(a netip.AddrPort, _ Reply) { got = a; cancel() })
	return got, got.IsValid()
}

func TestSeek(t *testing.T) {
	dev := netguard.Policy{AllowLoopback: true}
	teacher := identity.Fingerprint{1}
	conn, port := listen(t)
	go Responder{conn, dev, func(q Query, _ netip.Addr) (Reply, bool) {
		return Reply{Port: 4242, Request: strings.Repeat("A", 26), Teacher: teacher, Hostname: "OGRETMEN"},
			q.Teacher == teacher || (q.Student == pupil.Student && q.Hostname == pupil.Hostname && q.Protocol == protocol.Version)
	}}.Run()

	want := netip.AddrPortFrom(loop, 4242)
	for _, q := range []Query{pupil, {Teacher: teacher}} {
		if got, ok := seek(t, port, dev, q); !ok || got != want {
			t.Errorf("%+v: got %v", q, got)
		}
	}
	for _, q := range []Query{{Student: identity.Fingerprint{9}, Hostname: "PC"}, {Student: pupil.Student}, {Teacher: identity.Fingerprint{2}}} {
		if got, ok := seek(t, port, dev, q); ok {
			t.Errorf("%+v answered by %v", q, got)
		}
	}
	if got, ok := seek(t, port, netguard.Policy{}, pupil); ok {
		t.Errorf("reply from a disallowed address accepted: %v", got)
	}
}

func TestWrongNonceIsIgnored(t *testing.T) {
	conn, port := listen(t)
	go func() {
		buf := make([]byte, maxPacket)
		for {
			_, from, err := conn.ReadFromUDPAddrPort(buf)
			if err != nil {
				return
			}
			b, _ := json.Marshal(packet{Magic: magic, Kind: kindPairRequest, Nonce: make([]byte, 16), Port: 1, Teacher: &pupil.Student, Hostname: "X", Request: strings.Repeat("A", 26)})
			conn.WriteToUDPAddrPort(b, from)
		}
	}()
	if got, ok := seek(t, port, netguard.Policy{AllowLoopback: true}, pupil); ok {
		t.Fatalf("accepted %v", got)
	}
}

func TestParseRejects(t *testing.T) {
	big, _ := json.Marshal(packet{Magic: magic, Nonce: make([]byte, 16), Hostname: strings.Repeat("a", maxPacket)})
	for _, b := range [][]byte{nil, []byte("{"), []byte(`{"magic":"X"}`), big} {
		if _, ok := parse(b); ok {
			t.Errorf("accepted %.40q", b)
		}
	}
}

func TestBroadcastAddress(t *testing.T) {
	for in, want := range map[string]string{
		"192.168.1.7/24": "192.168.1.255", "10.1.2.3/8": "10.255.255.255", "172.16.5.9/20": "172.16.15.255",
	} {
		p := netip.MustParsePrefix(in)
		if got := broadcast(p.Addr(), p.Bits()); got.String() != want {
			t.Errorf("%s: %v", in, got)
		}
	}
}
