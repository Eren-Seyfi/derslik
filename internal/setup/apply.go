package setup

import (
	"crypto/ed25519"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"derslik/internal/config"
	"derslik/internal/protocol"
	"derslik/internal/release"
)

// InstallerName is the setup program taken out of an update file.
const InstallerName = "SinifKurulum.exe"

// updateCopy is the update file's copy in the work folder.
const updateCopy = "guncelleme" + release.Extension

// Stage takes the update the student program left at staged, in a folder
// every user may write, and prepares it in work, which only administrators
// may write. The copy is checked, not the original, which its user could
// change after the check. staged is always removed. It returns the setup
// program to run; whatever goes wrong leaves work without one.
func Stage(staged, work string, key ed25519.PublicKey, installed, mode string) (h release.Header, installer string, err error) {
	root, err := os.OpenRoot(filepath.Dir(staged))
	if err != nil {
		return h, "", err
	}
	defer root.Close()
	name := filepath.Base(staged)
	// Only this one name goes, and a link goes rather than its target.
	defer root.Remove(name)

	copyPath, installer := filepath.Join(work, updateCopy), filepath.Join(work, InstallerName)
	for _, p := range []string{copyPath, installer, installer + ".tmp"} {
		if err := os.Remove(p); err != nil && !errors.Is(err, os.ErrNotExist) {
			return h, "", err
		}
	}
	defer os.Remove(copyPath)
	defer func() {
		if err != nil {
			os.Remove(installer + ".tmp")
			os.Remove(installer)
		}
	}()

	size, err := copyStaged(root, name, copyPath)
	if err != nil {
		return h, "", err
	}
	f, err := os.Open(copyPath)
	if err != nil {
		return h, "", err
	}
	defer f.Close()
	h, body, err := release.Verify(f, size, key)
	if err != nil {
		return h, "", err
	}
	if err := release.Check(h, installed, mode); err != nil {
		return h, "", err
	}
	out, err := os.OpenFile(installer+".tmp", os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o755)
	if err != nil {
		return h, "", err
	}
	_, err = io.Copy(out, body)
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(installer+".tmp", installer)
	}
	return h, installer, err
}

// copyStaged copies a plain file of a sensible size. root keeps links from
// leading out of the student's folder.
func copyStaged(root *os.Root, name, to string) (int64, error) {
	fi, err := root.Lstat(name)
	if err != nil {
		return 0, err
	}
	if !fi.Mode().IsRegular() || fi.Size() <= 0 || fi.Size() > release.MaxSize {
		return 0, release.ErrFormat
	}
	in, err := root.Open(name)
	if err != nil {
		return 0, err
	}
	defer in.Close()
	if fi, err = in.Stat(); err != nil {
		return 0, err
	}
	if !fi.Mode().IsRegular() || fi.Size() <= 0 || fi.Size() > release.MaxSize {
		return 0, release.ErrFormat
	}
	out, err := os.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return 0, err
	}
	n, err := io.Copy(out, io.LimitReader(in, fi.Size()))
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err == nil && n != fi.Size() {
		err = fmt.Errorf("%w: dosya kopyalanırken kısaldı", release.ErrFormat)
	}
	return n, err
}

// updatePaths says where the program of role leaves an update for the update
// task, where setup writes how it went, and whether setup opens the program
// again. The teacher folder is everybody's, so the teacher's result goes to the
// data folder, which only administrators write.
func updatePaths(data string, role config.Role) (inbox, result string, reopen bool) {
	inbox = filepath.Join(data, string(role), config.UpdateInboxDir, config.StagedUpdate)
	if role == config.RoleTeacher {
		return inbox, filepath.Join(data, config.UpdateResult), true
	}
	return inbox, filepath.Join(data, string(role), config.UpdateResult), false
}

// WriteResult records how an update to version ended, for the student
// program to tell the teacher.
func WriteResult(path, version string, failure error) error {
	o := protocol.UpdateOutcome{Version: version, At: time.Now().UTC()}
	if failure != nil {
		o.Error = protocol.ShortReason(failure.Error())
	}
	return config.WriteJSON(path, o)
}
