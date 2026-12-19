package teacher

import (
	"net/netip"
	"testing"
	"time"

	"derslik/internal/discovery"
	"derslik/internal/identity"
	"derslik/internal/protocol"
)

// A laptop with cable and wireless calls from two addresses.
func TestTwoNetworkCards(t *testing.T) {
	n := nearby{seen: map[identity.Fingerprint]*sighting{}, asked: map[identity.Fingerprint]*ask{}}
	q := discovery.Query{Student: identity.Fingerprint{1}, Hostname: "PC", Protocol: protocol.Version}
	a, b := netip.MustParseAddr("192.168.1.7"), netip.MustParseAddr("192.168.1.30")
	for range 3 {
		for _, from := range []netip.Addr{b, a} {
			n.meet(q, from, time.Now())
			if v := n.seen[q.Student]; v.has(a) && v.address() != a {
				t.Fatalf("shown address changes to %v", v.address())
			}
		}
	}
	v := n.seen[q.Student]
	if len(n.seen) != 1 || !v.has(a) || !v.has(b) || v.has(netip.MustParseAddr("192.168.1.8")) {
		t.Fatalf("%+v", v)
	}
	for i := range 50 { // made-up senders
		n.meet(q, netip.AddrFrom4([4]byte{10, 0, 0, byte(i)}), time.Now())
	}
	if len(v.addrs) > maxAddrs {
		t.Fatalf("%d addresses kept", len(v.addrs))
	}
}
