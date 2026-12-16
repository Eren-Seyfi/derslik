package e2e

import (
	"crypto/sha256"
	"strconv"
)

func sha(b []byte) [32]byte { return sha256.Sum256(b) }
func itoa(n int) string     { return strconv.Itoa(n) }
