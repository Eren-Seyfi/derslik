package student

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"derslik/internal/protocol"
)

// FileNotice tells the student about files from the teacher. Nothing that
// arrives is ever opened or run.
type FileNotice interface {
	Receiving(name string, done, total int64)
	Received(name, folder string)
	// Failed gives a reason of the protocol, or "cancelled" or "disconnected".
	Failed(name, reason string)
}

// Inbox is where files from the teacher go.
type Inbox struct {
	Dir    string                           // empty: files are refused
	Free   func(dir string) (uint64, error) // bytes free on the disk of dir
	Notice FileNotice
}

// Reasons a sending ends here that the teacher does not give.
const (
	FilesCancelled    = "cancelled"
	FilesDisconnected = "disconnected"
)

const (
	spareSpace  = 256 << 20 // left free on the disk
	stagePrefix = ".gelen-"
	noticeEvery = 250 * time.Millisecond
)

// receiver takes one sending at a time. Everything goes into a hidden folder
// first and is moved into the inbox only when complete: a student never sees
// half a sending.
type receiver struct {
	inbox   Inbox
	conn    frameConn
	log     *slog.Logger
	cur     *incoming
	dropped uint32 // a sending that failed here; the rest of it is ignored
}

type incoming struct {
	m     protocol.FilesStart
	stage string
	root  *os.Root
	tops  []string // top-level names, in order
	count int
	got   int64
	file  *os.File
	left  int64 // bytes still due for file
	seq   uint32
	shown time.Time
}

func invalid(what string) error { return fmt.Errorf("%w: %s", protocol.ErrInvalid, what) }

func (r *receiver) start(ctx context.Context, m protocol.FilesStart) {
	r.abort()
	if r.inbox.Dir == "" || r.inbox.Notice == nil {
		r.refuse(ctx, m, protocol.ReasonWriteFailed)
		return
	}
	if err := os.MkdirAll(r.inbox.Dir, 0o755); err != nil {
		r.log.Warn("dosya klasörü açılamadı", "hata", err)
		r.refuse(ctx, m, protocol.ReasonWriteFailed)
		return
	}
	r.cleanStale()
	if r.inbox.Free != nil {
		if free, err := r.inbox.Free(r.inbox.Dir); err == nil && free < uint64(m.Bytes)+spareSpace {
			r.refuse(ctx, m, protocol.ReasonNoSpace)
			return
		}
	}
	stage, err := os.MkdirTemp(r.inbox.Dir, stagePrefix)
	if err != nil {
		r.refuse(ctx, m, protocol.ReasonWriteFailed)
		return
	}
	root, err := os.OpenRoot(stage)
	if err != nil {
		os.RemoveAll(stage)
		r.refuse(ctx, m, protocol.ReasonWriteFailed)
		return
	}
	r.cur = &incoming{m: m, stage: stage, root: root, shown: time.Now()}
	r.log.Info("öğretmenden dosya geliyor", "dosya", m.Files, "bayt", m.Bytes)
	r.inbox.Notice.Receiving(m.Name, 0, m.Bytes)
}

// current finds the sending a message belongs to. A message of a sending that
// failed here is skipped; one that belongs to nothing breaks the protocol.
func (r *receiver) current(id uint32) (*incoming, bool, error) {
	if id == r.dropped && (r.cur == nil || r.cur.m.TransferID != id) {
		return nil, false, nil
	}
	if r.cur == nil || r.cur.m.TransferID != id {
		return nil, false, invalid("beklenmeyen dosya")
	}
	return r.cur, true, nil
}

func (r *receiver) entry(ctx context.Context, m protocol.FileEntry) error {
	in, ok, err := r.current(m.TransferID)
	if !ok {
		return err
	}
	if in.left > 0 {
		return invalid("önceki dosya eksik")
	}
	if in.count++; in.count > in.m.Files {
		return invalid("fazla dosya")
	}
	if in.got+m.Size > in.m.Bytes {
		return invalid("fazla bayt")
	}
	top, _, _ := strings.Cut(m.Path, "/")
	if len(in.tops) == 0 || in.tops[len(in.tops)-1] != top {
		in.tops = append(in.tops, top)
	}
	if m.Dir {
		if err := in.root.MkdirAll(filepath.FromSlash(m.Path), 0o755); err != nil {
			r.fail(ctx, protocol.ReasonWriteFailed, err)
		}
		return nil
	}
	if dir := path.Dir(m.Path); dir != "." {
		if err := in.root.MkdirAll(filepath.FromSlash(dir), 0o755); err != nil {
			r.fail(ctx, protocol.ReasonWriteFailed, err)
			return nil
		}
	}
	// O_EXCL: a name that comes twice, also in other letter case on Windows,
	// is an error rather than an overwrite.
	f, err := in.root.OpenFile(filepath.FromSlash(m.Path), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		r.fail(ctx, protocol.ReasonWriteFailed, err)
		return nil
	}
	if m.Size == 0 {
		if err := f.Close(); err != nil {
			r.fail(ctx, protocol.ReasonWriteFailed, err)
		}
		return nil
	}
	in.file, in.left = f, m.Size
	return nil
}

func (r *receiver) chunk(ctx context.Context, c *protocol.Chunk) error {
	in, ok, err := r.current(c.TransferID)
	if !ok {
		return err
	}
	if c.Seq != in.seq || int64(len(c.Data)) > in.left {
		return invalid("dosya parçası sırası")
	}
	in.seq++
	if _, err := in.file.Write(c.Data); err != nil {
		r.fail(ctx, writeReason(err), err)
		return nil
	}
	in.left -= int64(len(c.Data))
	in.got += int64(len(c.Data))
	if in.left == 0 {
		err := in.file.Close()
		in.file = nil
		if err != nil {
			r.fail(ctx, writeReason(err), err)
			return nil
		}
	}
	if time.Since(in.shown) >= noticeEvery {
		in.shown = time.Now()
		r.inbox.Notice.Receiving(in.m.Name, in.got, in.m.Bytes)
	}
	return nil
}

func (r *receiver) end(ctx context.Context, m protocol.FilesEnd) error {
	in, ok, err := r.current(m.TransferID)
	if !ok {
		return err
	}
	if in.left > 0 || in.count != in.m.Files || in.got != in.m.Bytes {
		return invalid("eksik gönderim")
	}
	in.root.Close()
	in.root = nil
	for _, top := range in.tops {
		from := filepath.Join(in.stage, top)
		fi, err := os.Lstat(from)
		if err == nil {
			err = os.Rename(from, freeName(r.inbox.Dir, top, fi.IsDir()))
		}
		if err != nil {
			r.fail(ctx, protocol.ReasonWriteFailed, err)
			return nil
		}
	}
	r.abort() // removes the empty stage
	r.conn.Send(ctx, protocol.FilesResult{TransferID: m.TransferID, OK: true})
	r.log.Info("öğretmenden dosya alındı", "dosya", in.m.Files, "bayt", in.m.Bytes)
	r.inbox.Notice.Received(in.m.Name, r.inbox.Dir)
	return nil
}

func (r *receiver) cancel(m protocol.FilesCancel) {
	if r.cur != nil && r.cur.m.TransferID == m.TransferID {
		name := r.cur.m.Name
		r.dropped = m.TransferID
		r.abort()
		r.inbox.Notice.Failed(name, FilesCancelled)
	}
}

// stop runs when the connection ends.
func (r *receiver) stop() {
	if r.cur != nil {
		name := r.cur.m.Name
		r.abort()
		r.inbox.Notice.Failed(name, FilesDisconnected)
	}
}

func (r *receiver) refuse(ctx context.Context, m protocol.FilesStart, reason string) {
	r.dropped = m.TransferID
	r.conn.Send(ctx, protocol.FilesResult{TransferID: m.TransferID, Reason: reason})
	if r.inbox.Notice != nil {
		r.inbox.Notice.Failed(m.Name, reason)
	}
}

func (r *receiver) fail(ctx context.Context, reason string, err error) {
	in := r.cur
	r.log.Warn("öğretmenden gelen dosya yazılamadı", "hata", err)
	r.abort()
	r.refuse(ctx, in.m, reason)
}

// abort throws away what came of the current sending.
func (r *receiver) abort() {
	in := r.cur
	if in == nil {
		return
	}
	r.cur = nil
	if in.file != nil {
		in.file.Close()
	}
	if in.root != nil {
		in.root.Close()
	}
	if err := os.RemoveAll(in.stage); err != nil {
		r.log.Warn("yarım kalan dosyalar silinemedi", "hata", err)
	}
}

// cleanStale removes what a sending left when the program ended during it.
func (r *receiver) cleanStale() {
	entries, err := os.ReadDir(r.inbox.Dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), stagePrefix) && e.IsDir() {
			os.RemoveAll(filepath.Join(r.inbox.Dir, e.Name()))
		}
	}
}

func writeReason(err error) string {
	if isDiskFull(err) {
		return protocol.ReasonNoSpace
	}
	return protocol.ReasonWriteFailed
}

// freeName keeps what the student already has: "Ödev.docx" becomes
// "Ödev (2).docx" when taken.
func freeName(dir, name string, folder bool) string {
	ext := filepath.Ext(name)
	if folder {
		ext = "" // a folder named "Proje.v2" is not a ".v2"
	}
	base := strings.TrimSuffix(name, ext)
	try := name
	for n := 2; ; n++ {
		if _, err := os.Lstat(filepath.Join(dir, try)); errors.Is(err, fs.ErrNotExist) {
			return filepath.Join(dir, try)
		}
		try = fmt.Sprintf("%s (%d)%s", base, n, ext)
	}
}
