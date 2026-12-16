// Package netguard keeps every connection on the local network.
package netguard

import (
	"errors"
	"net"
	"net/netip"

	"derslik/internal/config"
)

// Default ports. Only the teacher listens.
const (
	UDPPort     = 47600
	SessionPort = 47601
	PairingPort = 47602
)

var ErrNotLocal = errors.New("adres yerel ağda değil")

var local = []netip.Prefix{
	netip.MustParsePrefix("10.0.0.0/8"),
	netip.MustParsePrefix("172.16.0.0/12"),
	netip.MustParsePrefix("192.168.0.0/16"),
	netip.MustParsePrefix("169.254.0.0/16"),
}

// Policy decides which addresses may be used. The zero value allows only
// private and link-local IPv4.
type Policy struct{ AllowLoopback bool }

// Default allows loopback only in development builds.
func Default() Policy { return Policy{AllowLoopback: config.DevBuild} }

func (p Policy) Allows(addr netip.Addr) bool {
	addr = addr.Unmap()
	if !addr.Is4() {
		return false
	}
	if addr.IsLoopback() {
		return p.AllowLoopback
	}
	for _, n := range local {
		if n.Contains(addr) {
			return true
		}
	}
	return false
}

// ParseManual reads an address a person typed.
func (p Policy) ParseManual(s string) (netip.Addr, error) {
	addr, err := netip.ParseAddr(s)
	if err != nil || !addr.Is4() {
		return netip.Addr{}, errors.New("geçerli bir IPv4 adresi girin, örneğin 192.168.1.10")
	}
	if !p.Allows(addr) {
		return netip.Addr{}, ErrNotLocal
	}
	return addr, nil
}

// Listener drops connections from outside the local network before TLS starts.
func (p Policy) Listener(ln net.Listener) net.Listener { return guarded{ln, p} }

type guarded struct {
	net.Listener
	policy Policy
}

func (g guarded) Accept() (net.Conn, error) {
	for {
		c, err := g.Listener.Accept()
		if err != nil {
			return nil, err
		}
		if a, ok := c.RemoteAddr().(*net.TCPAddr); ok && g.policy.Allows(a.AddrPort().Addr()) {
			return c, nil
		}
		c.Close()
	}
}
