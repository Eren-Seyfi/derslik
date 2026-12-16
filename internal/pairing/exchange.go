package pairing

import (
	"context"
	"errors"
	"time"

	"derslik/internal/identity"
	"derslik/internal/protocol"
	"derslik/internal/transport"
)

const (
	stepTimeout = 5 * time.Second
	// SaveLimit is how long the student may take to store the teacher. It covers
	// the administrator prompt, which Windows itself gives up after two
	// minutes, and the question after it.
	SaveLimit   = 200 * time.Second
	saveTimeout = SaveLimit + 10*time.Second
	// chooseTimeout is how long a student waits while the teacher picks one of
	// several computers with the same prefix.
	chooseTimeout = 3 * time.Minute
)

var (
	ErrWrongCode  = errors.New("Kod hatalı. Öğrenci ekranındaki kodu yeniden girin.")
	ErrIncomplete = errors.New("Eşleştirme tamamlanmadı. Öğrenci ekranındaki yeni kodla tekrar deneyin.")
	ErrVersion    = errors.New("Sürümler farklı. İki bilgisayarda da aynı sürümü kurun.")
)

// Student is the --pair side of one connection.
type Student struct {
	Self     identity.Fingerprint
	Hostname string
	Issuer   *Issuer
	// Save stores the teacher. It runs only after the code was proven.
	Save func(teacher identity.Fingerprint, hostname string) error
}

// Run answers one teacher and returns nil once the pairing is stored.
func (s Student) Run(ctx context.Context, c *transport.Conn, peer identity.UnverifiedPeer) error {
	code, _ := s.Issuer.Current()
	if err := c.Send(ctx, protocol.PairHello{Protocol: protocol.Version, Hostname: s.Hostname, Prefix: code.Prefix}); err != nil {
		return err
	}
	cctx, cancel := context.WithTimeout(ctx, chooseTimeout)
	defer cancel()
	a, err := transport.RecvMessage[protocol.PakeA](cctx, c)
	if err != nil {
		return err
	}

	try, err := s.Issuer.begin()
	if err != nil {
		if wait, ok := errors.AsType[*WaitError](err); ok {
			c.Send(ctx, protocol.PairWait{Seconds: wait.Seconds})
		}
		return err
	}
	defer try.end()
	pake, b, err := answerPake(pakeInput{try.code, s.Self, peer.Fingerprint, peer.Binding}, a.Data)
	if err != nil {
		return err
	}
	defer pake.close()
	if err := c.Send(ctx, protocol.PakeB{Data: b}); err != nil {
		return err
	}
	sctx, cancelStep := context.WithTimeout(ctx, stepTimeout)
	defer cancelStep()
	proof, err := transport.RecvMessage[protocol.PakeC](sctx, c)
	if err != nil {
		return err
	}
	if err := pake.finish(proof.Data); err != nil {
		return ErrWrongCode
	}
	if err := try.confirm(func() error { return s.Save(peer.Fingerprint, a.Hostname) }); err != nil {
		return err
	}
	// The pairing is stored here; a lost goodbye is the teacher's problem to report.
	c.Send(ctx, protocol.PairDone{})
	return nil
}

// Greet reads the first message of a student that wants to be paired.
func Greet(ctx context.Context, c *transport.Conn) (protocol.PairHello, error) {
	ctx, cancel := context.WithTimeout(ctx, stepTimeout)
	defer cancel()
	hello, err := transport.RecvMessage[protocol.PairHello](ctx, c)
	if err == nil && hello.Protocol != protocol.Version {
		return hello, ErrVersion
	}
	return hello, err
}

// Teacher proves the typed code to one student. On nil the student has stored
// us and its fingerprint may be stored.
func Teacher(ctx context.Context, c *transport.Conn, self identity.Fingerprint, peer identity.UnverifiedPeer, code Code, hostname string) error {
	pake, a, err := startPake(pakeInput{code, self, peer.Fingerprint, peer.Binding})
	if err != nil {
		return err
	}
	defer pake.close()
	whole := ctx
	ctx, cancel := context.WithTimeout(ctx, 2*stepTimeout)
	defer cancel()
	if err := c.Send(ctx, protocol.PakeA{Data: a, Hostname: hostname}); err != nil {
		return ErrIncomplete
	}
	m, _, err := c.Recv(ctx)
	if err != nil {
		return ErrIncomplete
	}
	switch m := m.(type) {
	case protocol.PairWait:
		return &WaitError{max(m.Seconds, 1)}
	case protocol.PakeB:
		proof, err := pake.finish(m.Data)
		if err != nil {
			return ErrWrongCode // nothing is sent: the student only sees a lost connection
		}
		if err := c.Send(ctx, protocol.PakeC{Data: proof}); err != nil {
			return ErrIncomplete
		}
	default:
		return ErrIncomplete
	}
	sctx, cancelSave := context.WithTimeout(whole, saveTimeout)
	defer cancelSave()
	if _, err := transport.RecvMessage[protocol.PairDone](sctx, c); err != nil {
		return ErrIncomplete
	}
	return nil
}
