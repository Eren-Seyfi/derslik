package shell

import (
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"

	"derslik/internal/config"
	"derslik/internal/release"
	"derslik/internal/setup"
)

// applyUpdate is `--apply-update`, run by the update task as SYSTEM.
func applyUpdate(opts config.Options) error {
	key, ok := release.Key()
	switch {
	case opts.Portable:
		return errors.New("Taşınabilir sürüm uzaktan güncellenmez.")
	case !elevated():
		return errors.New("Bu adım yönetici izni gerektirir.")
	case !ok:
		return errors.New("Bu sürüm güncelleme dosyası almıyor.")
	}
	return setup.ApplyUpdate(key, releaseMode())
}

// startUpdateTask asks the update task to install what the student program
// left for it. The task runs as SYSTEM; this program only starts it.
func startUpdateTask() error {
	dir, err := windows.GetSystemDirectory()
	if err != nil {
		return err
	}
	cmd := exec.Command(filepath.Join(dir, "schtasks.exe"), "/Run", "/TN", "SinifGuncelle")
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NO_WINDOW}
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("SinifGuncelle görevi çalışmadı (%w)", err)
	}
	return nil
}

// startElevated runs exe with administrator rights after Windows has asked the
// person at the screen. It does not wait: setup closes this program.
func startElevated(exe string) error {
	verb, err1 := windows.UTF16PtrFromString("runas")
	file, err2 := windows.UTF16PtrFromString(exe)
	dir, err3 := windows.UTF16PtrFromString(filepath.Dir(exe))
	if err := errors.Join(err1, err2, err3); err != nil {
		return err
	}
	const noAsync = 0x100
	info := shellExecuteInfo{mask: noAsync, verb: verb, file: file, directory: dir, show: windows.SW_SHOWNORMAL}
	info.size = uint32(unsafe.Sizeof(info))
	if ok, _, err := shellExecuteEx.Call(uintptr(unsafe.Pointer(&info))); ok == 0 {
		return fmt.Errorf("yönetici izni verilmedi: %w", err)
	}
	return nil
}
