package shell

import (
	"testing"

	"derslik/internal/protocol"
)

func TestStudentName(t *testing.T) {
	n := studentName()
	if !protocol.ValidName(n) {
		t.Fatalf("invalid name %q", n)
	}
	t.Logf("name %q, computer %q", n, hostname())
}
