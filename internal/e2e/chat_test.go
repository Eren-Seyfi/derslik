package e2e

import (
	"slices"
	"testing"
	"time"

	"derslik/internal/protocol"
	"derslik/internal/student"
	"derslik/internal/teacher"
)

func (p *pupil) chat() student.ChatState { return p.agent.Load().Chat.State() }

func texts(ms []student.ChatMessage) []string {
	out := []string{}
	for _, m := range ms {
		out = append(out, m.Text)
	}
	return out
}

func (l *lab) chatView() teacher.ChatView { return l.svc.State().Chat }

// Students write to the teacher and to the class; the teacher passes class
// messages on under its own name for the computer, and decides what is open.
func TestChat(t *testing.T) {
	l := newLab(t, func(l *lab) { l.chatGap = 300 * time.Millisecond })
	a, b := l.pupil("PC-A"), l.pupil("PC-B")
	l.pair(a)
	l.pair(b)
	l.run(a)
	l.run(b)
	l.status("PC-A", teacher.StatusOnline)
	l.status("PC-B", teacher.StatusOnline)
	idA, idB := l.device("PC-A").ID, l.device("PC-B").ID
	l.ok(l.svc.RenameDevice(idA, "Ayşe"))

	// Everything starts closed.
	if err := a.agent.Load().SendChat(protocol.ChatToClass, "Merhaba"); err == nil {
		t.Fatal("sent while closed")
	}
	a.agent.Load().RaiseHand(true)
	time.Sleep(200 * time.Millisecond)
	if len(l.chatView().Hands) != 0 {
		t.Fatal("hand up while closed")
	}

	l.ok(l.svc.SetChatSettings(teacher.ChatSettings{Hand: true, Private: true, Class: true}))
	eventually(t, "settings", func() bool { s := a.chat().Settings; return s.Hand && s.Private && s.Class })

	// A class message reaches everybody, with the name the teacher gave.
	l.ok(a.agent.Load().SendChat(protocol.ChatToClass, "Merhaba"))
	eventually(t, "class message", func() bool { return len(b.chat().Class) == 1 })
	if m := b.chat().Class[0]; m.From != "Ayşe" || m.Mine || m.Teacher {
		t.Fatalf("b got %+v", m)
	}
	eventually(t, "own copy", func() bool { return len(a.chat().Class) == 1 && a.chat().Class[0].Mine })
	if v := l.chatView(); len(v.Class) != 1 || v.Class[0].From != "Ayşe" || v.Class[0].FromID != idA {
		t.Fatalf("teacher sees %+v", v.Class)
	}

	// Sent again at once: too soon.
	l.ok(a.agent.Load().SendChat(protocol.ChatToClass, "Bir daha"))
	eventually(t, "refused", func() bool { return a.chat().Refused == protocol.RefusedSlow })
	time.Sleep(400 * time.Millisecond)

	// Private messages stay between the two.
	l.ok(a.agent.Load().SendChat(protocol.ChatToTeacher, "Bir sorum var"))
	eventually(t, "private at teacher", func() bool { return l.device("PC-A").Unread == 1 })
	msgs, err := l.svc.PrivateChat(idA)
	l.ok(err)
	if len(msgs) != 1 || msgs[0].Text != "Bir sorum var" || msgs[0].Teacher {
		t.Fatalf("private %+v", msgs)
	}
	if l.device("PC-A").Unread != 0 {
		t.Fatal("still unread after reading")
	}
	l.ok(l.svc.SendPrivateChat(idB, "Sana bir not"))
	eventually(t, "private at b", func() bool { return len(b.chat().Private) == 1 && b.chat().Private[0].Teacher })
	if got := texts(a.chat().Private); !slices.Equal(got, []string{"Bir sorum var"}) {
		t.Fatalf("a sees %v", got)
	}

	// The teacher writes to the class, and takes a message away.
	l.ok(l.svc.SendClassChat("Herkese merhaba"))
	eventually(t, "teacher to class", func() bool { return len(b.chat().Class) == 2 && b.chat().Class[1].Teacher })
	l.ok(l.svc.DeleteClassChat(l.chatView().Class[0].ID))
	eventually(t, "deleted", func() bool { return slices.Equal(texts(b.chat().Class), []string{"Herkese merhaba"}) })
	eventually(t, "deleted at a", func() bool { return slices.Equal(texts(a.chat().Class), []string{"Herkese merhaba"}) })

	// A hand goes up, and comes down when the teacher gives the word.
	a.agent.Load().RaiseHand(true)
	eventually(t, "hand", func() bool { return slices.Equal(l.chatView().Hands, []string{idA}) && l.device("PC-A").HandUp })
	eventually(t, "hand at a", func() bool { return a.chat().HandUp })
	l.ok(l.svc.LowerHand(idA))
	eventually(t, "hand down", func() bool { return !a.chat().HandUp && len(l.chatView().Hands) == 0 })

	// One who comes late gets what was said; one who comes back gets it once.
	late := l.pupil("PC-LATE")
	l.pair(late)
	l.run(late)
	eventually(t, "history", func() bool { return slices.Equal(texts(late.chat().Class), []string{"Herkese merhaba"}) })
	a.stop()
	eventually(t, "a gone", func() bool { return l.device("PC-A").Status == teacher.StatusOffline })
	l.run(a)
	eventually(t, "a back", func() bool { return a.chat().Connected && len(a.chat().Class) == 1 })
	time.Sleep(200 * time.Millisecond)
	if got := texts(a.chat().Class); !slices.Equal(got, []string{"Herkese merhaba"}) {
		t.Fatalf("after reconnect %v", got)
	}
	if len(a.chat().Private) != 0 {
		t.Fatal("private messages sent again")
	}

	// Closing the class chat stops sending there; a raised hand falls with "hand".
	b.agent.Load().RaiseHand(true)
	eventually(t, "b hand", func() bool { return len(l.chatView().Hands) == 1 })
	l.ok(l.svc.SetChatSettings(teacher.ChatSettings{Private: true}))
	eventually(t, "closed", func() bool { return !b.chat().Settings.Class && !b.chat().HandUp })
	if len(l.chatView().Hands) != 0 {
		t.Fatal("hands kept")
	}
	if err := b.agent.Load().SendChat(protocol.ChatToClass, "x"); err == nil {
		t.Fatal("sent to a closed class")
	}
}

// Private messages are never sent again to a new connection: another person
// may sit at the computer, and its name proves nothing. The teacher keeps
// them, and cannot write to a student that is away.
func TestPrivateChatIsNotSentAgain(t *testing.T) {
	l := newLab(t)
	a := l.pupil("Ayşe")
	l.pair(a)
	l.run(a)
	l.status("Ayşe", teacher.StatusOnline)
	id := l.device("Ayşe").ID
	l.ok(l.svc.SendPrivateChat(id, "Yarın sınav var"))
	eventually(t, "private", func() bool { return len(a.chat().Private) == 1 })

	a.stop()
	eventually(t, "gone", func() bool { return l.device("Ayşe").Status == teacher.StatusOffline })
	a.name = "Mehmet"
	l.run(a)
	eventually(t, "back", func() bool { return a.chat().Connected })
	time.Sleep(300 * time.Millisecond)
	if got := a.chat().Private; len(got) != 0 {
		t.Fatalf("Mehmet sees %v", texts(got))
	}
	if msgs, _ := l.svc.PrivateChat(id); len(msgs) != 1 {
		t.Fatalf("teacher kept %v", msgs)
	}
	a.stop()
	// The name follows the student's, as long as the teacher has not changed it.
	eventually(t, "gone again", func() bool { return l.device("Mehmet").Status == teacher.StatusOffline })
	if err := l.svc.SendPrivateChat(id, "Orada mısın?"); err == nil {
		t.Fatal("wrote to a student that is away")
	}
}

// What the class said stays with that lesson: one who connects after it
// ended does not get it.
func TestClassChatEndsWithTheLesson(t *testing.T) {
	l := newLab(t)
	a := l.pupil("PC-A")
	l.pair(a)
	l.run(a)
	l.status("PC-A", teacher.StatusOnline)
	l.ok(l.svc.SendClassChat("Dersten önce"))
	eventually(t, "before", func() bool { return len(a.chat().Class) == 1 })
	l.ok(l.svc.StartLesson())
	if got := l.chatView().Class; len(got) != 0 {
		t.Fatalf("kept from before the lesson %v", got)
	}
	l.ok(l.svc.SendClassChat("Bu dersin notu"))
	eventually(t, "sent", func() bool { return len(a.chat().Class) == 2 })
	l.ok(l.svc.StopLesson())
	if got := l.chatView().Class; len(got) != 0 {
		t.Fatalf("teacher kept %v", got)
	}
	late := l.pupil("PC-LATE")
	l.pair(late)
	l.run(late)
	eventually(t, "late connected", func() bool { return late.chat().Connected })
	time.Sleep(300 * time.Millisecond)
	if got := late.chat().Class; len(got) != 0 {
		t.Fatalf("late got %v", texts(got))
	}
}
