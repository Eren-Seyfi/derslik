package netguard

import (
	"net/netip"
	"testing"
)

func TestAllows(t *testing.T) {
	for addr, want := range map[string]bool{
		"192.168.1.5": true, "10.200.0.1": true, "172.16.0.1": true, "172.31.255.1": true, "169.254.3.4": true,
		"::ffff:192.168.1.5": true, "172.32.0.1": false, "8.8.8.8": false, "0.0.0.0": false,
		"127.0.0.1": false, "255.255.255.255": false, "fe80::1": false, "::1": false, "100.64.0.1": false,
	} {
		if got := (Policy{}).Allows(netip.MustParseAddr(addr)); got != want {
			t.Errorf("Allows(%s) = %v", addr, got)
		}
	}
	if !(Policy{AllowLoopback: true}).Allows(netip.MustParseAddr("127.0.0.1")) {
		t.Error("loopback not allowed in development")
	}
	for _, s := range []string{"", "ogretmen", "8.8.8.8", "192.168.1", "fe80::1", "192.168.1.5:80"} {
		if _, err := (Policy{}).ParseManual(s); err == nil {
			t.Errorf("ParseManual(%q) accepted", s)
		}
	}
}
