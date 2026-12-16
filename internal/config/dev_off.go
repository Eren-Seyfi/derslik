//go:build !sinifdev

package config

// DevBuild is off unless the sinifdev tag is given, so a plain build is safe.
const DevBuild = false
