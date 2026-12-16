package setup

import (
	"errors"
	"fmt"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var postMessage = windows.NewLazySystemDLL("user32.dll").NewProc("PostMessageW")

// stopProgram ends every running copy, in all sessions. Windows are asked to
// close first: the teacher program then ends the lesson properly.
func (s *Setup) stopProgram() error {
	enableDebug()
	running, err := s.running()
	if err != nil || len(running) == 0 {
		return err
	}
	closeWindows(running)
	for end := time.Now().Add(4 * time.Second); len(running) > 0 && time.Now().Before(end); time.Sleep(200 * time.Millisecond) {
		if running, err = s.running(); err != nil {
			return err
		}
	}
	for pid := range running {
		h, err := windows.OpenProcess(windows.PROCESS_TERMINATE|windows.SYNCHRONIZE, false, pid)
		if err != nil {
			continue // checked below
		}
		windows.TerminateProcess(h, 1)
		windows.WaitForSingleObject(h, 5000)
		windows.CloseHandle(h)
	}
	if running, err = s.running(); err == nil && len(running) > 0 {
		err = errors.New("Çalışan program kapatılamadı.")
	}
	return err
}

// running returns the processes of the installed program, told by its path.
func (s *Setup) running() (map[uint32]bool, error) {
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil, fmt.Errorf("Çalışan programlar okunamadı. (%w)", err)
	}
	defer windows.CloseHandle(snap)
	found := map[uint32]bool{}
	e := windows.ProcessEntry32{Size: uint32(unsafe.Sizeof(windows.ProcessEntry32{}))}
	for err = windows.Process32First(snap, &e); err == nil; err = windows.Process32Next(snap, &e) {
		if strings.EqualFold(windows.UTF16ToString(e.ExeFile[:]), exeName) && strings.EqualFold(imagePath(e.ProcessID), s.exe()) {
			found[e.ProcessID] = true
		}
	}
	return found, nil
}

func imagePath(pid uint32) string {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return ""
	}
	defer windows.CloseHandle(h)
	buf := make([]uint16, windows.MAX_LONG_PATH)
	n := uint32(len(buf))
	if windows.QueryFullProcessImageName(h, 0, &buf[0], &n) != nil {
		return ""
	}
	return windows.UTF16ToString(buf[:n])
}

func closeWindows(pids map[uint32]bool) {
	const wmClose = 0x0010
	windows.EnumWindows(syscall.NewCallback(func(hwnd windows.HWND, _ uintptr) uintptr {
		var pid uint32
		windows.GetWindowThreadProcessId(hwnd, &pid)
		if pids[pid] && windows.IsWindowVisible(hwnd) {
			postMessage.Call(uintptr(hwnd), wmClose, 0, 0)
		}
		return 1 // next window
	}), nil)
}

// enableDebug lets an administrator end programs of other users.
func enableDebug() {
	var token windows.Token
	if windows.OpenProcessToken(windows.CurrentProcess(), windows.TOKEN_ADJUST_PRIVILEGES|windows.TOKEN_QUERY, &token) != nil {
		return
	}
	defer token.Close()
	p := windows.Tokenprivileges{PrivilegeCount: 1}
	p.Privileges[0].Attributes = windows.SE_PRIVILEGE_ENABLED
	if windows.LookupPrivilegeValue(nil, windows.StringToUTF16Ptr("SeDebugPrivilege"), &p.Privileges[0].Luid) == nil {
		windows.AdjustTokenPrivileges(token, false, &p, 0, nil, nil)
	}
}
