package protocol

import (
	"bytes"
	"errors"
	"image"
	"image/jpeg"
	"reflect"
	"strings"
	"testing"
	"time"
)

var samples = map[Direction][]Message{
	FromStudent:     {Hello{Version, "1.0", "LAB1-PC04"}, WatchStarted{1}, WatchStopped{1, ReasonIndicator}},
	FromTeacher:     {Welcome{Version}, WatchStart{1, 320, 180, 1}, WatchStop{1}},
	PairFromStudent: {PairHello{Version, "Öğrenci-3", "K7"}, PakeB{[]byte{1}}, PairWait{4}, PairDone{}},
	PairFromTeacher: {PakeA{[]byte{1}, "OGRETMEN"}, PakeC{[]byte{1}}},
}

func TestRoundTripAndDirection(t *testing.T) {
	for dir, msgs := range samples {
		for _, m := range msgs {
			data, err := Encode(m)
			if err != nil {
				t.Fatalf("%T: %v", m, err)
			}
			for other := range samples {
				got, err := Decode(other, data)
				if other == dir {
					if err != nil || !reflect.DeepEqual(got, m) {
						t.Errorf("%T: got %+v, %v", m, got, err)
					}
				} else if !errors.Is(err, ErrInvalid) {
					t.Errorf("%T accepted from direction %d", m, other)
				}
			}
		}
	}
}

func TestDecodeRejects(t *testing.T) {
	for name, in := range map[string]string{
		"empty": "", "not json": "x", "unknown type": `{"type":"run","body":{}}`,
		"no body":       `{"type":"hello"}`,
		"control chars": `{"type":"hello","body":{"protocol":1,"hostname":"a\nb"}}`,
		"long name":     `{"type":"hello","body":{"protocol":1,"hostname":"` + strings.Repeat("a", 65) + `"}}`,
		"bad reason":    `{"type":"watch_stopped","body":{"watchId":1,"reason":"x"}}`,
		"huge":          `{"type":"hello","body":{"x":"` + strings.Repeat("a", MaxText) + `"}}`,
	} {
		if _, err := Decode(FromStudent, []byte(in)); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: err = %v", name, err)
		}
	}
	for _, m := range []WatchStart{{0, 320, 180, 1}, {1, 1, 180, 1}, {1, 320, 99999, 1}, {1, 320, 180, 0}, {1, 320, 180, 999}} {
		if m.Validate() == nil {
			t.Errorf("accepted %+v", m)
		}
	}
}

// A future version must still be recognisable, so the teacher can ask for an update.
func TestOtherVersionHelloStillDecodes(t *testing.T) {
	m, err := Decode(FromStudent, []byte(`{"type":"hello","body":{"protocol":99,"hostname":"PC","new":true}}`))
	if err != nil || m.(Hello).Protocol != 99 {
		t.Fatalf("got %+v, %v", m, err)
	}
}

func testJPEG(t testing.TB, w, h int) []byte {
	var b bytes.Buffer
	if err := jpeg.Encode(&b, image.NewRGBA(image.Rect(0, 0, w, h)), nil); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestFrameRoundTrip(t *testing.T) {
	in := Frame{WatchID: 7, Seq: 9, Captured: time.UnixMilli(1700000000123), Width: 32, Height: 18, JPEG: testJPEG(t, 32, 18)}
	data, err := EncodeFrame(in)
	if err != nil {
		t.Fatal(err)
	}
	if out, err := DecodeFrame(data); err != nil || !reflect.DeepEqual(in, out) {
		t.Fatalf("got %+v, %v", out, err)
	}
	for i := range 4 { // format, type and reserved bytes
		bad := bytes.Clone(data)
		bad[i] ^= 0xff
		if _, err := DecodeFrame(bad); err == nil {
			t.Errorf("header byte %d not checked", i)
		}
	}
	lying := bytes.Clone(data)
	lying[21]++
	if _, err := DecodeFrame(lying); err == nil {
		t.Error("JPEG size mismatch accepted")
	}
	if _, err := DecodeFrame(data[:HeaderSize]); err == nil {
		t.Error("frame without image accepted")
	}
	if _, err := DecodeFrame(make([]byte, MaxFrame+1)); err == nil {
		t.Error("oversized frame accepted")
	}
}

func TestCleanName(t *testing.T) {
	for _, in := range []string{"", " ", "a\x00b", strings.Repeat("ş", 200), "\xff\xfe", "PC-1"} {
		if got := CleanName(in, "PC"); !ValidName(got) {
			t.Errorf("CleanName(%q) = %q is not valid", in, got)
		}
	}
}

func FuzzDecode(f *testing.F) {
	for _, msgs := range samples {
		for _, m := range msgs {
			b, _ := Encode(m)
			f.Add(b)
		}
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		for dir := range samples {
			if m, err := Decode(dir, data); err == nil && m.Validate() != nil {
				t.Fatalf("decoded invalid %+v", m)
			}
		}
	})
}

func FuzzDecodeFrame(f *testing.F) {
	b, _ := EncodeFrame(Frame{WatchID: 1, Width: 8, Height: 8, JPEG: testJPEG(f, 8, 8)})
	f.Add(b)
	f.Fuzz(func(t *testing.T, data []byte) { DecodeFrame(data) })
}
