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

// confirm asks above all other windows; "no" is the default.
func confirm(text string) bool {
	t, err1 := windows.UTF16PtrFromString(text)
	c, err2 := windows.UTF16PtrFromString("Sınıf: öğretmen onayı")
	if err1 != nil || err2 != nil {
		return false
	}
	const yes = 6
	answer, _ := windows.MessageBox(0, t, c, windows.MB_YESNO|windows.MB_ICONWARNING|windows.MB_DEFBUTTON2|windows.MB_SETFOREGROUND|windows.MB_TOPMOST)
	return answer == yes
}

func elevated() bool { return windows.GetCurrentProcessToken().IsElevated() }

// shellExecuteInfo is SHELLEXECUTEINFOW.
type shellExecuteInfo struct {
	size       uint32
	mask       uint32
	hwnd       uintptr
	verb       *uint16
	file       *uint16
	parameters *uint16
	directory  *uint16
	show       int32
	instance   uintptr
	idList     uintptr
	class      *uint16
	classKey   uintptr
	hotKey     uint32
	icon       uintptr
	process    windows.Handle
}

var shellExecuteEx = windows.NewLazySystemDLL("shell32.dll").NewProc("ShellExecuteExW")

// runElevated runs this program with administrator rights, after Windows has
// asked the person at the screen, and waits until it has succeeded.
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
	const noCloseProcess, noAsync = 0x40, 0x100
	info := shellExecuteInfo{mask: noCloseProcess | noAsync, verb: verb, file: file, parameters: line, show: windows.SW_SHOWNORMAL}
	info.size = uint32(unsafe.Sizeof(info))
	if ok, _, err := shellExecuteEx.Call(uintptr(unsafe.Pointer(&info))); ok == 0 {
		return fmt.Errorf("yönetici izni verilmedi: %w", err)
	}
	if info.process == 0 {
		return errors.New("yönetici programı izlenemiyor")
	}
	defer windows.CloseHandle(info.process)
	if _, err := windows.WaitForSingleObject(info.process, windows.INFINITE); err != nil {
		return err
	}
	var code uint32
	if err := windows.GetExitCodeProcess(info.process, &code); err != nil {
		return err
	}
	if code != 0 {
		return errors.New("yönetici adımı tamamlanmadı")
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
