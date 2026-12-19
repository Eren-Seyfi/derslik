package cursor

import (
	"errors"
	"image"
	"log/slog"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	user32               = windows.NewLazySystemDLL("user32.dll")
	gdi32                = windows.NewLazySystemDLL("gdi32.dll")
	getCursorInfo        = user32.NewProc("GetCursorInfo")
	getIconInfo          = user32.NewProc("GetIconInfo")
	drawIconEx           = user32.NewProc("DrawIconEx")
	loadCursor           = user32.NewProc("LoadCursorW")
	createIconIndirect   = user32.NewProc("CreateIconIndirect")
	destroyCursor        = user32.NewProc("DestroyCursor")
	setSystemCursor      = user32.NewProc("SetSystemCursor")
	systemParametersInfo = user32.NewProc("SystemParametersInfoW")
	createCompatibleDC   = gdi32.NewProc("CreateCompatibleDC")
	createDIBSection     = gdi32.NewProc("CreateDIBSection")
	createBitmap         = gdi32.NewProc("CreateBitmap")
	getObject            = gdi32.NewProc("GetObjectW")
	selectObject         = gdi32.NewProc("SelectObject")
	deleteObject         = gdi32.NewProc("DeleteObject")
	deleteDC             = gdi32.NewProc("DeleteDC")
	gdiFlush             = gdi32.NewProc("GdiFlush")
)

const (
	cursorShowing = 1
	diNormal      = 3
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

// bitmap is BITMAP.
type bitmap struct {
	kind, width, height, stride int32
	planes, bits                uint16
	data                        uintptr
}

// Draw adds the mouse cursor to a picture of the screen from its origin; a
// screen copy leaves it out. Without a cursor the picture is still good, so
// failures are not reported.
func Draw(img *image.RGBA) {
	if c, p, ok := current(); ok {
		drawAt(img, c, p)
	}
}

// DrawRed is Draw with a red cursor.
func DrawRed(img *image.RGBA) {
	if c, p, ok := current(); ok {
		drawRedAt(img, c, p)
	}
}

func current() (cursor uintptr, at image.Point, ok bool) {
	ci := cursorInfo{}
	ci.size = uint32(unsafe.Sizeof(ci))
	if ok, _, _ := getCursorInfo.Call(uintptr(unsafe.Pointer(&ci))); ok == 0 || ci.flags != cursorShowing || ci.cursor == 0 {
		return 0, image.Point{}, false
	}
	return ci.cursor, image.Pt(int(ci.x), int(ci.y)), true
}

// shape returns the point a cursor points with, and its size.
func shape(cursor uintptr) (hot, size image.Point, ok bool) {
	var ii iconInfo
	if ok, _, _ := getIconInfo.Call(cursor, uintptr(unsafe.Pointer(&ii))); ok == 0 {
		return hot, size, false
	}
	var bm bitmap
	of := ii.colour
	if of == 0 {
		of = ii.mask
	}
	n, _, _ := getObject.Call(of, unsafe.Sizeof(bm), uintptr(unsafe.Pointer(&bm)))
	if ii.colour == 0 {
		bm.height /= 2 // two masks, one above the other
	}
	for _, b := range []uintptr{ii.mask, ii.colour} {
		if b != 0 {
			deleteObject.Call(b)
		}
	}
	size = image.Pt(min(int(bm.width), side), min(int(bm.height), side))
	return image.Pt(int(ii.hotX), int(ii.hotY)), size, n != 0 && size.X > 0 && size.Y > 0
}

// newDIB makes a square bitmap with four bytes per pixel, blue first.
func newDIB(dc uintptr, size image.Point) (handle uintptr, pix []byte) {
	bi := bitmapInfo{width: int32(size.X), height: -int32(size.Y), planes: 1, bits: 32} // negative: top row first
	bi.size = 40                                                                        // BITMAPINFOHEADER
	var bits unsafe.Pointer
	handle, _, _ = createDIBSection.Call(dc, uintptr(unsafe.Pointer(&bi)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if handle == 0 {
		return 0, nil
	}
	return handle, unsafe.Slice((*byte)(bits), size.X*size.Y*4)
}

// paint lets Windows draw the cursor onto what before has prepared, and hands
// the result to after.
func paint(cursor uintptr, before, after func(pix []byte)) bool {
	dc, _, _ := createCompatibleDC.Call(0)
	if dc == 0 {
		return false
	}
	defer deleteDC.Call(dc)
	dib, pix := newDIB(dc, image.Pt(side, side))
	if dib == 0 {
		return false
	}
	defer deleteObject.Call(dib)
	old, _, _ := selectObject.Call(dc, dib)
	if old == 0 {
		return false
	}
	defer selectObject.Call(dc, old)
	before(pix)
	if ok, _, _ := drawIconEx.Call(dc, 0, 0, cursor, 0, 0, 0, 0, diNormal); ok == 0 {
		return false
	}
	gdiFlush.Call()
	after(pix)
	return true
}

// drawAt draws a cursor that points at p. Windows draws onto a copy of what is
// under it. That way cursors that invert the screen, such as the text cursor,
// come out right too.
func drawAt(img *image.RGBA, cursor uintptr, p image.Point) {
	hot, _, ok := shape(cursor)
	if !ok {
		return
	}
	at := p.Sub(hot)
	under := image.Rect(0, 0, side, side).Add(at).Intersect(img.Rect)
	each := func(pix []byte, f func(screen, dib []byte)) {
		for y := under.Min.Y; y < under.Max.Y; y++ {
			for x := under.Min.X; x < under.Max.X; x++ {
				i, j := img.PixOffset(x, y), ((y-at.Y)*side+x-at.X)*4
				f(img.Pix[i:i+3], pix[j:j+3])
			}
		}
	}
	paint(cursor, func(pix []byte) {
		each(pix, func(rgb, bgr []byte) { bgr[0], bgr[1], bgr[2] = rgb[2], rgb[1], rgb[0] })
	}, func(pix []byte) {
		each(pix, func(rgb, bgr []byte) { rgb[0], rgb[1], rgb[2] = bgr[2], bgr[1], bgr[0] })
	})
}

func drawRedAt(img *image.RGBA, cursor uintptr, p image.Point) {
	hot, _, ok := shape(cursor)
	if !ok {
		return
	}
	if r := redOf(cursor); r != nil {
		compose(img, r, p.Sub(hot))
	} else {
		drawAt(img, cursor, p) // better than no cursor
	}
}

func redOf(cursor uintptr) *image.NRGBA {
	on := func(shade byte) (drawn []byte) {
		paint(cursor, func(pix []byte) {
			for i := range pix {
				pix[i] = shade
			}
		}, func(pix []byte) { drawn = append(drawn, pix...) })
		return drawn
	}
	black, white := on(0), on(255)
	if black == nil || white == nil {
		return nil
	}
	return recolour(black, white)
}

// The cursors Windows lends to all programs: arrow, text, busy, cross, up,
// resize, move, forbidden, hand and arrow with busy ring.
var systemCursors = []uintptr{32512, 32513, 32514, 32515, 32516, 32642, 32643, 32644, 32645, 32646, 32648, 32649, 32650}

// Pointer turns the cursors of this Windows session red while the teacher has
// the mouse. Programs with cursors of their own keep those.
type Pointer struct {
	log *slog.Logger
	mu  *sync.Mutex
	on  *bool
}

func NewPointer(log *slog.Logger) Pointer { return Pointer{log, new(sync.Mutex), new(bool)} }

// Mark turns them red, or back to what the user has chosen. Windows keeps red
// cursors when the program dies, so Mark(false) also belongs to its start.
func (p Pointer) Mark(on bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if on && *p.on {
		return // red of red would be wrong
	}
	*p.on = on
	if !on {
		if err := reload(); err != nil {
			p.log.Warn("fare imleci geri alınamadı", "hata", err)
		}
		return
	}
	for _, id := range systemCursors {
		if err := mark(id); err != nil {
			p.log.Warn("fare imleci kırmızı yapılamadı", "imleç", id, "hata", err)
		}
	}
}

// reload makes Windows load the user's cursors again.
func reload() error {
	const setCursors = 0x57 // SPI_SETCURSORS
	if ok, _, err := systemParametersInfo.Call(setCursors, 0, 0, 0); ok == 0 {
		return err
	}
	return nil
}

func mark(id uintptr) error {
	cursor, _, err := loadCursor.Call(0, id)
	if cursor == 0 {
		return err
	}
	red, err := redCopy(cursor)
	if err != nil {
		return err
	}
	if ok, _, err := setSystemCursor.Call(red, id); ok == 0 { // owns red from here on
		destroyCursor.Call(red)
		return err
	}
	return nil
}

// redCopy makes a new cursor of the same size that points with the same spot.
func redCopy(cursor uintptr) (uintptr, error) {
	hot, size, ok := shape(cursor)
	img := redOf(cursor)
	if !ok || img == nil {
		return 0, errors.New("imleç okunamadı")
	}
	colour, pix := newDIB(0, size)
	if colour == 0 {
		return 0, errors.New("resim oluşturulamadı")
	}
	defer deleteObject.Call(colour)
	for y := range size.Y {
		for x := range size.X {
			from, to := img.Pix[img.PixOffset(x, y):], pix[(y*size.X+x)*4:]
			to[0], to[1], to[2], to[3] = from[2], from[1], from[0], from[3]
		}
	}
	gdiFlush.Call()
	blank := make([]byte, (size.X+15)/16*2*size.Y) // the transparency in colour counts
	mask, _, err := createBitmap.Call(uintptr(size.X), uintptr(size.Y), 1, 1, uintptr(unsafe.Pointer(&blank[0])))
	if mask == 0 {
		return 0, err
	}
	defer deleteObject.Call(mask)
	ii := iconInfo{hotX: uint32(hot.X), hotY: uint32(hot.Y), mask: mask, colour: colour}
	red, _, err := createIconIndirect.Call(uintptr(unsafe.Pointer(&ii)))
	if red == 0 {
		return 0, err
	}
	return red, nil
}
