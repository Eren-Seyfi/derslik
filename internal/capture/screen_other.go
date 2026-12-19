//go:build !windows

package capture

// New returns the test pattern: only Windows has a real capturer.
func New() Capturer        { return NewFake(1920, 1080) }
func NewTeacher() Capturer { return New() }
