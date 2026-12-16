//go:build !windows

package identity

// Development only: on Linux the 0600 file mode is the protection.
const machineProtection = "file-mode"

func protect(b []byte) ([]byte, error)   { return b, nil }
func unprotect(b []byte) ([]byte, error) { return b, nil }
