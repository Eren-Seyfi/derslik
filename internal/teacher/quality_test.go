package teacher

import (
	"testing"
	"time"
)

func TestTuner(t *testing.T) {
	now := time.Now()
	q := newTuner(now)
	run := func(seconds, students, behind int, cost time.Duration) int {
		for range seconds {
			now = now.Add(time.Second)
			q.judge(now, students, behind, cost)
		}
		return q.level
	}
	const fast = 50 * time.Millisecond
	if run(60, 30, 5, fast) != 0 {
		t.Fatal("a few slow students lowered the quality for all")
	}
	if run(2, 30, 20, fast) != 2 || run(20, 30, 20, fast) != len(levels)-1 {
		t.Fatalf("slow network: level %d", q.level)
	}
	if run(9, 30, 0, fast) != len(levels)-1 || run(40, 30, 0, fast) != 0 {
		t.Fatalf("good network: level %d", q.level)
	}
	if run(1, 1, 0, time.Second) != 1 {
		t.Fatal("slow teacher computer ignored")
	}
	// When the better level never works, it is tried less and less often.
	tries := 0
	for range 600 {
		before := q.level
		behind := 0
		if before == 0 {
			behind = 1
		}
		if run(1, 1, behind, fast) < before {
			tries++
		}
	}
	if tries < 3 || tries > 10 {
		t.Fatalf("tried %d times in ten minutes", tries)
	}
}
