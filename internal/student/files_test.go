package student

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"derslik/internal/protocol"
)

type sent struct{ msgs []protocol.Message }

func (s *sent) Send(_ context.Context, m protocol.Message) error {
	s.msgs = append(s.msgs, m)
	return nil
}
func (s *sent) SendFrame(context.Context, []byte) error { return nil }

type notes []string

func (n *notes) Receiving(name string, done, total int64) {}
func (n *notes) Received(name, folder string)             { *n = append(*n, "received") }
func (n *notes) Failed(name, reason string)               { *n = append(*n, "failed "+reason) }

func newReceiver(t *testing.T) (*receiver, *sent, *notes) {
	conn, n := &sent{}, &notes{}
	return &receiver{inbox: Inbox{Dir: filepath.Join(t.TempDir(), "Sınıf"), Notice: n}, conn: conn, log: slog.New(slog.DiscardHandler)}, conn, n
}

func names(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	var out []string
	for _, e := range entries {
		out = append(out, e.Name())
	}
	return out
}

func chunk(id, seq uint32, data string) *protocol.Chunk {
	return &protocol.Chunk{TransferID: id, Seq: seq, Data: []byte(data)}
}

// A teacher that breaks the order of a sending loses the connection, and
// nothing of it stays.
func TestReceiverRejects(t *testing.T) {
	ctx := context.Background()
	start := protocol.FilesStart{TransferID: 1, Name: "a", Files: 2, Bytes: 4}
	for name, run := range map[string]func(r *receiver) error{
		"entry first": func(r *receiver) error { return r.entry(ctx, protocol.FileEntry{TransferID: 1, Path: "a", Size: 1}) },
		"other id": func(r *receiver) error {
			r.start(ctx, start)
			return r.entry(ctx, protocol.FileEntry{TransferID: 2, Path: "a", Size: 1})
		},
		"too many bytes": func(r *receiver) error {
			r.start(ctx, start)
			return r.entry(ctx, protocol.FileEntry{TransferID: 1, Path: "a", Size: 5})
		},
		"too many files": func(r *receiver) error {
			r.start(ctx, start)
			r.entry(ctx, protocol.FileEntry{TransferID: 1, Path: "a", Dir: true})
			r.entry(ctx, protocol.FileEntry{TransferID: 1, Path: "a/b", Dir: true})
			return r.entry(ctx, protocol.FileEntry{TransferID: 1, Path: "a/c", Dir: true})
		},
		"file cut short": func(r *receiver) error {
			r.start(ctx, start)
			r.entry(ctx, protocol.FileEntry{TransferID: 1, Path: "a", Size: 2})
			r.chunk(ctx, chunk(1, 0, "x"))
			return r.entry(ctx, protocol.FileEntry{TransferID: 1, Path: "b", Size: 2})
		},
		"piece out of order": func(r *receiver) error {
			r.start(ctx, start)
			r.entry(ctx, protocol.FileEntry{TransferID: 1, Path: "a", Size: 4})
			return r.chunk(ctx, chunk(1, 1, "xx"))
		},
		"piece too long": func(r *receiver) error {
			r.start(ctx, start)
			r.entry(ctx, protocol.FileEntry{TransferID: 1, Path: "a", Size: 1})
			return r.chunk(ctx, chunk(1, 0, "xx"))
		},
		"end too soon": func(r *receiver) error {
			r.start(ctx, start)
			r.entry(ctx, protocol.FileEntry{TransferID: 1, Path: "a", Size: 4})
			return r.end(ctx, protocol.FilesEnd{TransferID: 1})
		},
	} {
		t.Run(name, func(t *testing.T) {
			r, _, _ := newReceiver(t)
			if err := run(r); !errors.Is(err, protocol.ErrInvalid) {
				t.Fatalf("err = %v", err)
			}
			r.stop()
			if got := names(t, r.inbox.Dir); len(got) != 0 {
				t.Fatalf("left %q", got)
			}
		})
	}
}

// A name that comes twice fails the sending instead of replacing the first;
// the rest of it is skipped without breaking the connection.
func TestReceiverTwice(t *testing.T) {
	ctx := context.Background()
	r, conn, n := newReceiver(t)
	r.start(ctx, protocol.FilesStart{TransferID: 1, Name: "a", Files: 3, Bytes: 2})
	for _, m := range []protocol.FileEntry{{TransferID: 1, Path: "a", Size: 1}, {TransferID: 1, Path: "a", Size: 1}} {
		if err := r.entry(ctx, m); err != nil {
			t.Fatal(err)
		}
		if err := r.chunk(ctx, chunk(1, 0, "x")); err != nil && r.cur != nil {
			t.Fatal(err)
		}
	}
	if err := r.chunk(ctx, chunk(1, 1, "y")); err != nil {
		t.Fatal("rest of a failed sending broke the connection:", err)
	}
	if err := r.end(ctx, protocol.FilesEnd{TransferID: 1}); err != nil {
		t.Fatal(err)
	}
	if want := (protocol.FilesResult{TransferID: 1, Reason: protocol.ReasonWriteFailed}); !slices.Contains(conn.msgs, protocol.Message(want)) {
		t.Fatalf("sent %+v", conn.msgs)
	}
	if !slices.Equal(*n, []string{"failed write_failed"}) {
		t.Fatalf("notice %q", *n)
	}
	if got := names(t, r.inbox.Dir); len(got) != 0 {
		t.Fatalf("left %q", got)
	}
}

func TestReceiverKeepsAndCleans(t *testing.T) {
	ctx := context.Background()
	r, conn, n := newReceiver(t)
	if err := os.MkdirAll(filepath.Join(r.inbox.Dir, stagePrefix+"eski", "x"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(r.inbox.Dir, "a.txt"), []byte("öğrencinin"), 0o644); err != nil {
		t.Fatal(err)
	}
	r.start(ctx, protocol.FilesStart{TransferID: 1, Name: "a.txt", Files: 1, Bytes: 2})
	for _, err := range []error{
		r.entry(ctx, protocol.FileEntry{TransferID: 1, Path: "a.txt", Size: 2}),
		r.chunk(ctx, chunk(1, 0, "ok")),
		r.end(ctx, protocol.FilesEnd{TransferID: 1}),
	} {
		if err != nil {
			t.Fatal(err)
		}
	}
	if got := names(t, r.inbox.Dir); !slices.Equal(got, []string{"a (2).txt", "a.txt"}) {
		t.Fatalf("inbox %q", got)
	}
	if b, _ := os.ReadFile(filepath.Join(r.inbox.Dir, "a.txt")); string(b) != "öğrencinin" {
		t.Fatal("the student's own file changed")
	}
	if !slices.Equal(*n, []string{"received"}) || len(conn.msgs) != 1 || conn.msgs[0] != protocol.Message(protocol.FilesResult{TransferID: 1, OK: true}) {
		t.Fatalf("notice %q, sent %+v", *n, conn.msgs)
	}
}

func TestReceiverWithoutInbox(t *testing.T) {
	ctx := context.Background()
	conn := &sent{}
	r := &receiver{conn: conn, log: slog.New(slog.DiscardHandler)}
	r.start(ctx, protocol.FilesStart{TransferID: 1, Name: "a", Files: 1, Bytes: 1})
	if err := r.entry(ctx, protocol.FileEntry{TransferID: 1, Path: "a", Size: 1}); err != nil {
		t.Fatal(err)
	}
	if len(conn.msgs) != 1 || conn.msgs[0] != protocol.Message(protocol.FilesResult{TransferID: 1, Reason: protocol.ReasonWriteFailed}) {
		t.Fatalf("sent %+v", conn.msgs)
	}
}
