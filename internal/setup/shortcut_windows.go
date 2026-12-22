package setup

import (
	"fmt"
	"path/filepath"
	"runtime"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	coCreateInstance = windows.NewLazySystemDLL("ole32.dll").NewProc("CoCreateInstance")

	clsidShellLink = windows.GUID{Data1: 0x00021401, Data4: [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}
	iidShellLink   = windows.GUID{Data1: 0x000214F9, Data4: [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}
	iidPersistFile = windows.GUID{Data1: 0x0000010B, Data4: [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}
)

// Positions in the method tables of IUnknown, IShellLinkW and IPersistFile.
const (
	queryInterface      = 0
	comRelease          = 2
	setDescription      = 7
	setWorkingDirectory = 9
	setArguments        = 11
	setPath             = 20
	saveFile            = 6
)

type comObject struct{ methods *[32]uintptr }

func (o *comObject) call(method int, args ...uintptr) error {
	r, _, _ := syscall.SyscallN(o.methods[method], append([]uintptr{uintptr(unsafe.Pointer(o))}, args...)...)
	if int32(r) < 0 {
		return fmt.Errorf("COM hatası %#x", uint32(r))
	}
	return nil
}

func createShortcut(path, target, args, description string) error {
	// Addresses passed as plain numbers must not move with a growing stack.
	var pin runtime.Pinner
	defer pin.Unpin()
	runtime.LockOSThread() // COM is set up per thread
	defer runtime.UnlockOSThread()
	if err := windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED); err == nil || err == syscall.Errno(1) {
		defer windows.CoUninitialize()
	}
	link := new(*comObject)
	pin.Pin(link)
	r, _, _ := coCreateInstance.Call(uintptr(unsafe.Pointer(&clsidShellLink)), 0, windows.CLSCTX_INPROC_SERVER,
		uintptr(unsafe.Pointer(&iidShellLink)), uintptr(unsafe.Pointer(link)))
	if int32(r) < 0 || *link == nil {
		return fmt.Errorf("COM hatası %#x", uint32(r))
	}
	defer (*link).call(comRelease)
	for _, set := range []struct {
		method int
		text   string
	}{{setPath, target}, {setWorkingDirectory, filepath.Dir(target)}, {setArguments, args}, {setDescription, description}} {
		p, err := windows.UTF16PtrFromString(set.text)
		if err != nil {
			return err
		}
		pin.Pin(p)
		if err := (*link).call(set.method, uintptr(unsafe.Pointer(p))); err != nil {
			return err
		}
	}
	file := new(*comObject)
	pin.Pin(file)
	if err := (*link).call(queryInterface, uintptr(unsafe.Pointer(&iidPersistFile)), uintptr(unsafe.Pointer(file))); err != nil {
		return err
	}
	defer (*file).call(comRelease)
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	pin.Pin(p)
	return (*file).call(saveFile, uintptr(unsafe.Pointer(p)), 1)
}
