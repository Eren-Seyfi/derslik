package protocol

import (
	"bytes"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"derslik/internal/release"
)

func TestUpdateMessagesKeepTheirDirection(t *testing.T) {
	student := []Message{UpdateRequest{}, UpdateResult{UpdateID: 3, OK: true}, UpdateResult{UpdateID: 3, Reason: "Disk dolu"},
		Hello{Protocol: Version, AppVersion: "0.10.0", Hostname: "PC", LastUpdate: &UpdateOutcome{Version: "0.10.0", Error: "olmadı", At: time.UnixMilli(1700000000000).UTC()}}}
	teacher := []Message{UpdateOffer{UpdateID: 3, Version: "0.10.0", Size: 10}, UpdateEnd{UpdateID: 3}, UpdateCancel{UpdateID: 3},
		Welcome{Protocol: Version, AppVersion: "0.10.0"}}
	for _, c := range []struct {
		msgs     []Message
		from, to Direction
	}{{student, FromStudent, FromTeacher}, {teacher, FromTeacher, FromStudent}} {
		for _, m := range c.msgs {
			data, err := Encode(m)
			if err != nil {
				t.Fatalf("%T: %v", m, err)
			}
			if got, err := Decode(c.from, data); err != nil || !reflect.DeepEqual(got, m) {
				t.Errorf("%T: got %+v, %v", m, got, err)
			}
			if _, err := Decode(c.to, data); !errors.Is(err, ErrInvalid) {
				t.Errorf("%T accepted the other way", m)
			}
		}
	}
}

func TestUpdateMessagesAreChecked(t *testing.T) {
	for _, m := range []Message{
		UpdateOffer{Version: "0.10.0", Size: 10},
		UpdateOffer{UpdateID: 1, Version: "0.10.0", Size: 0},
		UpdateOffer{UpdateID: 1, Version: "0.10.0", Size: release.MaxSize + 1},
		UpdateOffer{UpdateID: 1, Version: strings.Repeat("1", 33), Size: 10},
		UpdateOffer{UpdateID: 1, Version: "1.0", Size: 10},
		UpdateEnd{}, UpdateCancel{},
		UpdateResult{UpdateID: 1, Reason: strings.Repeat("a", 201)},
		UpdateResult{UpdateID: 1, Reason: "a\nb"},
		UpdateResult{UpdateID: 1, OK: true, Reason: "neden"},
		Hello{Protocol: Version, Hostname: "PC", LastUpdate: &UpdateOutcome{Version: "x"}},
		Hello{Protocol: Version, Hostname: "PC", LastUpdate: &UpdateOutcome{Version: "0.10.0", Error: strings.Repeat("a", 201)}},
		Welcome{Protocol: Version, AppVersion: strings.Repeat("1", 33)},
	} {
		if _, err := Encode(m); !errors.Is(err, ErrInvalid) {
			t.Errorf("%+v accepted", m)
		}
	}
}

// The update messages and what comes before them are frozen: a newer teacher
// must be able to update an older student. This pins their encoding.
func TestUpdateWireFormatIsFrozen(t *testing.T) {
	for m, want := range map[Message]string{
		Welcome{Protocol: 9, AppVersion: "1.2.3"}:                 `{"type":"welcome","body":{"protocol":9,"appVersion":"1.2.3"}}`,
		UpdateOffer{UpdateID: 2, Version: "1.2.3", Size: 5}:       `{"type":"update_offer","body":{"updateId":2,"version":"1.2.3","size":5}}`,
		UpdateEnd{UpdateID: 2}:                                    `{"type":"update_end","body":{"updateId":2}}`,
		UpdateCancel{UpdateID: 2}:                                 `{"type":"update_cancel","body":{"updateId":2}}`,
		UpdateRequest{}:                                           `{"type":"update_request","body":{}}`,
		UpdateResult{UpdateID: 2, OK: false, Reason: "Disk dolu"}: `{"type":"update_result","body":{"updateId":2,"ok":false,"reason":"Disk dolu"}}`,
	} {
		data, err := Encode(m)
		if err != nil || string(data) != want {
			t.Errorf("%T: %s, %v", m, data, err)
		}
	}
	// An old student's hello has no lastUpdate.
	if m, err := Decode(FromStudent, []byte(`{"type":"hello","body":{"protocol":6,"appVersion":"0.9.4","hostname":"PC"}}`)); err != nil || m.(Hello).LastUpdate != nil {
		t.Fatalf("%+v, %v", m, err)
	}
}

func TestUpdateChunk(t *testing.T) {
	data, err := EncodeUpdateChunk(UpdateChunk{UpdateID: 7, Seq: 2, Data: []byte("abc")})
	if err != nil {
		t.Fatal(err)
	}
	b, err := DecodeBinary(FromTeacher, data)
	if c, ok := b.(*UpdateChunk); err != nil || !ok || c.UpdateID != 7 || c.Seq != 2 || !bytes.Equal(c.Data, []byte("abc")) {
		t.Fatalf("%+v, %v", b, err)
	}
	if _, err := DecodeBinary(FromStudent, data); err == nil {
		t.Fatal("update piece accepted from a student")
	}
	for _, bad := range []UpdateChunk{{Seq: 1, Data: []byte("a")}, {UpdateID: 1}, {UpdateID: 1, Data: make([]byte, ChunkSize+1)}} {
		if _, err := EncodeUpdateChunk(bad); err == nil {
			t.Errorf("%+v encoded", bad)
		}
	}
}
