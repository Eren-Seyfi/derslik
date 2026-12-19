package teacher

import (
	"time"

	"derslik/internal/protocol"
)

// A moving screen is sent at the first level that computer and network can
// carry. Once it is still, students get the best picture anyway, see sharpen.
type level struct {
	maxWidth, maxHeight int
	quality             int // of the JPEG; zero is lossless
}

var levels = []level{
	{protocol.BroadcastWidth, protocol.BroadcastHeight, 0},
	{protocol.BroadcastWidth, protocol.BroadcastHeight, 90},
	{protocol.BroadcastWidth, protocol.BroadcastHeight, 80},
	{protocol.BroadcastWidth, protocol.BroadcastHeight, 65},
	{1280, 720, 75},
}

const (
	// maxCost per picture still allows four pictures a second.
	maxCost = 250 * time.Millisecond
	// A better level is tried after this long without trouble. The wait doubles
	// whenever the better level turns out to be too much.
	firstHold = 10 * time.Second
	maxHold   = 2 * time.Minute
	tooSoon   = 10 * time.Second
)

// tuner picks the level from what the last second was like.
type tuner struct {
	level  int
	hold   time.Duration
	since  time.Time // no trouble since
	raised time.Time
}

func newTuner(now time.Time) *tuner { return &tuner{hold: firstHold, since: now} }

// judge takes how many students there are, how many of them missed most
// pictures, and how long a picture took to make. A few slow students do not
// count: they skip pictures, and the others keep their quality.
func (t *tuner) judge(now time.Time, students, behind int, cost time.Duration) {
	switch {
	case behind*2 > students || cost > maxCost:
		t.since = now
		if t.level == len(levels)-1 {
			return
		}
		t.level++
		if !t.raised.IsZero() && now.Sub(t.raised) < tooSoon {
			t.hold = min(2*t.hold, maxHold)
		}
	case behind*4 > students:
		t.since = now
	case t.level > 0 && now.Sub(t.since) >= t.hold:
		t.level--
		t.since, t.raised = now, now
	}
}
