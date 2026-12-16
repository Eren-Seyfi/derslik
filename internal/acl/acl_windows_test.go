package acl

import (
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows"
)

func list(t *testing.T, dir string) (names []string) {
	es, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range es {
		names = append(names, e.Name())
	}
	return names
}

// Runs as administrator only.
func TestForeignDirectoryIsNotAdopted(t *testing.T) {
	if !windows.GetCurrentProcessToken().IsElevated() {
		t.Skip("needs administrator rights")
	}
	base := t.TempDir()
	dir := filepath.Join(base, "Sinif", "student")
	if err := Dir(dir); err != nil {
		t.Fatal(err)
	}
	if !ownedByAdmins(dir) {
		t.Skip("this system does not keep owners (Wine)")
	}
	mine := filepath.Join(dir, "identity.json")
	if err := os.WriteFile(mine, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Dir(dir); err != nil || len(list(t, base)) != 1 {
		t.Fatalf("own directory replaced: %v, %v", list(t, base), err)
	}
	if _, err := os.Stat(mine); err != nil {
		t.Fatal(err)
	}

	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		t.Fatal(err)
	}
	if err := windows.SetNamedSecurityInfo(dir, windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION, user.User.Sid, nil, nil, nil); err != nil {
		t.Fatal(err)
	}
	if err := Dir(dir); err != nil {
		t.Fatal(err)
	}
	if n := list(t, dir); len(n) != 0 || !ownedByAdmins(dir) || len(list(t, filepath.Dir(dir))) != 2 {
		t.Fatalf("foreign directory adopted: %v", n)
	}
}
