package teacher

import (
	"crypto/rand"
	"errors"
	"net/netip"
	"slices"
	"strings"
	"time"

	"derslik/internal/discovery"
	"derslik/internal/identity"
)

const (
	nearbyFor = 5 * time.Second // students call every second
	maxNearby = 200
)

var errNotNearby = errors.New("Bu bilgisayar artık görünmüyor. Öğrenci bilgisayarında programın açık olduğunu denetleyin.")

// nearby holds the computers that call for a teacher, and the one that was
// asked. Everything here comes from UDP and may be made up. It only decides
// whom to ask; pairing still needs the code.
type nearby struct {
	seen    map[identity.Fingerprint]*sighting
	asked   identity.Fingerprint // zero when nobody was
	request string
	answer  discovery.Answer
}

type sighting struct {
	hostname string
	addr     netip.Addr
	at       time.Time
}

// meet notes a student's call and returns the request to send it, if any.
func (n *nearby) meet(q discovery.Query, from netip.Addr, now time.Time) (request string, asking bool) {
	if q.Student.IsZero() || q.Hostname == "" {
		return "", false
	}
	if n.seen[q.Student] == nil && len(n.seen) >= maxNearby {
		for fp, s := range n.seen {
			if now.Sub(s.at) > nearbyFor {
				delete(n.seen, fp)
			}
		}
		if len(n.seen) >= maxNearby {
			return "", false
		}
	}
	n.seen[q.Student] = &sighting{q.Hostname, from, now}
	if q.Student != n.asked {
		return "", false
	}
	if q.Request == n.request && q.Answer != discovery.AnswerNone {
		n.answer = q.Answer
	}
	return n.request, n.answer != discovery.AnswerRejected
}

// NearbyDevice is one computer in the scan list.
type NearbyDevice struct {
	ID       string `json:"id"`
	Hostname string `json:"hostname"`
	Address  string `json:"address"`
	Known    bool   `json:"known"` // already in the device list
	Asked    bool   `json:"asked"` // the last one Connect was called for
	Answer   string `json:"answer"`
}

func (s *Server) Nearby() ([]NearbyDevice, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.adding == nil {
		return nil, ErrAddingClosed
	}
	n := &s.adding.nearby
	out := []NearbyDevice{}
	for fp, v := range n.seen {
		if time.Since(v.at) > nearbyFor {
			continue
		}
		d := NearbyDevice{ID: fp.String(), Hostname: v.hostname, Address: v.addr.String(), Known: s.store.Has(fp)}
		if fp == n.asked {
			d.Asked, d.Answer = true, string(n.answer)
		}
		out = append(out, d)
	}
	slices.SortFunc(out, func(a, b NearbyDevice) int {
		return strings.Compare(a.Hostname+a.ID, b.Hostname+b.ID)
	})
	return out, nil
}

// Connect asks one student. A new call replaces the one before.
func (s *Server) Connect(fp identity.Fingerprint) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.adding == nil {
		return ErrAddingClosed
	}
	n := &s.adding.nearby
	if v := n.seen[fp]; v == nil || time.Since(v.at) > nearbyFor {
		return errNotNearby
	}
	n.asked, n.request, n.answer = fp, rand.Text(), discovery.AnswerNone
	return nil
}
