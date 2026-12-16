package student

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"golang.org/x/sys/windows"
)

// Administrators and SYSTEM own and write; users read. "P" cuts off whatever
// the parent directory would pass down.
const (
	dirSDDL  = "O:BAD:P(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)(A;OICI;0x1200a9;;;BU)"
	fileSDDL = "O:BAD:P(A;;FA;;;SY)(A;;FA;;;BA)(A;;FR;;;BU)"
)

// secureDir takes the directory away from whoever may have created it first.
// Any user can create folders under ProgramData, so an existing directory and
// the files in it are not trusted until an administrator owns them.
func secureDir(dir string, files ...string) error {
	for _, d := range []string{filepath.Dir(dir), dir} {
		if err := os.Mkdir(d, 0o700); err != nil && !errors.Is(err, fs.ErrExist) {
			return err
		}
		if err := refuseLink(d); err != nil {
			return err
		}
		if err := apply(d, dirSDDL); err != nil {
			return fmt.Errorf("klasör izinleri ayarlanamadı: %w", err)
		}
	}
	for _, f := range files {
		if _, err := os.Lstat(f); errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if refuseLink(f) != nil || !ownedByAdmins(f) {
			if err := os.Remove(f); err != nil { // planted by a standard user
				return err
			}
			continue
		}
		if err := secureFile(f); err != nil {
			return err
		}
	}
	return nil
}

func secureFile(path string) error { return apply(path, fileSDDL) }

func refuseLink(path string) error {
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	attrs, err := windows.GetFileAttributes(p)
	if err != nil {
		return err
	}
	if attrs&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
		return fmt.Errorf("%s bir bağlantı; güvenli değil", path)
	}
	return nil
}

func apply(path, sddl string) error {
	sd, err := windows.SecurityDescriptorFromString(sddl)
	if err != nil {
		return err
	}
	owner, _, err := sd.Owner()
	if err != nil {
		return err
	}
	dacl, _, err := sd.DACL()
	if err != nil {
		return err
	}
	return windows.SetNamedSecurityInfo(path, windows.SE_FILE_OBJECT,
		windows.OWNER_SECURITY_INFORMATION|windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION,
		owner, nil, dacl, nil)
}

func ownedByAdmins(path string) bool {
	sd, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION)
	if err != nil {
		return false
	}
	owner, _, err := sd.Owner()
	return err == nil && (owner.IsWellKnown(windows.WinBuiltinAdministratorsSid) || owner.IsWellKnown(windows.WinLocalSystemSid))
}
