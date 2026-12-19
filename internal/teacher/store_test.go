package teacher

import (
	"net/netip"
	"testing"
	"time"

	"derslik/internal/identity"
)

func TestSeenFollowsTheStudentsName(t *testing.T) {
	dir := t.TempDir()
	s, err := OpenStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	id, err := identity.Generate()
	if err != nil {
		t.Fatal(err)
	}
	fp := id.Fingerprint()
	if _, err := s.Add(fp, "LAB-1 BİL-1"); err != nil {
		t.Fatal(err)
	}
	addr := netip.MustParseAddr("10.0.2.4")
	at := time.Date(2026, 12, 19, 14, 32, 0, 0, time.UTC)
	if err := s.Seen(fp, "LAB-1 BİL-2", addr, at); err != nil {
		t.Fatal(err)
	}
	d, _ := s.Get(fp)
	if d.Name != "LAB-1 BİL-2" || d.Hostname != "LAB-1 BİL-2" || d.Address != addr || !d.SeenAt.Equal(at) {
		t.Fatalf("got %+v", d)
	}

	// A name the teacher gave stays; the end of a connection keeps the address.
	if err := s.Rename(fp, "Pencere kenarı"); err != nil {
		t.Fatal(err)
	}
	if err := s.Seen(fp, "Başkası", addr, at); err != nil {
		t.Fatal(err)
	}
	if err := s.Seen(fp, "", netip.Addr{}, at.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	again, err := OpenStore(dir) // it reached the disk
	if err != nil {
		t.Fatal(err)
	}
	d, _ = again.Get(fp)
	if d.Name != "Pencere kenarı" || d.Hostname != "Başkası" || d.Address != addr || !d.SeenAt.Equal(at.Add(time.Hour)) {
		t.Fatalf("got %+v", d)
	}
	if _, err := s.Add(fp, "Başkası"); err != nil { // pairing again
		t.Fatal(err)
	}
	if d, _ = s.Get(fp); d.Name != "Pencere kenarı" || d.Address != addr {
		t.Fatalf("pairing again lost the name or address: %+v", d)
	}
}
