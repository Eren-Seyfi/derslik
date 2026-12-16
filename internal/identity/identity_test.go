package identity

import (
	"bytes"
	"crypto/tls"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func newID(t testing.TB) *Identity {
	t.Helper()
	id, err := Generate()
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func must(t testing.TB, c *tls.Config, err error) *tls.Config {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// handshake runs both ends plus one byte from the server, because in TLS 1.3 a
// client only learns about a rejected certificate on its first read.
func handshake(t *testing.T, server, client *tls.Config) (srv, cli *tls.Conn, srvErr, cliErr error) {
	t.Helper()
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	dialed, err := net.Dial("tcp4", ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	accepted, err := ln.Accept()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { dialed.Close(); accepted.Close() })
	deadline := time.Now().Add(5 * time.Second)
	dialed.SetDeadline(deadline)
	accepted.SetDeadline(deadline)

	srv, cli = tls.Server(accepted, server), tls.Client(dialed, client)
	done := make(chan error, 1)
	go func() {
		err := srv.Handshake()
		if err == nil {
			_, err = srv.Write([]byte{1})
		}
		done <- err
	}()
	if cliErr = cli.Handshake(); cliErr == nil {
		_, cliErr = cli.Read(make([]byte, 1))
	}
	return srv, cli, <-done, cliErr
}

func TestSessionPinning(t *testing.T) {
	teacher, student, stranger := newID(t), newID(t), newID(t)
	paired := func(fp Fingerprint) bool { return fp == student.Fingerprint() }
	server := func(id *Identity) *tls.Config { c, err := SessionServer(id, paired); return must(t, c, err) }
	client := func(id *Identity) *tls.Config {
		c, err := SessionClient(id, teacher.Fingerprint())
		return must(t, c, err)
	}

	if _, _, s, c := handshake(t, server(teacher), client(student)); s != nil || c != nil {
		t.Fatalf("paired devices rejected: %v, %v", s, c)
	}
	if _, _, s, c := handshake(t, server(teacher), client(stranger)); !errors.Is(s, ErrUntrustedPeer) || c == nil {
		t.Fatalf("unpaired or changed student certificate: %v, %v", s, c)
	}
	if _, _, _, c := handshake(t, server(stranger), client(student)); !errors.Is(c, ErrUntrustedPeer) {
		t.Fatalf("changed teacher certificate: %v", c)
	}

	anonymous := client(student)
	anonymous.Certificates = nil
	if _, _, s, _ := handshake(t, server(teacher), anonymous); s == nil {
		t.Fatal("client without certificate accepted")
	}
	old := client(student)
	old.MinVersion, old.MaxVersion = tls.VersionTLS12, tls.VersionTLS12
	if _, _, s, _ := handshake(t, server(teacher), old); s == nil {
		t.Fatal("TLS 1.2 accepted")
	}
}

func TestConfigsNeedAFingerprint(t *testing.T) {
	id := newID(t)
	if _, err := SessionClient(id, Fingerprint{}); err == nil {
		t.Fatal("empty teacher fingerprint accepted")
	}
	if _, err := SessionServer(id, nil); err == nil {
		t.Fatal("missing pairing check accepted")
	}
	if _, err := Pairing(nil); err == nil {
		t.Fatal("missing identity accepted")
	}
}

func TestBindingIsSharedAndUnique(t *testing.T) {
	a, b := newID(t), newID(t)
	var seen [][]byte
	for range 2 {
		ca, errA := Pairing(a)
		cb, errB := Pairing(b)
		srv, cli, s, c := handshake(t, must(t, ca, errA), must(t, cb, errB))
		if s != nil || c != nil {
			t.Fatal(s, c)
		}
		ss, cs := srv.ConnectionState(), cli.ConnectionState()
		p1, err1 := Unverified(&ss)
		p2, err2 := Unverified(&cs)
		if err1 != nil || err2 != nil {
			t.Fatal(err1, err2)
		}
		if p1.Fingerprint != b.Fingerprint() || p2.Fingerprint != a.Fingerprint() || !bytes.Equal(p1.Binding, p2.Binding) {
			t.Fatal("both ends must see each other and the same binding")
		}
		seen = append(seen, p1.Binding)
	}
	if bytes.Equal(seen[0], seen[1]) {
		t.Fatal("binding repeated across connections")
	}
}

// Only newConfig may turn off Go's own verification.
func TestInsecureSkipVerifyHasOneHome(t *testing.T) {
	count := 0
	err := filepath.WalkDir("../..", func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && d.Name() == "node_modules" {
			return filepath.SkipDir
		}
		if filepath.Ext(path) != ".go" || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		src, err := os.ReadFile(path)
		if n := bytes.Count(src, []byte("InsecureSkipVerify:")) + bytes.Count(src, []byte(".InsecureSkipVerify")); n > 0 {
			if filepath.ToSlash(path) != "../../internal/identity/tls.go" {
				t.Errorf("InsecureSkipVerify used in %s", path)
			}
			count += n
		}
		return err
	})
	if err != nil || count != 1 {
		t.Fatalf("found %d uses, %v", count, err)
	}
}

func TestMachineIdentityPersists(t *testing.T) {
	path := filepath.Join(t.TempDir(), "identity.json")
	a, err := LoadOrCreateMachine(path)
	if err != nil {
		t.Fatal(err)
	}
	b, err := LoadOrCreateMachine(path)
	if err != nil || a.Fingerprint() != b.Fingerprint() {
		t.Fatalf("identity changed: %v", err)
	}
	os.WriteFile(path, []byte("{"), 0o600)
	if _, err := LoadOrCreateMachine(path); err == nil {
		t.Fatal("damaged identity silently replaced")
	}
}

func TestVault(t *testing.T) {
	path := filepath.Join(t.TempDir(), "identity.json")
	id := newID(t)
	if err := SaveVault(path, id, "kısa"); !errors.Is(err, ErrWeakPassword) {
		t.Fatalf("weak password: %v", err)
	}
	const pw = "doğru-parola"
	if err := SaveVault(path, id, pw); err != nil {
		t.Fatal(err)
	}
	if got, err := OpenVault(path, pw); err != nil || got.Fingerprint() != id.Fingerprint() {
		t.Fatalf("open: %v", err)
	}
	if _, err := OpenVault(path, "yanlış-parola"); !errors.Is(err, ErrWrongPassword) {
		t.Fatalf("wrong password: %v", err)
	}
	data, _ := os.ReadFile(path)
	if bytes.Contains(data, id.seed()) || bytes.Contains(data, []byte(pw)) {
		t.Fatal("secret stored in the clear")
	}
	// Settings are authenticated and bounded.
	if err := os.WriteFile(path, bytes.Replace(data, []byte(`"time": 3`), []byte(`"time": 1`), 1), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenVault(path, pw); err == nil {
		t.Fatal("changed KDF settings accepted")
	}
	os.WriteFile(path, bytes.Replace(data, []byte(`"memoryKB": 65536`), []byte(`"memoryKB": 4000000000`), 1), 0o600)
	if _, err := OpenVault(path, pw); err == nil {
		t.Fatal("absurd memory setting accepted")
	}
}

// Certificates are public. Only the signature made with the private key shows
// that the teacher itself is talking.
func TestCopiedCertificateProvesNothing(t *testing.T) {
	teacher, student, thief := newID(t), newID(t), newID(t)
	run := func(server *Identity, paired bool) (verified bool, err error) {
		scfg, err := SessionServer(server, func(Fingerprint) bool { return paired })
		must(t, scfg, err)
		ccfg, err := SessionClient(student, teacher.Fingerprint())
		ccfg, proven := WatchVerified(must(t, ccfg, err))
		_, _, _, err = handshake(t, scfg, ccfg)
		return proven(), err
	}
	copied := &Identity{cert: teacher.cert, fp: teacher.fp}
	copied.cert.PrivateKey = thief.cert.PrivateKey

	if ok, err := run(copied, true); ok || err == nil {
		t.Fatalf("copied certificate: verified %v, %v", ok, err)
	}
	if ok, err := run(teacher, false); !ok || err == nil {
		t.Fatalf("real refusal: verified %v, %v", ok, err)
	}
	if ok, err := run(teacher, true); !ok || err != nil {
		t.Fatalf("paired: verified %v, %v", ok, err)
	}
}
