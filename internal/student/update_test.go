package student

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"testing"

	"derslik/internal/protocol"
	"derslik/internal/release"
)

type updateTest struct {
	t       *testing.T
	u       *updater
	conn    *sent
	priv    ed25519.PrivateKey
	applied int
	busy    bool
	states  []UpdateState
}

func newUpdateTest(t *testing.T) *updateTest {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	x := &updateTest{t: t, conn: &sent{}, priv: priv}
	x.u = &updater{inbox: UpdateInbox{Dir: filepath.Join(t.TempDir(), "gelen-guncelleme"), Key: pub, Mode: release.ModeProduction,
		Apply: func() error { x.applied++; return nil }},
		conn: x.conn, log: slog.New(slog.DiscardHandler), version: "0.9.4",
		busy: func() bool { return x.busy }, notify: func(s UpdateState) { x.states = append(x.states, s) }}
	return x
}

func (x *updateTest) file(version string) []byte {
	installer := bytes.Repeat([]byte("k"), protocol.ChunkSize+10)
	var b bytes.Buffer
	if err := release.Write(&b, release.Header{Version: version, Mode: release.ModeProduction, Size: int64(len(installer))}, bytes.NewReader(installer), x.priv); err != nil {
		x.t.Fatal(err)
	}
	return b.Bytes()
}

// send plays a whole update from the teacher.
func (x *updateTest) send(id uint32, version string, data []byte) error {
	ctx := context.Background()
	if err := x.u.offer(ctx, protocol.UpdateOffer{UpdateID: id, Version: version, Size: int64(len(data))}); err != nil {
		return err
	}
	for seq := uint32(0); len(data) > 0; seq++ {
		n := min(len(data), protocol.ChunkSize)
		if err := x.u.chunk(ctx, &protocol.UpdateChunk{UpdateID: id, Seq: seq, Data: data[:n]}); err != nil {
			return err
		}
		data = data[n:]
	}
	return x.u.end(ctx, protocol.UpdateEnd{UpdateID: id})
}

func (x *updateTest) result() protocol.UpdateResult {
	for i := len(x.conn.msgs) - 1; i >= 0; i-- {
		if r, ok := x.conn.msgs[i].(protocol.UpdateResult); ok {
			return r
		}
	}
	x.t.Fatal("no result")
	return protocol.UpdateResult{}
}

func TestUpdateIsStaged(t *testing.T) {
	x := newUpdateTest(t)
	data := x.file("0.10.0")
	if err := x.send(1, "0.10.0", data); err != nil {
		t.Fatal(err)
	}
	if r := x.result(); !r.OK || x.applied != 1 {
		t.Fatalf("result %+v, applied %d", r, x.applied)
	}
	if got, err := os.ReadFile(filepath.Join(x.u.inbox.Dir, StagedName)); err != nil || !bytes.Equal(got, data) {
		t.Fatalf("staged: %v", err)
	}
	if n := names(t, x.u.inbox.Dir); len(n) != 1 {
		t.Fatalf("left behind: %v", n)
	}
	if s := x.states[len(x.states)-1]; s.State != UpdateInstallingState {
		t.Fatalf("state %+v", s)
	}
}

func TestUpdateRefused(t *testing.T) {
	for name, c := range map[string]struct {
		set     func(x *updateTest)
		version string
	}{
		"not newer": {func(*updateTest) {}, "0.9.4"},
		"older":     {func(*updateTest) {}, "0.9.0"},
		"locked":    {func(x *updateTest) { x.busy = true }, "0.10.0"},
		"portable":  {func(x *updateTest) { x.u.inbox.Portable = true }, "0.10.0"},
		"no key":    {func(x *updateTest) { x.u.inbox.Key = nil }, "0.10.0"},
		"no task":   {func(x *updateTest) { x.u.inbox.Apply = nil }, "0.10.0"},
	} {
		x := newUpdateTest(t)
		c.set(x)
		if err := x.u.offer(context.Background(), protocol.UpdateOffer{UpdateID: 1, Version: c.version, Size: 100}); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if r := x.result(); r.OK || r.Reason == "" {
			t.Errorf("%s: %+v", name, r)
		}
		// Pieces of a refused update are dropped quietly.
		if err := x.u.chunk(context.Background(), &protocol.UpdateChunk{UpdateID: 1, Data: []byte("a")}); err != nil {
			t.Errorf("%s: %v", name, err)
		}
		if n := names(t, x.u.inbox.Dir); len(n) != 0 || x.applied != 0 {
			t.Errorf("%s: %v, applied %d", name, n, x.applied)
		}
	}
}

func TestBadUpdateIsNotApplied(t *testing.T) {
	x := newUpdateTest(t)
	data := x.file("0.10.0")
	data[len(data)/2] ^= 1
	if err := x.send(1, "0.10.0", data); err != nil {
		t.Fatal(err)
	}
	if r := x.result(); r.OK || x.applied != 0 {
		t.Fatalf("result %+v, applied %d", r, x.applied)
	}
	// The file says another version than the offer.
	if err := x.send(2, "0.11.0", x.file("0.10.0")); err != nil {
		t.Fatal(err)
	}
	if r := x.result(); r.OK || x.applied != 0 {
		t.Fatalf("result %+v, applied %d", r, x.applied)
	}
	if n := names(t, x.u.inbox.Dir); len(n) != 0 {
		t.Fatalf("left behind: %v", n)
	}
	if s := x.states[len(x.states)-1]; s.State != UpdateFailedState || s.Error == "" {
		t.Fatalf("state %+v", s)
	}
}

func TestUpdateApplyFails(t *testing.T) {
	x := newUpdateTest(t)
	x.u.inbox.Apply = func() error { return errors.New("görev yok") }
	if err := x.send(1, "0.10.0", x.file("0.10.0")); err != nil {
		t.Fatal(err)
	}
	if r := x.result(); r.OK {
		t.Fatalf("result %+v", r)
	}
	if n := names(t, x.u.inbox.Dir); len(n) != 0 {
		t.Fatalf("left behind: %v", n)
	}
}

func TestUpdateOutOfOrder(t *testing.T) {
	ctx := context.Background()
	offer := protocol.UpdateOffer{UpdateID: 1, Version: "0.10.0", Size: 4}
	for name, run := range map[string]func(u *updater) error{
		"piece first": func(u *updater) error { return u.chunk(ctx, &protocol.UpdateChunk{UpdateID: 1, Data: []byte("a")}) },
		"end first":   func(u *updater) error { return u.end(ctx, protocol.UpdateEnd{UpdateID: 1}) },
		"wrong seq": func(u *updater) error {
			u.offer(ctx, offer)
			return u.chunk(ctx, &protocol.UpdateChunk{UpdateID: 1, Seq: 1, Data: []byte("a")})
		},
		"too long": func(u *updater) error {
			u.offer(ctx, offer)
			return u.chunk(ctx, &protocol.UpdateChunk{UpdateID: 1, Data: []byte("abcde")})
		},
		"short": func(u *updater) error {
			u.offer(ctx, offer)
			u.chunk(ctx, &protocol.UpdateChunk{UpdateID: 1, Data: []byte("abc")})
			return u.end(ctx, protocol.UpdateEnd{UpdateID: 1})
		},
		"other id": func(u *updater) error {
			u.offer(ctx, offer)
			return u.chunk(ctx, &protocol.UpdateChunk{UpdateID: 2, Data: []byte("a")})
		},
	} {
		x := newUpdateTest(t)
		if err := run(x.u); !errors.Is(err, protocol.ErrInvalid) {
			t.Errorf("%s: %v", name, err)
		}
		x.u.stop()
		if n := names(t, x.u.inbox.Dir); len(n) != 0 {
			t.Errorf("%s: left behind %v", name, n)
		}
	}
}

func TestUpdateCancelledAndStopped(t *testing.T) {
	ctx := context.Background()
	x := newUpdateTest(t)
	x.u.offer(ctx, protocol.UpdateOffer{UpdateID: 1, Version: "0.10.0", Size: 4})
	x.u.chunk(ctx, &protocol.UpdateChunk{UpdateID: 1, Data: []byte("ab")})
	x.u.cancel(protocol.UpdateCancel{UpdateID: 1})
	if n := names(t, x.u.inbox.Dir); len(n) != 0 {
		t.Fatalf("cancel left %v", n)
	}
	x.u.offer(ctx, protocol.UpdateOffer{UpdateID: 2, Version: "0.10.0", Size: 4})
	x.u.chunk(ctx, &protocol.UpdateChunk{UpdateID: 2, Data: []byte("ab")})
	x.u.stop() // the connection ended
	if n := names(t, x.u.inbox.Dir); len(n) != 0 || x.applied != 0 {
		t.Fatalf("stop left %v", n)
	}
}

func TestLastOutcome(t *testing.T) {
	in := UpdateInbox{ResultFile: filepath.Join(t.TempDir(), "son.json")}
	if in.lastOutcome() != nil {
		t.Fatal("outcome without a file")
	}
	os.WriteFile(in.ResultFile, []byte(`{"version":"0.10.0","error":"Disk dolu","at":"2026-12-22T10:00:00Z"}`), 0o644)
	if o := in.lastOutcome(); o == nil || o.Version != "0.10.0" || o.Error != "Disk dolu" {
		t.Fatalf("%+v", o)
	}
	os.WriteFile(in.ResultFile, []byte(`{"version":"x\n","error":"a"}`), 0o644)
	if in.lastOutcome() != nil {
		t.Fatal("invalid outcome passed on")
	}
}

// fakeTeacher plays a teacher of another protocol: only update messages.
type fakeTeacher struct {
	sent
	in []any
}

func (f *fakeTeacher) Recv(context.Context) (protocol.Message, protocol.Binary, error) {
	if len(f.in) == 0 {
		return nil, nil, errors.New("closed")
	}
	next := f.in[0]
	f.in = f.in[1:]
	if b, ok := next.(protocol.Binary); ok {
		return nil, b, nil
	}
	return next.(protocol.Message), nil, nil
}

func TestUpdateOnlyTakesNothingElse(t *testing.T) {
	x := newUpdateTest(t)
	data := x.file("0.10.0")
	ft := &fakeTeacher{in: []any{protocol.UpdateOffer{UpdateID: 1, Version: "0.10.0", Size: int64(len(data))},
		&protocol.UpdateChunk{UpdateID: 1, Data: data[:protocol.ChunkSize]}, &protocol.UpdateChunk{UpdateID: 1, Seq: 1, Data: data[protocol.ChunkSize:]},
		protocol.UpdateEnd{UpdateID: 1}}}
	x.u.conn = ft
	if err := x.u.updateOnly(context.Background(), ft); !errors.Is(err, errUpdate) {
		t.Fatalf("ended with %v", err)
	}
	if x.applied != 1 {
		t.Fatal("not applied")
	}

	x = newUpdateTest(t)
	ft = &fakeTeacher{in: []any{protocol.WatchStart{WatchID: 1, MaxWidth: 320, MaxHeight: 180, FPS: 1}}}
	x.u.conn = ft
	if err := x.u.updateOnly(context.Background(), ft); !errors.Is(err, errUpdate) || len(ft.msgs) != 0 {
		t.Fatalf("a watch was taken: %v, %v", err, ft.msgs)
	}
}
