package pairing

import (
	"github.com/the-sarge/cpace"

	"derslik/internal/identity"
)

// This file is the only user of the PAKE library, so it can be replaced.
//
// Both fingerprints and the TLS channel binding go into the exchange. Someone
// in the middle has to show each side a different certificate, which makes the
// two sides' inputs differ and the exchange fail even with the right code.

type pakeInput struct {
	code       Code
	self, peer identity.Fingerprint
	binding    []byte
}

func (p pakeInput) input() cpace.Input {
	return cpace.Input{
		Password:  []byte(*p.code.secret.value),
		SelfID:    p.self[:],
		PeerID:    p.peer[:],
		Context:   []byte("sinif-pairing-v1:" + p.code.Prefix),
		SessionID: p.binding,
	}
}

type teacherPake struct{ state *cpace.Initiator }

func startPake(p pakeInput) (*teacherPake, []byte, error) {
	s, a, err := cpace.Start(p.input())
	return &teacherPake{s}, a, err
}

// finish proves that the student knows the code and returns our own proof.
func (t *teacherPake) finish(b []byte) ([]byte, error) {
	c, session, err := t.state.Finish(b)
	if err != nil {
		return nil, err
	}
	session.Close() // the key itself is not needed; TLS already protects the channel
	return c, nil
}

func (t *teacherPake) close() { t.state.Close() }

type studentPake struct{ state *cpace.Responder }

func answerPake(p pakeInput, a []byte) (*studentPake, []byte, error) {
	s, b, err := cpace.Respond(p.input(), a)
	return &studentPake{s}, b, err
}

// finish proves that the teacher knows the code.
func (s *studentPake) finish(c []byte) error {
	session, err := s.state.Finish(c)
	if err != nil {
		return err
	}
	return session.Close()
}

func (s *studentPake) close() { s.state.Close() }
