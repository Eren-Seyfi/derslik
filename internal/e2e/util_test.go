package e2e

import (
	"crypto/sha256"
	"log/slog"
	"strconv"
)

func sha(b []byte) [32]byte { return sha256.Sum256(b) }
func itoa(n int) string     { return strconv.Itoa(n) }

func discard() *slog.Logger { return slog.New(slog.DiscardHandler) }
