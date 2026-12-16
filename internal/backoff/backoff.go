// Package backoff computes growing waits for failed logins, pairing attempts
// and reconnects.
package backoff

import (
	"math/rand/v2"
	"time"
)

// Max is the longest wait Delay returns.
const Max = 60 * time.Second

// Delay returns how long to wait after the given number of consecutive
// failures: 1s, 2s, 4s ... up to Max.
func Delay(failures int) time.Duration {
	if failures <= 0 {
		return 0
	}
	if failures > 6 {
		return Max
	}
	return time.Second << (failures - 1)
}

// Reconnect is Delay capped at 30s with up to 25% jitter, so a whole lab that
// lost its teacher does not reconnect in the same instant.
func Reconnect(failures int) time.Duration {
	d := min(Delay(max(failures, 1)), 30*time.Second)
	return d + time.Duration(rand.Int64N(int64(d/4)+1))
}
