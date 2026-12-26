package teacher

import (
	"bytes"
	"compress/zlib"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"regexp"
	"strconv"
	"testing"
)

// testPage is a board page of one colour, as the window sends it.
func testPage(t *testing.T, c color.Color) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, 192, 108))
	for y := range 108 {
		for x := range 192 {
			img.Set(x, y, c)
		}
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// Four pages make a PDF of four pages, in order, each holding its picture,
// and every object is where the cross-reference table says.
func TestBoardPDF(t *testing.T) {
	colours := []color.NRGBA{{255, 0, 0, 255}, {0, 255, 0, 255}, {0, 0, 255, 255}, {0, 0, 0, 0}}
	var p boardPDF
	for _, c := range colours {
		if err := p.add(testPage(t, c)); err != nil {
			t.Fatal(err)
		}
	}
	doc := p.bytes()
	if !bytes.HasPrefix(doc, []byte("%PDF-1.4")) || !bytes.HasSuffix(doc, []byte("%%EOF\n")) {
		t.Fatal("not a PDF")
	}
	if n := len(regexp.MustCompile(`/Type /Page\b`).FindAll(doc, -1)); n != 4 {
		t.Fatalf("%d pages", n)
	}
	if !bytes.Contains(doc, []byte("/Count 4")) {
		t.Fatal("page count")
	}

	// Every offset in the table points at its object.
	start := bytes.LastIndex(doc, []byte("startxref\n"))
	xref, _ := strconv.Atoi(string(bytes.Fields(doc[start+len("startxref\n"):])[0]))
	if !bytes.HasPrefix(doc[xref:], []byte("xref\n")) {
		t.Fatal("startxref")
	}
	lines := bytes.Split(doc[xref:], []byte("\n"))
	count, _ := strconv.Atoi(string(bytes.Fields(lines[1])[1]))
	for i := 1; i < count; i++ {
		off, _ := strconv.Atoi(string(lines[2+i][:10]))
		if want := fmt.Sprintf("%d 0 obj", i); !bytes.HasPrefix(doc[off:], []byte(want)) {
			t.Fatalf("object %d not at %d", i, off)
		}
	}

	// The pictures are the pages, in order; the see-through page is white.
	streams := regexp.MustCompile(`(?s)/Subtype /Image.*?stream\n(.*?)\nendstream`).FindAllSubmatch(doc, -1)
	if len(streams) != 4 {
		t.Fatalf("%d pictures", len(streams))
	}
	want := [][3]byte{{255, 0, 0}, {0, 255, 0}, {0, 0, 255}, {255, 255, 255}}
	for i, s := range streams {
		r, err := zlib.NewReader(bytes.NewReader(s[1]))
		if err != nil {
			t.Fatal(err)
		}
		rgb, err := io.ReadAll(r)
		if err != nil || len(rgb) != 192*108*3 {
			t.Fatal(len(rgb), err)
		}
		if got := [3]byte{rgb[0], rgb[1], rgb[2]}; got != want[i] {
			t.Errorf("page %d is %v", i+1, got)
		}
	}
}

// Only a picture of sensible size goes in.
func TestBoardPDFRefused(t *testing.T) {
	var p boardPDF
	if err := p.add([]byte("not a picture")); err == nil {
		t.Fatal("added text")
	}
	huge := image.NewGray(image.Rect(0, 0, maxBoardSide+1, 1))
	var b bytes.Buffer
	png.Encode(&b, huge)
	if err := p.add(b.Bytes()); err == nil {
		t.Fatal("added a picture too wide")
	}
}
