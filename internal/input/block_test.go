package input

import "testing"

func TestBlockerDecides(t *testing.T) {
	var b Blocker
	const wmMouseMove, wmLButtonDown, wmMouseWheel = 0x0200, 0x0201, 0x020A
	for _, c := range []struct {
		name         string
		teacher      bool
		up, injected bool
		message      uintptr
		key, mouse   bool // expected to pass
	}{
		{"own press", false, false, false, wmLButtonDown, false, false},
		{"own release", false, true, false, wmLButtonUp, true, true},
		{"injected without control", false, false, true, wmMouseMove, false, false},
		{"teacher in control", true, false, true, wmMouseWheel, true, true},
		{"own input during control", true, false, false, wmMouseMove, false, false},
	} {
		b.AllowTeacher(c.teacher)
		if got := b.passKey(c.up, c.injected); got != c.key {
			t.Errorf("%s: key passes = %v", c.name, got)
		}
		if got := b.passMouse(c.message, c.injected); got != c.mouse {
			t.Errorf("%s: mouse passes = %v", c.name, got)
		}
	}
}
