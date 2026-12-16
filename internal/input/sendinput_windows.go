package input

import (
	"errors"
	"log/slog"
	"unsafe"

	"golang.org/x/sys/windows"
)

// NewLazySystemDLL loads only from System32, never from the program's folder.
var (
	user32           = windows.NewLazySystemDLL("user32.dll")
	sendInput        = user32.NewProc("SendInput")
	getSystemMetrics = user32.NewProc("GetSystemMetrics")
)

const (
	typeMouse    = 0
	typeKeyboard = 1

	mouseMove     = 0x0001
	mouseWheel    = 0x0800
	mouseHWheel   = 0x1000
	mouseAbsolute = 0x8000 // without VIRTUALDESK: the primary screen only

	keyExtended = 0x0001
	keyUp       = 0x0002
	keyScancode = 0x0008

	smSwapButton = 23
)

// mouseInput is MOUSEINPUT, the largest member of the union in INPUT.
type mouseInput struct {
	dx, dy int32
	data   uint32
	flags  uint32
	time   uint32
	extra  uintptr
}

type keyInput struct {
	vk, scan uint16
	flags    uint32
	time     uint32
	extra    uintptr
}

// event is INPUT.
type event struct {
	kind  uint32
	mouse mouseInput
}

// Compiles only if the layout matches the Windows headers on amd64, and if
// keyInput fits into the union.
var (
	_ [40 - unsafe.Sizeof(event{})]byte
	_ [unsafe.Sizeof(event{}) - 40]byte
	_ [unsafe.Sizeof(mouseInput{}) - unsafe.Sizeof(keyInput{})]byte
)

var errRefused = errors.New("Windows girdiyi kabul etmedi")

type system struct{}

// New returns the real driver. It keeps no record of what it injects.
func New(*slog.Logger) Injector { return system{} }

func send(e event) error {
	if n, _, _ := sendInput.Call(1, uintptr(unsafe.Pointer(&e)), unsafe.Sizeof(e)); n != 1 {
		return errRefused
	}
	return nil
}

func sendMouse(m mouseInput) error { return send(event{kind: typeMouse, mouse: m}) }

func (system) Move(x, y float64) error {
	return sendMouse(mouseInput{dx: Absolute(x), dy: Absolute(y), flags: mouseMove | mouseAbsolute})
}

func (system) Button(button int, down bool) error {
	// SendInput speaks of physical buttons, the teacher of their meaning.
	if swapped, _, _ := getSystemMetrics.Call(smSwapButton); swapped != 0 {
		switch button {
		case 0:
			button = 2
		case 2:
			button = 0
		}
	}
	// Flags for pressing; releasing is always the next bit.
	m := mouseInput{flags: [...]uint32{0x0002, 0x0020, 0x0008, 0x0080, 0x0080}[button]}
	if button >= 3 {
		m.data = uint32(button - 2) // XBUTTON1, XBUTTON2
	}
	if !down {
		m.flags <<= 1
	}
	return sendMouse(m)
}

func (system) Wheel(dx, dy int) error {
	var err error
	if dy != 0 {
		err = sendMouse(mouseInput{data: uint32(int32(dy)), flags: mouseWheel})
	}
	if dx != 0 {
		err = errors.Join(err, sendMouse(mouseInput{data: uint32(int32(dx)), flags: mouseHWheel}))
	}
	return err
}

func (system) Key(code uint16, down bool) error {
	k := keyInput{scan: code & 0xff, flags: keyScancode}
	if code&0xff00 == 0xe000 {
		k.flags |= keyExtended
	}
	if !down {
		k.flags |= keyUp
	}
	e := event{kind: typeKeyboard}
	*(*keyInput)(unsafe.Pointer(&e.mouse)) = k
	return send(e)
}
