package input

import (
	"errors"
	"fmt"
	"runtime"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	setWindowsHookEx    = user32.NewProc("SetWindowsHookExW")
	unhookWindowsHookEx = user32.NewProc("UnhookWindowsHookEx")
	callNextHookEx      = user32.NewProc("CallNextHookEx")
	getMessage          = user32.NewProc("GetMessageW")
	peekMessage         = user32.NewProc("PeekMessageW")
	postThreadMessage   = user32.NewProc("PostThreadMessageW")
	getModuleHandle     = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetModuleHandleW")
)

const (
	whKeyboardLL = 13
	whMouseLL    = 14
	hcAction     = 0
	wmQuit       = 0x0012
	pmNoRemove   = 0

	llkhfInjected = 0x10
	llkhfUp       = 0x80
	llmhfInjected = 0x01
)

// kbdllHookStruct is KBDLLHOOKSTRUCT; only flags is read.
type kbdllHookStruct struct {
	vkCode, scanCode, flags, time uint32
	extra                         uintptr
}

// msllHookStruct is MSLLHOOKSTRUCT; only flags is read.
type msllHookStruct struct {
	x, y                   int32
	mouseData, flags, time uint32
	extra                  uintptr
}

type msg struct {
	hwnd    uintptr
	message uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	x, y    int32
	private uint32
}

// One blocker at a time: Windows calls the hooks without a way to say which.
// Callbacks are made once, since Go never frees them.
var (
	active      *Blocker
	activeMu    sync.Mutex
	keyboardCb  = windows.NewCallback(keyboardHook)
	mouseCb     = windows.NewCallback(mouseHook)
	errBlocking = errors.New("klavye ve fare kilitlenemedi")
)

// blockImpl owns the thread whose message loop the hooks and the cover need.
type blockImpl struct {
	mu     sync.Mutex
	thread uint32
	cover  uintptr // the cover window, 0 if none
	done   chan struct{}
}

// started is what the hook thread reports once it is up.
type started struct {
	cover uintptr
	err   error
}

// Start holds input back until Stop. Calling it again changes nothing.
func (b *Blocker) Start() error {
	b.impl.mu.Lock()
	defer b.impl.mu.Unlock()
	if b.impl.done != nil {
		return nil
	}
	activeMu.Lock()
	if active != nil && active != b {
		activeMu.Unlock()
		return errBlocking
	}
	active = b
	activeMu.Unlock()

	ready := make(chan started, 1)
	done := make(chan struct{})
	go b.loop(ready, done)
	r := <-ready
	if r.err != nil {
		activeMu.Lock()
		active = nil
		activeMu.Unlock()
		return r.err
	}
	b.impl.done = done
	b.impl.cover = r.cover
	b.showCover()
	return nil
}

// loop installs the hooks and opens the cover on a thread of its own and
// serves them until Stop. Low-level hooks are called on this thread; if it
// stopped pumping messages, Windows would drop them after a moment and input
// would flow again.
func (b *Blocker) loop(ready chan<- started, done chan<- struct{}) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer close(done)
	var m msg
	peekMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0, pmNoRemove) // creates the queue
	module, _, _ := getModuleHandle.Call(0)
	kb, _, kbErr := setWindowsHookEx.Call(whKeyboardLL, keyboardCb, module, 0)
	ms, _, msErr := setWindowsHookEx.Call(whMouseLL, mouseCb, module, 0)
	if kb == 0 || ms == 0 {
		for _, h := range []uintptr{kb, ms} {
			if h != 0 {
				unhookWindowsHookEx.Call(h)
			}
		}
		ready <- started{err: fmt.Errorf("%w: %v %v", errBlocking, kbErr, msErr)}
		return
	}
	b.impl.thread = windows.GetCurrentThreadId()
	// Without the cover, keys and buttons are still held; only what bypasses
	// the hook, such as touchpad scrolling, gets through.
	cover, _ := b.openCover(module)
	ready <- started{cover: cover}
	for {
		r, _, _ := getMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 { // WM_QUIT or an error
			break
		}
		dispatchMessage.Call(uintptr(unsafe.Pointer(&m)))
	}
	if cover != 0 {
		destroyWindow.Call(cover)
	}
	unhookWindowsHookEx.Call(kb)
	unhookWindowsHookEx.Call(ms)
}

// Stop lets input through again and returns once the hooks are gone.
func (b *Blocker) Stop() {
	b.impl.mu.Lock()
	defer b.impl.mu.Unlock()
	if b.impl.done == nil {
		return
	}
	postThreadMessage.Call(uintptr(b.impl.thread), wmQuit, 0, 0)
	<-b.impl.done
	b.impl.done = nil
	b.impl.cover = 0
	activeMu.Lock()
	active = nil
	activeMu.Unlock()
}

func current() *Blocker {
	activeMu.Lock()
	defer activeMu.Unlock()
	return active
}

// The hooks get lParam as the pointer it is, so nothing converts an integer
// back into a pointer.
func keyboardHook(code, wParam uintptr, k *kbdllHookStruct) uintptr {
	if b := current(); int32(code) == hcAction && b != nil {
		if !b.passKey(k.flags&llkhfUp != 0, k.flags&llkhfInjected != 0) {
			return 1
		}
	}
	r, _, _ := callNextHookEx.Call(0, code, wParam, uintptr(unsafe.Pointer(k)))
	return r
}

func mouseHook(code, wParam uintptr, m *msllHookStruct) uintptr {
	if b := current(); int32(code) == hcAction && b != nil {
		if !b.passMouse(wParam, m.flags&llmhfInjected != 0) {
			return 1
		}
	}
	r, _, _ := callNextHookEx.Call(0, code, wParam, uintptr(unsafe.Pointer(m)))
	return r
}
