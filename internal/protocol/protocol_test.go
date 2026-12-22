package protocol

import (
	"bytes"
	"errors"
	"image"
	"image/jpeg"
	"image/png"
	"math"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

var samples = map[Direction][]Message{
	FromStudent: {Hello{Protocol: Version, AppVersion: "1.0", Hostname: "LAB1-PC04"}, WatchStarted{1}, WatchStopped{1, ReasonIndicator},
		ControlStarted{1}, ControlStopped{1, ReasonTimeout}, Locked{3, true},
		FilesResult{4, true, ""}, FilesResult{4, false, ReasonNoSpace}},
	FromTeacher: {Welcome{Protocol: Version}, WatchStart{1, 320, 180, 1}, WatchStop{1},
		WatchView{1, 1920, 1080, 15}, ControlStart{1}, ControlStop{1}, BroadcastAlive{1}, Lock{2, true}, Unlock{2},
		FilesStart{4, "Ödev", 2, 10}, FileEntry{4, "Ödev/resim 1.png", 10, false}, FileEntry{4, "Ödev", 0, true},
		FilesEnd{4}, FilesCancel{4},
		Input{1, []InputEvent{{Kind: InputMove, X: 0.5, Y: 1}, {Kind: InputKey, Key: 0xe048, Down: true}}}},
	PairFromStudent: {PairHello{Version, "Öğrenci-3", strings.Repeat("A", RequestLen)}, PairDone{}},
	PairFromTeacher: {PairAccept{"OGRETMEN"}},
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
		"no lock id":    `{"type":"locked","body":{"ok":true}}`,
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

func TestInputLimits(t *testing.T) {
	for _, e := range []InputEvent{
		{Kind: InputMove}, {Kind: InputMove, X: 1, Y: 1}, {Kind: InputButton, Button: 4}, {Kind: InputWheel, DY: -1200},
		{Kind: InputKey, Key: 0x1e}, {Kind: InputKey, Key: 0xe05b}, {Kind: InputRelease},
	} {
		if err := e.Validate(); err != nil {
			t.Errorf("%+v: %v", e, err)
		}
	}
	for _, e := range []InputEvent{
		{}, {Kind: "run"}, {Kind: InputMove, X: -0.01}, {Kind: InputMove, Y: 1.01}, {Kind: InputMove, X: math.NaN()},
		{Kind: InputButton, Button: 5}, {Kind: InputButton, Button: -1}, {Kind: InputWheel, DX: 1201},
		{Kind: InputKey}, {Kind: InputKey, Key: 0x80}, {Kind: InputKey, Key: 0xe000}, {Kind: InputKey, Key: 0x1001},
	} {
		if e.Validate() == nil {
			t.Errorf("accepted %+v", e)
		}
	}
	if (Input{1, make([]InputEvent, MaxEvents+1)}).Validate() == nil {
		t.Error("accepted too many events")
	}
	full := Input{1, slices.Repeat([]InputEvent{{Kind: InputMove, X: 1.0 / 3, Y: 2.0 / 3}}, MaxEvents)}
	if data, err := Encode(full); err != nil || len(data) > MaxText {
		t.Errorf("a full message must fit: %d bytes, %v", len(data), err)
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
	in := Frame{ID: 7, Seq: 9, Captured: time.UnixMilli(1700000000123), Width: 32, Height: 18, Picture: testJPEG(t, 32, 18)}
	data, err := EncodeFrame(FromStudent, in)
	if err != nil {
		t.Fatal(err)
	}
	if out, err := DecodeFrame(FromStudent, data); err != nil || !reflect.DeepEqual(in, out) {
		t.Fatalf("got %+v, %v", out, err)
	}
	for i := range 4 { // format, type and reserved bytes
		bad := bytes.Clone(data)
		bad[i] ^= 0xff
		if _, err := DecodeFrame(FromStudent, bad); err == nil {
			t.Errorf("header byte %d not checked", i)
		}
	}
	lying := bytes.Clone(data)
	lying[21]++
	if _, err := DecodeFrame(FromStudent, lying); err == nil {
		t.Error("JPEG size mismatch accepted")
	}
	if _, err := DecodeFrame(FromStudent, data[:HeaderSize]); err == nil {
		t.Error("frame without image accepted")
	}
	if _, err := DecodeFrame(FromStudent, make([]byte, MaxFrame+1)); err == nil {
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
	b, _ := EncodeFrame(FromStudent, Frame{ID: 1, Width: 8, Height: 8, Picture: testJPEG(f, 8, 8)})
	f.Add(b)
	f.Fuzz(func(t *testing.T, data []byte) { DecodeFrame(FromStudent, data) })
}

// Each side may send only its own kind of picture, the broadcast is limited,
// and only the broadcast may be lossless.
func TestFrameDirections(t *testing.T) {
	f := Frame{ID: 1, Seq: 1, Width: 32, Height: 18, Picture: testJPEG(t, 32, 18)}
	for _, from := range []Direction{FromStudent, FromTeacher} {
		data, err := EncodeFrame(from, f)
		if err != nil {
			t.Fatal(err)
		}
		for _, as := range []Direction{FromStudent, FromTeacher, PairFromStudent, PairFromTeacher} {
			if _, err := DecodeFrame(as, data); (err == nil) != (as == from) {
				t.Errorf("sent as %d, read as %d: %v", from, as, err)
			}
		}
	}
	big := Frame{ID: 1, Width: BroadcastWidth + 1, Height: 720, Picture: testJPEG(t, BroadcastWidth+1, 720)}
	if _, err := EncodeFrame(FromTeacher, big); err == nil {
		t.Error("encoded a broadcast that is too large")
	}
	data, err := EncodeFrame(FromStudent, big)
	if err != nil {
		t.Fatal(err)
	}
	data[1] = frameRules[FromTeacher].kind
	if _, err := DecodeFrame(FromTeacher, data); err == nil {
		t.Error("accepted a broadcast that is too large")
	}
	var sharp bytes.Buffer
	if err := png.Encode(&sharp, image.NewRGBA(image.Rect(0, 0, 32, 18))); err != nil {
		t.Fatal(err)
	}
	f.Picture = sharp.Bytes()
	for _, from := range []Direction{FromStudent, FromTeacher} {
		data, err := EncodeFrame(from, f)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := DecodeFrame(from, data); (err == nil) != (from == FromTeacher) {
			t.Errorf("PNG from %d: %v", from, err)
		}
	}
	if _, err := EncodeFrame(PairFromTeacher, f); err == nil {
		t.Error("pairing can send pictures")
	}
}
