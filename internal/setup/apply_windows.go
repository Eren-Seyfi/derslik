package setup

import (
	"crypto/ed25519"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"

	"golang.org/x/sys/windows"

	"derslik/internal/acl"
	"derslik/internal/config"
)

// ApplyUpdate is sinif.exe --apply-update, run by the update task as SYSTEM.
// Without a staged update it does nothing. Otherwise it checks a copy and
// starts its setup program, which ends this program too, so it does not wait
// for it: setup writes the result itself.
func ApplyUpdate(key ed25519.PublicKey, mode string) error {
	s, err := New(nil)
	if err != nil {
		return err
	}
	role := s.Installed().Role
	if role == "" {
		return errors.New("program kurulu değil")
	}
	staged, result, reopen := updatePaths(s.data, role)
	if _, err := os.Lstat(staged); errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	args := []string{"/S", "/RESULT=" + result}
	if reopen {
		args = append(args, "/AC")
	}
	work := filepath.Join(s.data, UpdateWorkDir)
	if err := acl.Dir(work); err != nil {
		os.Remove(staged)
		return err
	}
	h, exe, err := Stage(staged, work, key, config.Version, mode)
	if err != nil {
		// Only a signed file's version is worth telling the teacher; nothing of
		// an unsigned one is believed.
		if h.Version != "" {
			writeResult(result, h.Version, err)
		}
		return err
	}
	// Away from the task's job, so that setup outlives this program.
	cmd := exec.Command(exe, args...)
	cmd.Dir = work
	flags := uint32(windows.CREATE_NO_WINDOW | windows.CREATE_NEW_PROCESS_GROUP)
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: flags | windows.CREATE_BREAKAWAY_FROM_JOB}
	if err := cmd.Start(); err != nil {
		cmd = exec.Command(exe, args...)
		cmd.Dir = work
		cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: flags}
		if err := cmd.Start(); err != nil {
			writeResult(result, h.Version, err)
			return err
		}
	}
	return cmd.Process.Release()
}

// writeResult is WriteResult that leaves people only reading the file: in the
// teacher's case it lies in the data folder, beside role.json.
func writeResult(path, version string, failure error) {
	if WriteResult(path, version, failure) == nil {
		acl.File(path)
	}
}
