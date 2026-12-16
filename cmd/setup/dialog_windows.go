package main

import (
	"encoding/binary"
	"runtime"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Task dialogs are the questions Windows itself asks. They need the common
// controls manifest, see build/kurulum.exe.manifest.
var (
	taskDialogIndirect = windows.NewLazySystemDLL("comctl32.dll").NewProc("TaskDialogIndirect")
	sendMessage        = windows.NewLazySystemDLL("user32.dll").NewProc("SendMessageW")
)

const (
	iconWarning = 0xFFFF
	iconError   = 0xFFFE
	iconInfo    = 0xFFFD

	buttonCancel = 0x08
	buttonClose  = 0x20
	idClose      = 8

	flagCancellable   = 0x0008
	flagCommandLinks  = 0x0010
	flagMarquee       = 0x0400
	flagSizeToContent = 0x01000000

	created       = 0 // notifications
	buttonClicked = 2

	clickButton  = 0x0400 + 102 // messages
	setMarquee   = 0x0400 + 107
	enableButton = 0x0400 + 111
)

type button struct {
	id   int32
	text string // the first line is large
}

type dialog struct {
	icon        uintptr
	title, text string
	buttons     []button
	common      uint32
	flags       uint32
	callback    uintptr
}

// show returns the id of the pressed button, or zero if Windows cannot show
// the dialog.
func show(d dialog) int32 {
	var pin runtime.Pinner // the structures below hold addresses as numbers
	defer pin.Unpin()
	text := func(s string) uintptr {
		p, err := windows.UTF16PtrFromString(strings.ReplaceAll(s, "\x00", ""))
		if s == "" || err != nil {
			return 0
		}
		pin.Pin(p)
		return uintptr(unsafe.Pointer(p))
	}
	le := binary.LittleEndian
	ptr := func(b []byte, p uintptr) []byte { return le.AppendUint64(b, uint64(p)) }
	num := func(b []byte, n uint32) []byte { return le.AppendUint32(b, n) }

	flags := d.flags | flagSizeToContent
	if d.common&(buttonCancel|buttonClose) != 0 && d.callback == 0 {
		flags |= flagCancellable
	}
	// Both structures are packed: no gaps between the fields.
	var list []byte
	for _, b := range d.buttons {
		list = ptr(num(list, uint32(b.id)), text(b.text))
		flags |= flagCommandLinks
	}
	var buttons uintptr
	if len(list) > 0 {
		pin.Pin(&list[0])
		buttons = uintptr(unsafe.Pointer(&list[0]))
	}
	c := make([]byte, 4, 160)
	c = ptr(c, 0)                         // parent
	c = ptr(c, 0)                         // instance
	c = num(c, flags)                     //
	c = num(c, d.common)                  //
	c = ptr(c, text("Sınıf Kurulumu"))    // window title
	c = ptr(c, d.icon)                    //
	c = ptr(c, text(d.title))             //
	c = ptr(c, text(d.text))              //
	c = num(c, uint32(len(d.buttons)))    //
	c = ptr(c, buttons)                   //
	c = num(c, 0)                         // default button
	c = ptr(num(c, 0), 0)                 // radio buttons
	c = num(c, 0)                         // default radio button
	c = ptr(ptr(ptr(ptr(c, 0), 0), 0), 0) // check box, expanded texts
	c = ptr(ptr(c, 0), 0)                 // footer
	c = ptr(c, d.callback)                //
	c = ptr(c, 0)                         // callback data
	c = num(c, 0)                         // width
	le.PutUint32(c, uint32(len(c)))
	pin.Pin(&c[0])

	var pressed int32
	pin.Pin(&pressed)
	r, _, _ := taskDialogIndirect.Call(uintptr(unsafe.Pointer(&c[0])), uintptr(unsafe.Pointer(&pressed)), 0, 0)
	if int32(r) < 0 {
		return 0
	}
	return pressed
}

// progress shows a moving bar while work runs. The window has no way out: half
// an installation helps nobody.
func progress(title, text string, work func() error) error {
	var result error
	done := make(chan struct{})
	started := false
	start := func(finish func()) {
		started = true
		go func() {
			result = work()
			close(done)
			finish()
		}()
	}
	callback := syscall.NewCallback(func(hwnd, event, wparam, _, _ uintptr) uintptr {
		switch event {
		case created:
			sendMessage.Call(hwnd, setMarquee, 1, 30)
			sendMessage.Call(hwnd, enableButton, idClose, 0)
			start(func() {
				sendMessage.Call(hwnd, enableButton, idClose, 1)
				sendMessage.Call(hwnd, clickButton, idClose, 0)
			})
		case buttonClicked:
			select {
			case <-done:
			default:
				return 1 // stay open
			}
		}
		return 0
	})
	show(dialog{title: title, text: text, common: buttonClose, flags: flagMarquee, callback: callback})
	if !started { // no dialog, but still work to do
		start(func() {})
	}
	<-done
	return result
}
