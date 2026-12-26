package teacher

import (
	"bytes"
	"compress/zlib"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"image/png"
)

const (
	// maxBoardSide is the widest picture a page may be; the board is 1920x1080.
	maxBoardSide = 8192
	// maxBoardPDF holds hundreds of pages with photographs.
	maxBoardPDF = 512 << 20
	// pdfWidth is a landscape A4 page in points; the height follows the board.
	pdfWidth = 842.0
)

var errBoardTooLarge = errors.New("Tahta PDF olarak kaydedilemeyecek kadar büyük.")

// pdfPicture is one page, ready to be written: its pixels as RGB, compressed.
type pdfPicture struct {
	width, height int
	data          []byte
}

// boardPDF makes a PDF whose every page is one whiteboard page as a picture.
// It is the plainest form of the format: no fonts, no text, nothing to run.
type boardPDF struct {
	pages []pdfPicture
	size  int
}

// add decodes a page sent by the window and keeps it compressed. A see-through
// pixel becomes white, as the board is drawn.
func (p *boardPDF) add(pngData []byte) error {
	if len(pngData) > maxBoardPNG {
		return errBoardPicture
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(pngData))
	if err != nil || cfg.Width < 1 || cfg.Height < 1 || cfg.Width > maxBoardSide || cfg.Height > maxBoardSide {
		return errBoardPicture
	}
	img, err := png.Decode(bytes.NewReader(pngData))
	if err != nil {
		return errBoardPicture
	}
	b := img.Bounds()
	flat := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(flat, flat.Bounds(), image.White, image.Point{}, draw.Src)
	draw.Draw(flat, flat.Bounds(), img, b.Min, draw.Over)

	var out bytes.Buffer
	z := zlib.NewWriter(&out)
	row := make([]byte, b.Dx()*3)
	for y := range b.Dy() {
		px := flat.Pix[y*flat.Stride:]
		for x := range b.Dx() {
			copy(row[x*3:x*3+3], px[x*4:x*4+3])
		}
		z.Write(row)
	}
	if err := z.Close(); err != nil {
		return err
	}
	if p.size+out.Len() > maxBoardPDF {
		return errBoardTooLarge
	}
	p.size += out.Len()
	p.pages = append(p.pages, pdfPicture{b.Dx(), b.Dy(), out.Bytes()})
	return nil
}

// bytes writes the document. Objects: 1 catalogue, 2 page list, then for
// page i (from 0) 3+3i the page, 4+3i its drawing, 5+3i its picture.
func (p *boardPDF) bytes() []byte {
	var d bytes.Buffer
	offsets := []int{0}
	obj := func(body string, stream []byte) {
		offsets = append(offsets, d.Len())
		fmt.Fprintf(&d, "%d 0 obj\n%s\n", len(offsets)-1, body)
		if stream != nil {
			d.WriteString("stream\n")
			d.Write(stream)
			d.WriteString("\nendstream\n")
		}
		d.WriteString("endobj\n")
	}

	d.WriteString("%PDF-1.4\n%\xe2\xe3\xcf\xd3\n")
	obj("<< /Type /Catalog /Pages 2 0 R >>", nil)
	kids := ""
	for i := range p.pages {
		kids += fmt.Sprintf("%d 0 R ", 3+3*i)
	}
	obj(fmt.Sprintf("<< /Type /Pages /Kids [%s] /Count %d >>", kids, len(p.pages)), nil)
	for i, pg := range p.pages {
		h := pdfWidth * float64(pg.height) / float64(pg.width)
		obj(fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 %.3f %.3f] /Resources << /XObject << /P %d 0 R >> >> /Contents %d 0 R >>",
			pdfWidth, h, 5+3*i, 4+3*i), nil)
		draw := fmt.Appendf(nil, "q %.3f 0 0 %.3f 0 0 cm /P Do Q", pdfWidth, h)
		obj(fmt.Sprintf("<< /Length %d >>", len(draw)), draw)
		obj(fmt.Sprintf("<< /Type /XObject /Subtype /Image /Width %d /Height %d /ColorSpace /DeviceRGB /BitsPerComponent 8 /Filter /FlateDecode /Length %d >>",
			pg.width, pg.height, len(pg.data)), pg.data)
	}

	xref := d.Len()
	fmt.Fprintf(&d, "xref\n0 %d\n0000000000 65535 f \n", len(offsets))
	for _, off := range offsets[1:] {
		fmt.Fprintf(&d, "%010d 00000 n \n", off)
	}
	fmt.Fprintf(&d, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(offsets), xref)
	return d.Bytes()
}
