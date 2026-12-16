package pairing

import (
	"errors"
	"fmt"
	"sync"
	"time"

	"derslik/internal/backoff"
)

const (
	CodeLifetime = 10 * time.Minute
	MaxAttempts  = 5
)

var (
	errBusy    = errors.New("başka bir eşleştirme sürüyor")
	errExpired = errors.New("kodun süresi doldu")
)

// WaitError asks the teacher to wait before the next attempt.
type WaitError struct{ Seconds int }

func (e *WaitError) Error() string {
	return fmt.Sprintf("Çok fazla hatalı deneme. %d saniye sonra yeniden deneyin.", e.Seconds)
}

// Issuer owns the code shown by --pair and limits guesses at it.
type Issuer struct {
	now func() time.Time

	mu       sync.Mutex
	code     Code
	expires  time.Time
	attempts int // against the current code
	failures int // in a row, across codes
	retryAt  time.Time
	busy     bool
}

func NewIssuer(now func() time.Time) *Issuer {
	i := &Issuer{now: now}
	i.rotate()
	return i
}

func (i *Issuer) rotate() {
	i.code, i.attempts, i.expires = newCode(), 0, i.now().Add(CodeLifetime)
}

// Current returns the valid code, replacing it first if it has expired.
func (i *Issuer) Current() (Code, time.Time) {
	i.mu.Lock()
	defer i.mu.Unlock()
	if !i.now().Before(i.expires) {
		i.rotate()
	}
	return i.code, i.expires
}

// Renew retires the code. Attempts that still use it fail.
func (i *Issuer) Renew() {
	i.mu.Lock()
	defer i.mu.Unlock()
	i.rotate()
}

// Failures returns the failed attempts in a row.
func (i *Issuer) Failures() int {
	i.mu.Lock()
	defer i.mu.Unlock()
	if i.busy {
		return max(i.failures-1, 0) // the running attempt is not decided yet
	}
	return i.failures
}

// attempt is one guess in progress.
type attempt struct {
	issuer *Issuer
	code   Code
	done   bool
}

// begin charges an attempt as failed before the peer learns anything. Only
// succeed takes the charge back, so dropping the connection after seeing our
// answer does not give a free guess.
func (i *Issuer) begin() (*attempt, error) {
	i.mu.Lock()
	defer i.mu.Unlock()
	if i.busy {
		return nil, errBusy
	}
	now := i.now()
	if wait := i.retryAt.Sub(now); wait > 0 {
		return nil, &WaitError{int((wait + time.Second - 1) / time.Second)}
	}
	if !now.Before(i.expires) {
		i.rotate()
		return nil, errExpired
	}
	i.busy = true
	i.attempts++
	i.failures++
	i.retryAt = now.Add(backoff.Delay(i.failures))
	return &attempt{issuer: i, code: i.code}, nil
}

// confirm runs store if the code is still valid, then retires the code.
func (a *attempt) confirm(store func() error) error {
	i := a.issuer
	i.mu.Lock()
	defer i.mu.Unlock()
	if a.done || !a.code.equal(i.code) || !i.now().Before(i.expires) {
		return errExpired
	}
	i.failures, i.attempts, i.retryAt = 0, 0, time.Time{}
	if err := store(); err != nil {
		return err
	}
	i.rotate()
	return nil
}

// end releases the attempt and replaces a code that was guessed too often.
func (a *attempt) end() {
	i := a.issuer
	i.mu.Lock()
	defer i.mu.Unlock()
	if a.done {
		return
	}
	a.done, i.busy = true, false
	if i.attempts >= MaxAttempts {
		i.rotate()
	}
}
