package teacher

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"derslik/internal/identity"
	"derslik/internal/protocol"
)

const EventFilesSent = "files_sent"

// Pick is one file or folder the teacher chose, as the window lists it.
type Pick struct {
	Path  string `json:"path"`
	Name  string `json:"name"`
	Dir   bool   `json:"dir"`
	Files int    `json:"files"` // files inside a folder, 1 for a file
	Bytes int64  `json:"bytes"`
}

// DeviceFiles is how far one student is with the last sending.
type DeviceFiles string

const (
	FilesNone    DeviceFiles = ""
	FilesSending DeviceFiles = "sending"
	FilesSent    DeviceFiles = "sent"
	FilesFailed  DeviceFiles = "failed"
)

// FilesView is the last sending, for the window.
type FilesView struct {
	Active  bool   `json:"active"` // some student still receives
	Name    string `json:"name"`
	Files   int    `json:"files"`
	Bytes   int64  `json:"bytes"`
	Sending int    `json:"sending"` // students
	Sent    int    `json:"sent"`
	Failed  int    `json:"failed"`
}

const (
	// progressEvery limits how often progress reaches the window.
	progressEvery = 500 * time.Millisecond
	// defaultFilesTimeout covers a student writing what the network still
	// held when the last piece went out.
	defaultFilesTimeout = 2 * time.Minute
	// FilesNoAnswer is the reason of a student that never said how it went.
	FilesNoAnswer = "no_answer"
)

// entry is a file or folder of a sending.
type entry struct {
	abs, rel string
	size     int64
	dir      bool
}

// selection is what scan made of the teacher's picks.
type selection struct {
	name    string // for the students
	entries []entry
	files   int // entries of any kind
	bytes   int64
	picks   []Pick
}

// scan walks the picks. Links and anything else that is not a plain file or
// folder are left out; a name Windows cannot store stops the sending.
func scan(paths []string) (*selection, error) {
	if len(paths) == 0 {
		return nil, errors.New("Gönderilecek dosya seçilmedi.")
	}
	sel := &selection{}
	tops := map[string]bool{}
	for _, p := range paths {
		fi, err := os.Lstat(p)
		if err != nil {
			return nil, fmt.Errorf("%s okunamadı. (%w)", filepath.Base(p), err)
		}
		if !fi.Mode().IsRegular() && !fi.IsDir() {
			return nil, fmt.Errorf("%s bir dosya ya da klasör değil.", filepath.Base(p))
		}
		top := uniqueTop(filepath.Base(p), tops)
		pick := Pick{Path: p, Name: top, Dir: fi.IsDir()}
		before := len(sel.entries)
		if !fi.IsDir() {
			sel.add(entry{abs: p, rel: top, size: fi.Size()})
		} else if err := sel.walk(p, top); err != nil {
			return nil, err
		}
		for _, e := range sel.entries[before:] {
			if !e.dir {
				pick.Files++
				pick.Bytes += e.size
			}
		}
		sel.picks = append(sel.picks, pick)
		if sel.files > protocol.MaxTransferFiles {
			return nil, fmt.Errorf("En çok %d dosya ve klasör birden gönderilebilir.", protocol.MaxTransferFiles)
		}
		if sel.bytes > protocol.MaxTransferBytes {
			return nil, fmt.Errorf("En çok %s birden gönderilebilir.", sizeText(protocol.MaxTransferBytes))
		}
	}
	for _, e := range sel.entries {
		if !protocol.ValidPath(e.rel) {
			return nil, fmt.Errorf("“%s” gönderilemez: adı Windows'ta kullanılamaz ya da çok uzun.", e.rel)
		}
	}
	sel.name = displayName(sel.picks)
	return sel, nil
}

func (sel *selection) add(e entry) {
	sel.entries = append(sel.entries, e)
	sel.files++
	sel.bytes += e.size
}

func (sel *selection) walk(root, top string) error {
	return filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return fmt.Errorf("%s okunamadı. (%w)", p, err)
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		rel = top + "/" + filepath.ToSlash(rel)
		if p == root {
			rel = top
		}
		switch {
		case d.IsDir():
			sel.add(entry{abs: p, rel: rel, dir: true})
		case d.Type().IsRegular():
			fi, err := d.Info()
			if err != nil {
				return fmt.Errorf("%s okunamadı. (%w)", p, err)
			}
			sel.add(entry{abs: p, rel: rel, size: fi.Size()})
		}
		if sel.files > protocol.MaxTransferFiles {
			return fmt.Errorf("En çok %d dosya ve klasör birden gönderilebilir.", protocol.MaxTransferFiles)
		}
		return nil
	})
}

// uniqueTop keeps two picks of the same name apart, as Windows would see them.
func uniqueTop(name string, taken map[string]bool) string {
	try := name
	for n := 2; taken[strings.ToLower(try)]; n++ {
		ext := filepath.Ext(name)
		try = fmt.Sprintf("%s (%d)%s", strings.TrimSuffix(name, ext), n, ext)
	}
	taken[strings.ToLower(try)] = true
	return try
}

// displayName is what the student is told: "Ödev.docx" or "Ödev.docx ve 2 öğe daha".
func displayName(picks []Pick) string {
	suffix := ""
	if len(picks) > 1 {
		suffix = fmt.Sprintf(" ve %d öğe daha", len(picks)-1)
	}
	first := protocol.CleanName(picks[0].Name, "Dosya")
	if room := protocol.MaxName - utf8.RuneCountInString(suffix); utf8.RuneCountInString(first) > room {
		first = strings.TrimSpace(string([]rune(first)[:room-1])) + "…"
	}
	return first + suffix
}

func sizeText(n int64) string {
	switch {
	case n >= 1<<30:
		return fmt.Sprintf("%.1f GB", float64(n)/(1<<30))
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	}
	return fmt.Sprintf("%d KB", (n+1023)/1024)
}

// transfer is one sending to every student connected when it began.
type transfer struct {
	id     uint32
	sel    *selection
	cancel context.CancelFunc
	ctx    context.Context
	to     map[identity.Fingerprint]*delivery // fixed once started
}

// delivery is the sending to one student. state and reason belong to Server.mu.
type delivery struct {
	sess   *session
	sent   atomic.Int64
	state  DeviceFiles
	reason string
	stop   chan struct{} // closed when the student answers or is gone
	once   sync.Once
}

func (d *delivery) finish() { d.once.Do(func() { close(d.stop) }) }

// Choose lets the teacher pick files, or one folder, and tells what is in them.
func (s *Server) Choose(folder bool) ([]Pick, error) {
	if s.cfg.PickSend == nil {
		return nil, errors.New("Dosya seçilemiyor.")
	}
	paths, err := s.cfg.PickSend(folder)
	if err != nil || len(paths) == 0 {
		return nil, err
	}
	sel, err := scan(paths)
	if err != nil {
		return nil, err
	}
	return sel.picks, nil
}

// SendFiles sends the picks to every connected student. They land in the
// student's Documents; nothing is opened there.
func (s *Server) SendFiles(paths []string) error {
	sel, err := scan(paths)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.cfg.OnChange()
	defer s.mu.Unlock()
	if s.files != nil && s.files.ctx.Err() == nil && s.filesActive() {
		return errors.New("Önceki gönderim sürüyor. Bitmesini bekleyin ya da durdurun.")
	}
	if len(s.sessions) == 0 {
		return errors.New("Bağlı öğrenci yok.")
	}
	for fp := range s.sessions {
		d, _ := s.store.Get(fp)
		if err := s.audit.write(EventFilesSent, d, sel.name); err != nil {
			return fmt.Errorf("Kayıt yazılamadığı için gönderilmedi. (%w)", err)
		}
	}
	if s.files != nil {
		s.files.cancel()
	}
	s.transferID++
	t := &transfer{id: s.transferID, sel: sel, to: map[identity.Fingerprint]*delivery{}}
	t.ctx, t.cancel = context.WithCancel(s.ctx)
	for fp, sess := range s.sessions {
		d := &delivery{sess: sess, state: FilesSending, stop: make(chan struct{})}
		t.to[fp] = d
		go s.deliver(t, d)
	}
	s.files = t
	go s.reportFiles(t)
	s.cfg.Log.Info("dosya gönderiliyor", "ad", sel.name, "dosya", sel.files, "bayt", sel.bytes, "öğrenci", len(t.to))
	return nil
}

// CancelFiles stops the sending. What a student got so far is thrown away
// there.
func (s *Server) CancelFiles() {
	s.mu.Lock()
	t := s.files
	s.mu.Unlock()
	if t != nil {
		t.cancel()
	}
}

// filesActive needs mu.
func (s *Server) filesActive() bool {
	for _, d := range s.files.to {
		if d.state == FilesSending {
			return true
		}
	}
	return false
}

// deliver sends everything to one student. Writes use the session's context:
// cancelling one in the middle of a write would drop the connection, so a
// stopped sending is noticed between pieces.
func (s *Server) deliver(t *transfer, d *delivery) {
	ctx := d.sess.ctx
	stopped := func() bool {
		select {
		case <-t.ctx.Done():
			return true
		case <-d.stop:
			return true
		case <-ctx.Done():
			return true
		default:
			return false
		}
	}
	err := s.sendAll(ctx, t, d, stopped)
	if err == nil {
		err = s.awaitAnswer(ctx, t, d)
	}
	if err == nil {
		return
	}
	if ctx.Err() == nil && (t.ctx.Err() != nil || errors.Is(err, errNoAnswer)) {
		d.sess.conn.Send(ctx, protocol.FilesCancel{TransferID: t.id})
	}
	s.mu.Lock()
	if d.state == FilesSending {
		d.state, d.reason = FilesFailed, err.Error()
		switch {
		case errors.Is(err, errNoAnswer):
			d.reason = FilesNoAnswer
		case t.ctx.Err() != nil:
			d.state, d.reason = FilesNone, ""
		}
	}
	s.mu.Unlock()
	s.cfg.OnChange()
}

var errNoAnswer = errors.New("öğrenci yanıt vermedi")

// awaitAnswer waits for FilesResult, which ends the delivery itself. A
// student that never answers must not hold up the next sending.
func (s *Server) awaitAnswer(ctx context.Context, t *transfer, d *delivery) error {
	wait := s.cfg.FilesTimeout
	if wait <= 0 {
		wait = defaultFilesTimeout
	}
	timer := time.NewTimer(wait)
	defer timer.Stop()
	select {
	case <-d.stop:
		return nil // answered, or ended by endFiles
	case <-t.ctx.Done():
		return errStopped
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return errNoAnswer
	}
}

var errStopped = errors.New("durduruldu")

func (s *Server) sendAll(ctx context.Context, t *transfer, d *delivery, stopped func() bool) error {
	c := d.sess.conn
	if err := c.Send(ctx, protocol.FilesStart{TransferID: t.id, Name: t.sel.name, Files: t.sel.files, Bytes: t.sel.bytes}); err != nil {
		return err
	}
	buf := make([]byte, protocol.ChunkSize)
	var seq uint32
	for _, e := range t.sel.entries {
		if stopped() {
			return errStopped
		}
		if err := c.Send(ctx, protocol.FileEntry{TransferID: t.id, Path: e.rel, Size: e.size, Dir: e.dir}); err != nil {
			return err
		}
		if e.dir || e.size == 0 {
			continue
		}
		if err := s.sendFile(ctx, t.id, d, e, buf, &seq, stopped); err != nil {
			return err
		}
	}
	return c.Send(ctx, protocol.FilesEnd{TransferID: t.id})
}

func (s *Server) sendFile(ctx context.Context, id uint32, d *delivery, e entry, buf []byte, seq *uint32, stopped func() bool) error {
	f, err := os.Open(e.abs)
	if err != nil {
		return fmt.Errorf("%s okunamadı", e.rel)
	}
	defer f.Close()
	r := io.LimitReader(f, e.size)
	for left := e.size; left > 0; {
		if stopped() {
			return errStopped
		}
		n, err := io.ReadFull(r, buf[:min(int64(len(buf)), left)])
		if err != nil {
			return fmt.Errorf("%s gönderilirken değişti", e.rel) // shorter than when chosen
		}
		b, err := protocol.EncodeChunk(protocol.Chunk{TransferID: id, Seq: *seq, Data: buf[:n]})
		if err != nil {
			return err
		}
		if err := d.sess.conn.SendChunk(ctx, b); err != nil {
			return err
		}
		*seq++
		left -= int64(n)
		d.sent.Add(int64(n))
	}
	return nil
}

func (s *Server) onFilesResult(sess *session, m protocol.FilesResult) {
	s.mu.Lock()
	t := s.files
	var d *delivery
	if t != nil && t.id == m.TransferID {
		d = t.to[sess.fp]
	}
	if d == nil || d.sess != sess || d.state != FilesSending {
		s.mu.Unlock()
		return
	}
	if m.OK {
		d.state = FilesSent
	} else {
		d.state, d.reason = FilesFailed, m.Reason
	}
	d.finish()
	s.mu.Unlock()
	s.cfg.OnChange()
}

// endFiles marks the delivery of a session that is gone. Needs mu.
func (s *Server) endFiles(sess *session) {
	if s.files == nil {
		return
	}
	if d := s.files.to[sess.fp]; d != nil && d.sess == sess && d.state == FilesSending {
		d.state, d.reason = FilesFailed, "disconnected"
		d.finish()
	}
}

// reportFiles refreshes the window while bytes are moving.
func (s *Server) reportFiles(t *transfer) {
	tick := time.NewTicker(progressEvery)
	defer tick.Stop()
	for {
		select {
		case <-s.ctx.Done():
			return
		case <-tick.C:
		}
		s.mu.Lock()
		active := s.files == t && s.filesActive()
		s.mu.Unlock()
		s.cfg.OnChange()
		if !active {
			return
		}
	}
}

// Files describes the last sending.
func (s *Server) Files() FilesView {
	s.mu.Lock()
	defer s.mu.Unlock()
	t := s.files
	if t == nil {
		return FilesView{}
	}
	v := FilesView{Name: t.sel.name, Files: t.sel.files, Bytes: t.sel.bytes}
	for _, d := range t.to {
		switch d.state {
		case FilesSending:
			v.Sending++
		case FilesSent:
			v.Sent++
		case FilesFailed:
			v.Failed++
		}
	}
	v.Active = v.Sending > 0
	return v
}

// deviceFiles needs mu.
func (s *Server) deviceFiles(fp identity.Fingerprint) (DeviceFiles, int, string) {
	if s.files == nil {
		return FilesNone, 0, ""
	}
	d := s.files.to[fp]
	if d == nil {
		return FilesNone, 0, ""
	}
	percent := 100
	if total := s.files.sel.bytes; total > 0 && d.state == FilesSending {
		percent = int(d.sent.Load() * 100 / total)
	}
	return d.state, percent, d.reason
}
