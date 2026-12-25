package input

import (
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

// The cover is a window over the primary screen that is all but transparent:
// the person sees through it, but Windows sends what lands on it there. A
// precision touchpad's scrolling, touch and pen go straight to the window
// under the pointer, past the low-level mouse hook; with the cover there,
// that window is ours and nothing behind it moves. Keys and buttons are still
// held by the hooks.

var (
	registerClassEx            = user32.NewProc("RegisterClassExW")
	createWindowEx             = user32.NewProc("CreateWindowExW")
	destroyWindow              = user32.NewProc("DestroyWindow")
	defWindowProc              = user32.NewProc("DefWindowProcW")
	dispatchMessage            = user32.NewProc("DispatchMessageW")
	showWindow                 = user32.NewProc("ShowWindow")
	setWindowPos               = user32.NewProc("SetWindowPos")
	setLayeredWindowAttributes = user32.NewProc("SetLayeredWindowAttributes")
	loadCursor                 = user32.NewProc("LoadCursorW")
	getStockObject             = windows.NewLazySystemDLL("gdi32.dll").NewProc("GetStockObject")
)

const (
	wsPopup        = 0x80000000
	wsExTopmost    = 0x00000008
	wsExToolWindow = 0x00000080
	wsExLayered    = 0x00080000
	wsExNoActivate = 0x08000000
	lwaAlpha       = 0x2
	coverAlpha     = 1 // the least that still takes input; 0 lets it through

	swHide           = 0
	swShowNoActivate = 4
	hwndTopmost      = ^uintptr(0) // (HWND)-1
	swpNoSize        = 0x0001
	swpNoMove        = 0x0002
	swpNoActivate    = 0x0010

	wmClose         = 0x0010
	wmMouseActivate = 0x0021
	maNoActivate    = 3
	idcArrow        = 32512
	blackBrush      = 4
	smCXScreen      = 0
	smCYScreen      = 1
)

type wndClassEx struct {
	size, style                   uint32
	wndProc                       uintptr
	clsExtra, wndExtra            int32
	instance, icon, cursor, brush uintptr
	menuName, className           *uint16
	iconSm                        uintptr
}

var (
	coverClass     = windows.StringToUTF16Ptr("SinifKilitOrtusu")
	coverProc      = windows.NewCallback(coverWndProc)
	coverClassOnce sync.Once
	coverClassErr  error
)

// coverWndProc never lets the cover take focus or close.
func coverWndProc(hwnd, message, wParam, lParam uintptr) uintptr {
	switch message {
	case wmMouseActivate:
		return maNoActivate
	case wmClose:
		return 0
	}
	r, _, _ := defWindowProc.Call(hwnd, message, wParam, lParam)
	return r
}

// openCover makes the cover on the calling thread, whose message loop then
// serves it. It is shown unless the teacher is in control.
func (b *Blocker) openCover(module uintptr) (uintptr, error) {
	coverClassOnce.Do(func() {
		cursor, _, _ := loadCursor.Call(0, idcArrow)
		brush, _, _ := getStockObject.Call(blackBrush)
		c := wndClassEx{wndProc: coverProc, instance: module, cursor: cursor, brush: brush, className: coverClass}
		c.size = uint32(unsafe.Sizeof(c))
		if r, _, err := registerClassEx.Call(uintptr(unsafe.Pointer(&c))); r == 0 {
			coverClassErr = err
		}
	})
	if coverClassErr != nil {
		return 0, coverClassErr
	}
	// The primary screen starts at 0,0.
	w, _, _ := getSystemMetrics.Call(smCXScreen)
	h, _, _ := getSystemMetrics.Call(smCYScreen)
	hwnd, _, err := createWindowEx.Call(
		wsExLayered|wsExTopmost|wsExToolWindow|wsExNoActivate,
		uintptr(unsafe.Pointer(coverClass)), uintptr(unsafe.Pointer(coverClass)),
		wsPopup, 0, 0, w, h, 0, 0, module, 0)
	if hwnd == 0 {
		return 0, err
	}
	setLayeredWindowAttributes.Call(hwnd, 0, coverAlpha, lwaAlpha)
	return hwnd, nil
}

// showCover shows or hides the cover to match the teacher's control. It
// needs impl.mu. The calls wait for the hook thread, which only ever waits in
// GetMessage, so that whatever is raised next lands above the cover.
func (b *Blocker) showCover() {
	h := b.impl.cover
	if h == 0 {
		return
	}
	if b.teacher.Load() {
		showWindow.Call(h, swHide)
		return
	}
	showWindow.Call(h, swShowNoActivate)
	setWindowPos.Call(h, hwndTopmost, 0, 0, 0, 0, swpNoMove|swpNoSize|swpNoActivate)
}

func (b *Blocker) followTeacher() {
	b.impl.mu.Lock()
	defer b.impl.mu.Unlock()
	b.showCover()
}

// Raise puts the cover back above other topmost windows. Whatever must stay
// above it is raised after.
func (b *Blocker) Raise() { b.followTeacher() }
