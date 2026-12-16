//go:build !windows

package config

func defaultDataDir() (string, error) { return "/var/lib/sinif", nil }
