package protocol

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

func TestChatMessagesTravelOneWay(t *testing.T) {
	student := []Message{HandRaise{Up: true}, ChatSend{To: ChatToTeacher, Text: "Soru sorabilir miyim?"}, ChatSend{To: ChatToClass, Text: "Merhaba"}}
	teacher := []Message{ChatSettings{Hand: true, Class: true}, HandDown{},
		ChatPost{ID: 1, Room: RoomClass, From: "Ayşe Yılmaz", Text: "Merhaba", At: 1}, ChatPost{ID: 2, Room: RoomPrivate, From: "Ayşe Yılmaz", Mine: true, Text: "Tamam", At: 2},
		ChatPost{ID: 3, Room: RoomPrivate, Teacher: true, Text: "Peki", At: 3},
		ChatDelete{ID: 1}, ChatRefused{Reason: RefusedSlow}}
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

func TestChatTextIsChecked(t *testing.T) {
	for _, s := range []string{"", "   ", "iki\nsatır", "sekme\tvar", strings.Repeat("ş", MaxChat+1), "\xff"} {
		if ValidChat(s) {
			t.Errorf("accepted %q", s)
		}
	}
	if !ValidChat(strings.Repeat("ş", MaxChat)) || !ValidChat("Ödev ne zaman? 🙂") {
		t.Error("refused good text")
	}
	if got := CleanChat("  merhaba  "); got != "merhaba" {
		t.Errorf("CleanChat = %q", got)
	}
	if CleanChat("a\nb") != "" {
		t.Error("CleanChat kept a line break")
	}
	bad := []Message{ChatSend{To: "all", Text: "x"}, ChatSend{To: ChatToClass, Text: " x"},
		ChatPost{ID: 0, Room: RoomClass, Text: "x", At: 1}, ChatPost{ID: 1, Room: "x", Text: "x", At: 1},
		ChatPost{ID: 1, Room: RoomClass, From: "a\nb", Text: "x", At: 1}, ChatPost{ID: 1, Room: RoomClass, From: "A", Text: "x"},
		ChatPost{ID: 1, Room: RoomClass, Text: "nameless but not the teacher", At: 1},
		ChatPost{ID: 1, Room: RoomClass, From: "A", Teacher: true, Text: "x", At: 1},
		ChatDelete{}, ChatRefused{Reason: "x"}}
	for _, m := range bad {
		if m.Validate() == nil {
			t.Errorf("accepted %+v", m)
		}
	}
}
