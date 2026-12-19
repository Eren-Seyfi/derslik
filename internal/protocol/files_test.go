package protocol

import (
	"bytes"
	"errors"
	"strings"
	"testing"
)

func TestValidPath(t *testing.T) {
	for _, p := range []string{"a", "Ödev.docx", "Proje/src/main.go", ".gitignore", "a b/c.d.e", "CONSOLE.txt", "COM10",
		strings.Repeat("ş", 255), strings.TrimSuffix(strings.Repeat("a/", MaxPathDepth), "/")} {
		if !ValidPath(p) {
			t.Errorf("rejected %q", p)
		}
	}
	for _, p := range []string{"", "/a", "a/", "a//b", "..", "a/../b", ".", "./a", `a\b`, "C:", "C:/x", "a:stream",
		"CON", "con.txt", "Proje/NUL", "lpt1.log", "COM¹", "AUX .txt", "a.", "a ", " a", "a\x00b", "a\nb", "a\x7fb",
		"ödev\u202efdp.exe", "a*b", "a?b", `a"b`, "a<b", "a>b", "a|b", "\xff",
		strings.Repeat("a", 256), strings.Repeat("a/", MaxPathDepth) + "a", strings.Repeat("abcd/", MaxPath/5) + "x", strings.Repeat(strings.Repeat("a", 250)+"/", 5) + "a"} {
		if ValidPath(p) {
			t.Errorf("accepted %q", p)
		}
	}
}

func TestFilesLimits(t *testing.T) {
	for _, m := range []Message{
		FilesStart{0, "a", 1, 0}, FilesStart{1, "", 1, 0}, FilesStart{1, "a", 0, 0}, FilesStart{1, "a", MaxTransferFiles + 1, 0},
		FilesStart{1, "a", 1, -1}, FilesStart{1, "a", 1, MaxTransferBytes + 1},
		FileEntry{1, "a/../b", 1, false}, FileEntry{1, "a", -1, false}, FileEntry{1, "a", 1, true},
		FilesResult{1, true, ReasonNoSpace}, FilesResult{1, false, ""}, FilesResult{1, false, "x"},
	} {
		if m.Validate() == nil {
			t.Errorf("accepted %+v", m)
		}
	}
}

func TestChunk(t *testing.T) {
	data, err := EncodeChunk(Chunk{TransferID: 7, Seq: 3, Data: []byte("içerik")})
	if err != nil {
		t.Fatal(err)
	}
	b, err := DecodeBinary(FromTeacher, data)
	c, ok := b.(*Chunk)
	if err != nil || !ok || c.TransferID != 7 || c.Seq != 3 || string(c.Data) != "içerik" {
		t.Fatalf("got %+v, %v", b, err)
	}
	if _, err := DecodeBinary(FromStudent, data); !errors.Is(err, ErrInvalid) {
		t.Error("student sent a file piece")
	}
	for name, bad := range map[string][]byte{
		"no data":   data[:chunkHeader],
		"reserved":  append([]byte{frameFormat, chunkKind, 1, 0}, data[4:]...),
		"no id":     append([]byte{frameFormat, chunkKind, 0, 0, 0, 0, 0, 0}, data[8:]...),
		"too large": append(bytes.Clone(data[:chunkHeader]), make([]byte, ChunkSize+1)...),
	} {
		if _, err := DecodeBinary(FromTeacher, bad); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: err = %v", name, err)
		}
	}
	for _, c := range []Chunk{{0, 0, []byte("a")}, {1, 0, nil}, {1, 0, make([]byte, ChunkSize+1)}} {
		if _, err := EncodeChunk(c); err == nil {
			t.Errorf("encoded %d bytes for transfer %d", len(c.Data), c.TransferID)
		}
	}
}
