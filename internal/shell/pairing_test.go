package shell

import (
	"encoding/base64"
	"encoding/json"
	"net/netip"
	"reflect"
	"testing"
	"time"

	"derslik/internal/identity"
	"derslik/internal/student"
)

// The elevated program gets its input from one without rights.
func TestParseRecord(t *testing.T) {
	good := student.Record{Teacher: identity.Fingerprint{1}, TeacherName: "ÖĞRETMEN 1", PairedAt: time.Now().UTC()}
	arg := func(change func(*student.Record)) string {
		r := good
		change(&r)
		data, err := json.Marshal(r)
		if err != nil {
			t.Fatal(err)
		}
		return base64.RawURLEncoding.EncodeToString(data)
	}
	if r, err := parseRecord(arg(func(*student.Record) {})); err != nil || !reflect.DeepEqual(r, good) {
		t.Fatalf("%+v, %v", r, err)
	}
	if _, err := parseRecord(arg(func(r *student.Record) { r.Address = netip.MustParseAddr("192.168.1.5") })); err != nil {
		t.Fatal(err)
	}
	for name, bad := range map[string]string{
		"empty": "", "text": "x!", "no teacher": arg(func(r *student.Record) { r.Teacher = identity.Fingerprint{} }),
		"name": arg(func(r *student.Record) { r.TeacherName = "a\nb" }), "time": arg(func(r *student.Record) { r.PairedAt = time.Time{} }),
		"public address": arg(func(r *student.Record) { r.Address = netip.MustParseAddr("8.8.8.8") }),
	} {
		if _, err := parseRecord(bad); err == nil {
			t.Errorf("accepted: %s", name)
		}
	}
}
