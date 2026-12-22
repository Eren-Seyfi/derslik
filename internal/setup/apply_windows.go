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
	if s.Installed().Role != config.RoleStudent {
		return errors.New("güncelleme görevi yalnızca öğrenci bilgisayarında çalışır")
	}
	student := filepath.Join(s.data, string(config.RoleStudent))
	staged := filepath.Join(student, config.UpdateInboxDir, config.StagedUpdate)
	if _, err := os.Lstat(staged); errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	result := filepath.Join(student, config.UpdateResult)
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
			WriteResult(result, h.Version, err)
		}
		return err
	}
	// Away from the task's job, so that setup outlives this program.
	cmd := exec.Command(exe, "/S", "/RESULT="+result)
	cmd.Dir = work
	flags := uint32(windows.CREATE_NO_WINDOW | windows.CREATE_NEW_PROCESS_GROUP)
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: flags | windows.CREATE_BREAKAWAY_FROM_JOB}
	if err := cmd.Start(); err != nil {
		cmd = exec.Command(exe, "/S", "/RESULT="+result)
		cmd.Dir = work
		cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: flags}
		if err := cmd.Start(); err != nil {
			WriteResult(result, h.Version, err)
			return err
		}
	}
	return cmd.Process.Release()
}
