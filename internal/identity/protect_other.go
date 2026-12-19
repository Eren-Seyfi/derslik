//go:build !windows

package identity

// Development only: on Linux the 0600 file mode is the protection.
const (
	machineProtection = "file-mode"
	userProtection    = "file-mode-user"
)

func protect(b []byte) ([]byte, error)       { return b, nil }
func unprotect(b []byte) ([]byte, error)     { return b, nil }
func protectUser(b []byte) ([]byte, error)   { return b, nil }
func unprotectUser(b []byte) ([]byte, error) { return b, nil }
