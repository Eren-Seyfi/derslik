package shell

import (
	"errors"
	"fmt"
	"os"
	"unsafe"

	"golang.org/x/sys/windows"
)

func messageBox(text string) {
	t, err1 := windows.UTF16PtrFromString(text)
	c, err2 := windows.UTF16PtrFromString("Sınıf")
	if err1 == nil && err2 == nil {
		windows.MessageBox(0, t, c, windows.MB_OK|windows.MB_ICONERROR)
	}
}

func elevated() bool { return windows.GetCurrentProcessToken().IsElevated() }

// runElevated starts this program with administrator rights, after Windows has
// asked the person at the screen. It does not wait for the program to end.
func runElevated(args ...string) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	verb, err1 := windows.UTF16PtrFromString("runas")
	file, err2 := windows.UTF16PtrFromString(exe)
	line, err3 := windows.UTF16PtrFromString(windows.ComposeCommandLine(args))
	if err := errors.Join(err1, err2, err3); err != nil {
		return err
	}
	if err := windows.ShellExecute(0, verb, file, line, nil, windows.SW_SHOWNORMAL); err != nil {
		return fmt.Errorf("yönetici izni verilmedi: %w", err)
	}
	return nil
}

var getWindowDisplayAffinity = windows.NewLazySystemDLL("user32.dll").NewProc("GetWindowDisplayAffinity")

// hiddenFromCapture asks Windows instead of trusting that the request worked.
func hiddenFromCapture(window unsafe.Pointer) bool {
	const monitorOnly, excluded = 0x01, 0x11 // black in captures, or left out
	var affinity uint32
	ok, _, _ := getWindowDisplayAffinity.Call(uintptr(window), uintptr(unsafe.Pointer(&affinity)))
	return ok != 0 && (affinity == monitorOnly || affinity == excluded)
}
