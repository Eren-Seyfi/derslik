//go:build !windows

package student

import "os"

func secureDir(dir string, _ ...string) error { return os.MkdirAll(dir, 0o700) }
func secureFile(string) error                 { return nil }
