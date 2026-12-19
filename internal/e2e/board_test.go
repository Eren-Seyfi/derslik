package e2e

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"slices"
	"testing"

	"derslik/internal/teacher"
)

func boardPNG(t *testing.T, w, h int, mark color.RGBA) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for i := range img.Pix {
		img.Pix[i] = 0xff
	}
	for y := 100; y < 200; y++ {
		for x := 300; x < 700; x++ {
			img.SetRGBA(x, y, mark)
		}
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestBoard(t *testing.T) {
	l := newLab(t)
	p := l.pupil("PC-A")
	l.pair(p)
	l.run(p)
	l.status("PC-A", teacher.StatusOnline)
	newest := func() image.Image {
		p.wall.mu.Lock()
		defer p.wall.mu.Unlock()
		img, err := png.Decode(bytes.NewReader(p.wall.pictures[len(p.wall.pictures)-1]))
		l.ok(err)
		return img
	}
	at := func(x, y int) color.RGBA {
		r, g, b, _ := newest().At(x, y).RGBA()
		return color.RGBA{uint8(r >> 8), uint8(g >> 8), uint8(b >> 8), 0xff}
	}
	white, red := color.RGBA{0xff, 0xff, 0xff, 0xff}, color.RGBA{0xd0, 0x20, 0x20, 0xff}

	// An empty board first, and the teacher's window stays as it is.
	l.ok(l.svc.ShowBoard())
	l.shows(p, true)
	if st := l.svc.State().Broadcast; st != teacher.BroadcastBoard {
		t.Fatalf("state %s", st)
	}
	eventually(t, "white board", func() bool { return p.wall.count() > 0 && at(400, 150) == white })
	if b := newest().Bounds(); b.Dx() != teacher.BoardWidth || b.Dy() != teacher.BoardHeight {
		t.Fatalf("board %v", b)
	}

	l.ok(l.svc.SetBoard(boardPNG(t, teacher.BoardWidth, teacher.BoardHeight, red)))
	eventually(t, "drawing", func() bool { return at(400, 150) == red && at(100, 50) == white })
	if l.onAir.Load() != 0 {
		t.Fatal("the window was hidden for the board")
	}
	for name, data := range map[string][]byte{
		"not png": []byte("resim"), "empty": nil, "too wide": boardPNG(t, 3000, 10, red),
	} {
		if l.svc.SetBoard(data) == nil {
			t.Errorf("%s accepted", name)
		}
	}

	// The screen and the board take each other's place.
	l.screen.moving.Store(true)
	l.ok(l.svc.StartBroadcast())
	eventually(t, "screen", func() bool { return l.svc.State().Broadcast == teacher.BroadcastOn && l.screen.covered.Load() })
	l.ok(l.svc.ShowBoard())
	eventually(t, "board again", func() bool { return l.svc.State().Broadcast == teacher.BroadcastBoard && !l.screen.covered.Load() })
	l.shows(p, true)
	l.ok(l.svc.StopBroadcast())
	l.shows(p, false)

	var reasons []string
	for _, e := range l.audit() {
		if e.Event == teacher.EventBroadcastStarted {
			reasons = append(reasons, e.Reason)
		}
	}
	if !slices.Equal(reasons, []string{"board", "", "board"}) {
		t.Fatalf("audit %q", reasons)
	}
}
