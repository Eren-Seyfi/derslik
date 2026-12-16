package capture

import (
	"image"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	user32             = windows.NewLazySystemDLL("user32.dll")
	gdi32              = windows.NewLazySystemDLL("gdi32.dll")
	getCursorInfo      = user32.NewProc("GetCursorInfo")
	getIconInfo        = user32.NewProc("GetIconInfo")
	drawIconEx         = user32.NewProc("DrawIconEx")
	createCompatibleDC = gdi32.NewProc("CreateCompatibleDC")
	createDIBSection   = gdi32.NewProc("CreateDIBSection")
	selectObject       = gdi32.NewProc("SelectObject")
	deleteObject       = gdi32.NewProc("DeleteObject")
	deleteDC           = gdi32.NewProc("DeleteDC")
	gdiFlush           = gdi32.NewProc("GdiFlush")
)

const (
	cursorShowing = 1
	diNormal      = 3
	// maxCursor is the side of the largest cursor Windows offers.
	maxCursor = 256
)

type cursorInfo struct {
	size, flags uint32
	cursor      uintptr
	x, y        int32
}

type iconInfo struct {
	icon         int32
	hotX, hotY   uint32
	mask, colour uintptr
}

type bitmapInfo struct {
	size          uint32
	width, height int32
	planes, bits  uint16
	_             [6]uint32 // compression and the rest: zero is right
	_             uint32    // colour table, unused
}

// drawCursor adds the mouse cursor, which a screen copy leaves out. img shows
// the screen from the origin. Without a cursor the picture is still good, so
// failures are not reported.
func drawCursor(img *image.RGBA) {
	ci := cursorInfo{}
	ci.size = uint32(unsafe.Sizeof(ci))
	if ok, _, _ := getCursorInfo.Call(uintptr(unsafe.Pointer(&ci))); ok == 0 || ci.flags != cursorShowing || ci.cursor == 0 {
		return
	}
	drawCursorAt(img, ci.cursor, image.Pt(int(ci.x), int(ci.y)))
}

// drawCursorAt draws a cursor that points at p.
func drawCursorAt(img *image.RGBA, cursor uintptr, p image.Point) {
	var ii iconInfo
	if ok, _, _ := getIconInfo.Call(cursor, uintptr(unsafe.Pointer(&ii))); ok == 0 {
		return
	}
	for _, bitmap := range []uintptr{ii.mask, ii.colour} {
		if bitmap != 0 {
			deleteObject.Call(bitmap)
		}
	}

	dc, _, _ := createCompatibleDC.Call(0)
	if dc == 0 {
		return
	}
	defer deleteDC.Call(dc)
	bi := bitmapInfo{width: maxCursor, height: -maxCursor, planes: 1, bits: 32} // negative: top row first
	bi.size = 40                                                                // BITMAPINFOHEADER
	var bits unsafe.Pointer
	bitmap, _, _ := createDIBSection.Call(dc, uintptr(unsafe.Pointer(&bi)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if bitmap == 0 {
		return
	}
	defer deleteObject.Call(bitmap)
	old, _, _ := selectObject.Call(dc, bitmap)
	if old == 0 {
		return
	}
	defer selectObject.Call(dc, old)

	// Windows draws onto a copy of what is under the cursor. That way cursors
	// that invert the screen, such as the text cursor, come out right too.
	pix := unsafe.Slice((*byte)(bits), maxCursor*maxCursor*4)
	at := p.Sub(image.Pt(int(ii.hotX), int(ii.hotY)))
	under := image.Rect(0, 0, maxCursor, maxCursor).Add(at).Intersect(img.Rect)
	each := func(f func(screen, dib []byte)) {
		for y := under.Min.Y; y < under.Max.Y; y++ {
			for x := under.Min.X; x < under.Max.X; x++ {
				i, j := img.PixOffset(x, y), ((y-at.Y)*maxCursor+x-at.X)*4
				f(img.Pix[i:i+3], pix[j:j+3])
			}
		}
	}
	each(func(rgb, bgr []byte) { bgr[0], bgr[1], bgr[2] = rgb[2], rgb[1], rgb[0] })
	if ok, _, _ := drawIconEx.Call(dc, 0, 0, cursor, 0, 0, 0, 0, diNormal); ok == 0 {
		return
	}
	gdiFlush.Call()
	each(func(rgb, bgr []byte) { rgb[0], rgb[1], rgb[2] = bgr[2], bgr[1], bgr[0] })
}
