package acl

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Administrators and SYSTEM own and write; users read. "P" cuts off whatever
// the parent directory would pass down.
const (
	dirSDDL = "O:BAD:P(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)(A;OICI;0x1200a9;;;BU)"
	// Members of Users share the teacher's files, but cannot remove the
	// directory itself and so cannot put something else in its place.
	sharedSDDL = "O:BAD:P(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)(A;;0x1201bf;;;BU)(A;OICIIO;0x1301bf;;;BU)"
	// Users may add a file here once. Nobody but administrators can change or
	// remove it afterwards, not even the user who made it: the entry for OWNER
	// RIGHTS takes away what owners may otherwise do.
	firstSDDL = "O:BAD:P(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)(A;;0x1200ab;;;BU)(A;OIIO;FR;;;BU)(A;OIIO;FR;;;OW)"
	fileSDDL  = "O:BAD:P(A;;FA;;;SY)(A;;FA;;;BA)(A;;FR;;;BU)"
)

// Dir creates dir and its parent, or repairs the ones an earlier setup made. Of the named files, those an administrator does not own are removed.
func Dir(dir string, files ...string) error {
	if err := take(filepath.Dir(dir), dirSDDL); err != nil {
		return err
	}
	return secure(dir, dirSDDL, files)
}

// SharedDir is Dir for a directory whose files every user may change.
func SharedDir(dir string) error {
	if err := take(filepath.Dir(dir), dirSDDL); err != nil {
		return err
	}
	return secure(dir, sharedSDDL, nil)
}

// SharedSubDir is SharedDir for a directory whose parent was secured before.
// It leaves the parent as it is: SharedDir would take back from users the
// parent they share, such as the teacher's folder.
func SharedSubDir(dir string) error { return secure(dir, sharedSDDL, nil) }

// FirstDir makes a directory in which every user can create a file, but not
// change one. Its parent must have been secured before.
func FirstDir(dir string) error { return take(dir, firstSDDL) }

// take leaves dir owned by administrators, with exactly the given access. A
// directory of somebody else is not adopted: its creator may still hold it
// open, and an open handle keeps its rights whatever the new permissions say.
// It is moved aside, and a new one starts with the right permissions.
func take(dir, sddl string) error {
	sd, err := windows.SecurityDescriptorFromString(sddl)
	if err != nil {
		return err
	}
	path, err := windows.UTF16PtrFromString(dir)
	if err != nil {
		return err
	}
	create := func() error {
		sa := windows.SecurityAttributes{SecurityDescriptor: sd}
		sa.Length = uint32(unsafe.Sizeof(sa))
		return windows.CreateDirectory(path, &sa)
	}
	err = create()
	if errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
		var ours bool
		if ours, err = reset(path, sd); err == nil && !ours {
			if err = os.Rename(dir, fmt.Sprintf("%s.yabanci-%d", dir, time.Now().UnixNano())); err == nil {
				err = create()
			}
		}
	}
	if err != nil {
		return fmt.Errorf("%s güvenli hale getirilemedi: %w", dir, err)
	}
	return nil
}

// reset repairs the permissions of an existing directory. It reports false,
// and changes nothing, if this is a link or not an administrator's directory.
// One handle serves the checks and the change, so they mean the same object.
// Nothing is passed on to the contents: users may have put links there.
func reset(path *uint16, sd *windows.SECURITY_DESCRIPTOR) (bool, error) {
	h, err := windows.CreateFile(path, windows.READ_CONTROL|windows.WRITE_DAC|windows.WRITE_OWNER|windows.FILE_READ_ATTRIBUTES,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, nil, windows.OPEN_EXISTING,
		windows.FILE_FLAG_BACKUP_SEMANTICS|windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		return false, err
	}
	defer windows.CloseHandle(h)
	var info windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(h, &info); err != nil {
		return false, err
	}
	const kind = windows.FILE_ATTRIBUTE_REPARSE_POINT | windows.FILE_ATTRIBUTE_DIRECTORY
	now, err := windows.GetSecurityInfo(h, windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION)
	if err != nil {
		return false, err
	}
	if info.FileAttributes&kind != windows.FILE_ATTRIBUTE_DIRECTORY || !adminOwner(now) {
		return false, nil
	}
	return true, windows.SetKernelObjectSecurity(h,
		windows.OWNER_SECURITY_INFORMATION|windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION, sd)
}

func secure(dir, sddl string, files []string) error {
	if err := take(dir, sddl); err != nil {
		return err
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
		if err := File(f); err != nil {
			return err
		}
	}
	return nil
}

// File lets users read path and nobody but administrators change it.
func File(path string) error { return apply(path, fileSDDL) }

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
	return adminOwner(sd)
}

func adminOwner(sd *windows.SECURITY_DESCRIPTOR) bool {
	owner, _, err := sd.Owner()
	return err == nil && owner != nil && (owner.IsWellKnown(windows.WinBuiltinAdministratorsSid) || owner.IsWellKnown(windows.WinLocalSystemSid))
}
