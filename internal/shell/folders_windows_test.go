package shell

import "testing"

func TestFolders(t *testing.T) {
	docs, err := documentsDir()
	if err != nil || docs == "" {
		t.Fatalf("documents %q, %v", docs, err)
	}
	free, err := freeSpace(t.TempDir())
	if err != nil || free == 0 {
		t.Fatalf("free %d, %v", free, err)
	}
}
