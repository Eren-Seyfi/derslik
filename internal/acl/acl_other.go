//go:build !windows

package acl

import "os"

func Dir(dir string, _ ...string) error { return os.MkdirAll(dir, 0o700) }
func SharedDir(dir string) error        { return os.MkdirAll(dir, 0o700) }
func SharedSubDir(dir string) error     { return os.MkdirAll(dir, 0o700) }
func FirstDir(dir string) error         { return os.MkdirAll(dir, 0o700) }
func File(string) error                 { return nil }
