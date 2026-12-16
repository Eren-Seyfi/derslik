package student

import "net/netip"

// Broadcast answers are unauthenticated. The limit per computer keeps a single
// one from using up the limit for all.
const (
	maxDials        = 16
	maxDialsPerHost = 2
)

// dialSet is the set of teachers being dialed right now.
type dialSet map[netip.AddrPort]bool

// add reports whether addr may be dialed.
func (s *dialSet) add(addr netip.AddrPort) bool {
	if *s == nil {
		*s = dialSet{}
	}
	same := 0
	for other := range *s {
		if other.Addr() == addr.Addr() {
			same++
		}
	}
	if (*s)[addr] || same >= maxDialsPerHost || len(*s) >= maxDials {
		return false
	}
	(*s)[addr] = true
	return true
}

func (s *dialSet) remove(addr netip.AddrPort) { delete(*s, addr) }
