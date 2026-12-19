package student

import (
	"context"
	"slices"
	"testing"

	"derslik/internal/protocol"
)

// Windows sees one file in two names that differ only in case: the second
// fails the sending instead of replacing the first.
func TestReceiverCase(t *testing.T) {
	ctx := context.Background()
	r, conn, _ := newReceiver(t)
	r.start(ctx, protocol.FilesStart{TransferID: 1, Name: "a", Files: 2, Bytes: 2})
	r.entry(ctx, protocol.FileEntry{TransferID: 1, Path: "Ödev.txt", Size: 1})
	r.chunk(ctx, chunk(1, 0, "x"))
	if err := r.entry(ctx, protocol.FileEntry{TransferID: 1, Path: "ÖDEV.txt", Size: 1}); err != nil {
		t.Fatal(err)
	}
	if want := (protocol.FilesResult{TransferID: 1, Reason: protocol.ReasonWriteFailed}); !slices.Contains(conn.msgs, protocol.Message(want)) {
		t.Fatalf("sent %+v", conn.msgs)
	}
}
