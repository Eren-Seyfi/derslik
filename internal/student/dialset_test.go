package student

import (
	"net/netip"
	"testing"
)

func TestOneHostCannotUseUpTheDials(t *testing.T) {
	at := func(host, port int) netip.AddrPort {
		return netip.AddrPortFrom(netip.AddrFrom4([4]byte{10, 0, 0, byte(host)}), uint16(port))
	}
	var s dialSet
	for port := 1; port <= 100; port++ {
		s.add(at(1, port))
	}
	if len(s) != maxDialsPerHost {
		t.Fatalf("one host got %d dials", len(s))
	}
	if !s.add(at(2, 1)) || s.add(at(2, 1)) {
		t.Fatal("another host must get exactly one dial per port")
	}
	for host := 3; host <= 100; host++ {
		s.add(at(host, 1))
	}
	if len(s) != maxDials {
		t.Fatalf("%d dials in total", len(s))
	}
	s.remove(at(2, 1))
	if !s.add(at(200, 1)) {
		t.Fatal("a finished dial must free its place")
	}
}
