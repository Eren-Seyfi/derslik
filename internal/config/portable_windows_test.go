package config

import (
	"strings"
	"testing"
)

func TestPortableDataDirIsLocalAppData(t *testing.T) {
	dir, err := portableDataDir()
	if err != nil || !strings.HasSuffix(dir, `\AppData\Local\Sinif`) {
		t.Fatalf("got %q, %v", dir, err)
	}
}
