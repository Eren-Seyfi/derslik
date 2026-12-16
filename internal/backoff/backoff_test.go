package backoff

import (
	"testing"
	"time"
)

func TestDelayGrowsWithinBounds(t *testing.T) {
	if Delay(0) != 0 || Delay(-1) != 0 {
		t.Fatal("no failure must mean no wait")
	}
	if Delay(1) < time.Second {
		t.Fatalf("first failure waits only %v", Delay(1))
	}
	for n := 1; n < 200; n++ {
		if Delay(n+1) < Delay(n) {
			t.Fatalf("delay shrinks between %d and %d failures", n, n+1)
		}
		if Delay(n) > Max {
			t.Fatalf("delay(%d) = %v exceeds %v", n, Delay(n), Max)
		}
	}
}

func TestReconnectStaysBounded(t *testing.T) {
	for n := range 50 {
		if d := Reconnect(n); d < time.Second || d > 38*time.Second {
			t.Fatalf("Reconnect(%d) = %v", n, d)
		}
	}
}
