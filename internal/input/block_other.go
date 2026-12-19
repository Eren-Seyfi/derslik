//go:build !windows

package input

// blockImpl does nothing outside Windows: development builds only show the
// notice.
type blockImpl struct{}

// Start holds input back until Stop.
func (b *Blocker) Start() error { return nil }

// Stop lets input through again.
func (b *Blocker) Stop() {}
