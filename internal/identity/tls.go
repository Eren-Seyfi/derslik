package identity

import (
	"crypto/sha256"
	"crypto/tls"
	"errors"
	"fmt"
	"sync/atomic"
)

var ErrUntrustedPeer = errors.New("karşı tarafın sertifikası eşleşmiyor")

// VerifiedPeer is a peer whose certificate was expected: paired before or, on
// the pairing port, asked for by the teacher.
type VerifiedPeer struct{ Fingerprint Fingerprint }

// Server accepts only clients whose fingerprint expected approves.
func Server(id *Identity, expected func(Fingerprint) bool) (*tls.Config, error) {
	if expected == nil {
		return nil, errors.New("parmak izi denetimi eksik")
	}
	return newConfig(id, func(fp Fingerprint) bool { return expected(fp) })
}

// Client connects only to the given teacher.
func Client(id *Identity, teacher Fingerprint) (*tls.Config, error) {
	if teacher.IsZero() {
		return nil, errors.New("öğretmen parmak izi eksik")
	}
	return newConfig(id, func(fp Fingerprint) bool { return fp == teacher })
}

// WatchVerified returns a copy of cfg for a single client connection, and a
// function that tells whether the server proved its identity on it. Until then
// an error, even a TLS alert, may come from anybody on the network.
//
// VerifyConnection would be too early: it sees the certificate, which anybody
// can copy, before the signature made with its key. Go asks for the client
// certificate only after checking the server's signature and Finished message.
func WatchVerified(cfg *tls.Config) (*tls.Config, func() bool) {
	var ok atomic.Bool
	own := cfg.Certificates[0]
	cfg = cfg.Clone()
	cfg.GetClientCertificate = func(*tls.CertificateRequestInfo) (*tls.Certificate, error) {
		ok.Store(true)
		return &own, nil
	}
	return cfg, ok.Load
}

// newConfig is the only place that sets InsecureSkipVerify. It replaces Go's
// CA check with a mandatory fingerprint check; VerifyConnection runs on every
// handshake. Validity dates are ignored on purpose: lab clocks are often
// wrong and trust comes from the fingerprint.
func newConfig(id *Identity, trusted func(Fingerprint) bool) (*tls.Config, error) {
	if id == nil || id.fp.IsZero() {
		return nil, errors.New("kimlik eksik")
	}
	return &tls.Config{
		MinVersion:             tls.VersionTLS13,
		Certificates:           []tls.Certificate{id.cert},
		ClientAuth:             tls.RequireAnyClientCert,
		SessionTicketsDisabled: true,
		InsecureSkipVerify:     true,
		VerifyConnection: func(cs tls.ConnectionState) error {
			fp, err := peerFingerprint(cs)
			if err != nil {
				return err
			}
			if !trusted(fp) {
				return fmt.Errorf("%w: %s", ErrUntrustedPeer, fp.Short())
			}
			return nil
		},
	}, nil
}

func peerFingerprint(cs tls.ConnectionState) (Fingerprint, error) {
	if len(cs.PeerCertificates) != 1 {
		return Fingerprint{}, errors.New("karşı taraf tek bir sertifika göndermeli")
	}
	return sha256.Sum256(cs.PeerCertificates[0].Raw), nil
}

// Verified reads the peer of a connection, whose handshake already enforced the
// fingerprint. It checks again for callers with a live registry.
func Verified(cs *tls.ConnectionState, expected func(Fingerprint) bool) (VerifiedPeer, error) {
	if cs == nil || !cs.HandshakeComplete {
		return VerifiedPeer{}, errors.New("TLS bağlantısı yok")
	}
	fp, err := peerFingerprint(*cs)
	if err != nil {
		return VerifiedPeer{}, err
	}
	if !expected(fp) {
		return VerifiedPeer{}, ErrUntrustedPeer
	}
	return VerifiedPeer{fp}, nil
}
