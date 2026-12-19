//go:build !windows

package config

import "os"

func defaultDataDir() (string, error) { return "/var/lib/sinif", nil }

func portableDataDir() (string, error) {
	dir, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	return dir + "/sinif", nil
}
