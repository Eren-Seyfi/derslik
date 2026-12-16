package shell

import (
	"errors"
	"os"

	"golang.org/x/sys/windows"
)

func messageBox(text string) {
	t, err1 := windows.UTF16PtrFromString(text)
	c, err2 := windows.UTF16PtrFromString("Sınıf")
	if err1 == nil && err2 == nil {
		windows.MessageBox(0, t, c, windows.MB_OK|windows.MB_ICONERROR)
	}
}

// ensureElevated restarts --pair through UAC when it lacks administrator rights.
func ensureElevated() (restarted bool, err error) {
	if windows.GetCurrentProcessToken().IsElevated() {
		return false, nil
	}
	exe, err := os.Executable()
	if err != nil {
		return false, err
	}
	verb, err1 := windows.UTF16PtrFromString("runas")
	file, err2 := windows.UTF16PtrFromString(exe)
	args, err3 := windows.UTF16PtrFromString(windows.ComposeCommandLine(os.Args[1:]))
	if err := errors.Join(err1, err2, err3); err != nil {
		return false, err
	}
	if err := windows.ShellExecute(0, verb, file, args, nil, windows.SW_SHOWNORMAL); err != nil {
		return false, errors.New("Eşleştirme için yönetici izni gerekiyor.")
	}
	return true, nil
}
