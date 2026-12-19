package e2e

import (
	"bytes"
	"crypto/rand"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"sync"
	"testing"
	"time"

	"derslik/internal/teacher"
)

// post is the student's notice about files. hold makes it stop the student's
// connection the next time it shows progress, as a slow disk would.
type post struct {
	mu     sync.Mutex
	events []string
	full   bool
	hold   chan struct{}
}

func (p *post) Receiving(name string, done, total int64) {
	p.mu.Lock()
	hold := p.hold
	p.hold = nil
	if done == 0 {
		p.events = append(p.events, "receiving "+name)
	}
	p.mu.Unlock()
	if hold != nil {
		<-hold
	}
}
func (p *post) Received(name, folder string) { p.add("received " + name) }
func (p *post) Failed(name, reason string)   { p.add("failed " + name + " " + reason) }

func (p *post) add(e string) { p.mu.Lock(); p.events = append(p.events, e); p.mu.Unlock() }

func (p *post) free(string) (uint64, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.full {
		return 1 << 20, nil
	}
	return 1 << 40, nil
}

func (p *post) has(want ...string) func() bool {
	return func() bool {
		p.mu.Lock()
		defer p.mu.Unlock()
		return slices.Equal(p.events, want)
	}
}

// holdNext stops the student in the middle of the next sending.
func (p *post) holdNext() chan struct{} {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.hold = make(chan struct{})
	return p.hold
}

// tree lists a folder as "path size" lines, folders ending in "/".
func tree(t *testing.T, dir string) []string {
	t.Helper()
	var out []string
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || p == dir {
			return err
		}
		rel, _ := filepath.Rel(dir, p)
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			out = append(out, rel+"/")
			return nil
		}
		fi, err := d.Info()
		if err != nil {
			return err
		}
		out = append(out, rel+" "+strconv.FormatInt(fi.Size(), 10))
		return nil
	})
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return out
}

// lessonFiles makes the files a teacher sends: a file, and a folder with a file of
// several pieces, an empty file and an empty folder.
func lessonFiles(t *testing.T, big int) (paths []string, main []byte) {
	t.Helper()
	dir := t.TempDir()
	main = make([]byte, big)
	rand.Read(main)
	write := func(rel string, data []byte) {
		p := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("Ödev.txt", []byte("Sayfa 12, 1-5 arası"))
	write("Proje/src/main.go", main)
	write("Proje/boş.txt", nil)
	if err := os.MkdirAll(filepath.Join(dir, "Proje", "resimler"), 0o755); err != nil {
		t.Fatal(err)
	}
	return []string{filepath.Join(dir, "Ödev.txt"), filepath.Join(dir, "Proje")}, main
}

func (l *lab) files(name string, want teacher.DeviceFiles) {
	l.Helper()
	eventually(l.T, name+" files "+string(want), func() bool { return l.device(name).Files == want })
}

func TestSendFiles(t *testing.T) {
	l := newLab(t)
	a, b := l.pupil("PC-A"), l.pupil("PC-B")
	l.pair(a)
	l.pair(b)
	if l.svc.SendFiles([]string{t.TempDir()}) == nil {
		t.Fatal("sent with nobody connected")
	}
	l.run(a)
	l.run(b)
	l.status("PC-A", teacher.StatusOnline)
	l.status("PC-B", teacher.StatusOnline)
	paths, main := lessonFiles(t, 3*256<<10+17)
	l.ok(l.svc.SendFiles(paths))
	l.files("PC-A", teacher.FilesSent)
	l.files("PC-B", teacher.FilesSent)
	want := []string{"Proje/", "Proje/boş.txt 0", "Proje/resimler/", "Proje/src/", "Proje/src/main.go " + strconv.Itoa(len(main)), "Ödev.txt 20"}
	for _, p := range []*pupil{a, b} {
		if got := tree(t, p.inbox); !slices.Equal(got, want) {
			t.Fatalf("%s got %q", p.name, got)
		}
		got, err := os.ReadFile(filepath.Join(p.inbox, "Proje", "src", "main.go"))
		if err != nil || !bytes.Equal(got, main) {
			t.Fatalf("%s: file differs, %v", p.name, err)
		}
		eventually(t, "notice", p.post.has("receiving Ödev.txt ve 1 öğe daha", "received Ödev.txt ve 1 öğe daha"))
	}
	if v := l.svc.State().Files; v.Active || v.Sent != 2 || v.Failed != 0 || v.Files != 6 {
		t.Fatalf("files view: %+v", v)
	}

	// The same again: nothing the student has is replaced.
	l.ok(l.svc.SendFiles(paths))
	eventually(t, "second sending", func() bool { return len(tree(t, a.inbox)) == 2*len(want) })
	if got := tree(t, a.inbox); !slices.Contains(got, "Proje (2)/src/main.go "+strconv.Itoa(len(main))) || !slices.Contains(got, "Ödev (2).txt 20") {
		t.Fatalf("second sending: %q", got)
	}

	var sent []string
	for _, e := range l.audit() {
		if e.Event == teacher.EventFilesSent {
			sent = append(sent, e.Name+" "+e.Reason)
		}
	}
	slices.Sort(sent)
	if len(sent) != 4 || sent[0] != "PC-A Ödev.txt ve 1 öğe daha" {
		t.Fatalf("audit: %q", sent)
	}
}

func TestSendFilesNoSpace(t *testing.T) {
	l := newLab(t)
	p := l.pupil("PC-A")
	l.pair(p)
	p.post.full = true
	l.run(p)
	l.status("PC-A", teacher.StatusOnline)
	paths, _ := lessonFiles(t, 4<<20)
	l.ok(l.svc.SendFiles(paths))
	l.files("PC-A", teacher.FilesFailed)
	if r := l.device("PC-A").FilesReason; r != "no_space" {
		t.Fatalf("reason %q", r)
	}
	if got := tree(t, p.inbox); len(got) != 0 {
		t.Fatalf("left %q", got)
	}
	// The connection stays: the lesson goes on.
	l.status("PC-A", teacher.StatusOnline)
}

// Stopping a sending, or losing the connection, leaves nothing half there.
func TestSendFilesStopped(t *testing.T) {
	for name, stop := range map[string]func(*lab, *pupil){
		"teacher stops":   func(l *lab, p *pupil) { l.ok(l.svc.CancelFiles()) },
		"connection lost": func(l *lab, p *pupil) { go p.stop() },
	} {
		t.Run(name, func(t *testing.T) {
			l := newLab(t)
			p := l.pupil("PC-A")
			l.pair(p)
			l.run(p)
			l.status("PC-A", teacher.StatusOnline)
			paths, _ := lessonFiles(t, 48<<20) // more than the network holds
			hold := p.post.holdNext()
			l.ok(l.svc.SendFiles(paths))
			l.files("PC-A", teacher.FilesSending)
			eventually(t, "student receives", p.post.has("receiving Ödev.txt ve 1 öğe daha"))
			stop(l, p)
			close(hold)
			eventually(t, "nothing left", func() bool { return len(tree(t, p.inbox)) == 0 })
			if name == "teacher stops" {
				eventually(t, "student told", p.post.has("receiving Ödev.txt ve 1 öğe daha", "failed Ödev.txt ve 1 öğe daha cancelled"))
				l.files("PC-A", teacher.FilesNone)
				l.status("PC-A", teacher.StatusOnline) // still connected
				l.ok(l.svc.SendFiles(paths[:1]))
				l.files("PC-A", teacher.FilesSent)
			} else {
				eventually(t, "student told", p.post.has("receiving Ödev.txt ve 1 öğe daha", "failed Ödev.txt ve 1 öğe daha disconnected"))
				if d := l.device("PC-A"); d.Files != teacher.FilesFailed && d.Files != teacher.FilesNone {
					t.Fatalf("device %+v", d)
				}
			}
		})
	}
}

// A student that takes everything but never answers must not keep the
// teacher from sending again.
func TestSendFilesNoAnswer(t *testing.T) {
	for name, end := range map[string]func(*lab){
		"teacher stops": func(l *lab) { l.ok(l.svc.CancelFiles()) },
		"time runs out": func(l *lab) { l.files("PC-A", teacher.FilesFailed) },
	} {
		t.Run(name, func(t *testing.T) {
			l := newLab(t, func(l *lab) { l.filesTimeout = 500 * time.Millisecond })
			p := l.pupil("PC-A")
			l.pair(p)
			l.run(p)
			l.status("PC-A", teacher.StatusOnline)
			paths, _ := lessonFiles(t, 1000) // all of it fits in the network buffers
			hold := p.post.holdNext()
			defer close(hold)
			l.ok(l.svc.SendFiles(paths))
			eventually(t, "student holds", p.post.has("receiving Ödev.txt ve 1 öğe daha"))
			end(l)
			eventually(t, "not sending", func() bool { return !l.svc.State().Files.Active })
			if d := l.device("PC-A"); name == "time runs out" && d.FilesReason != "no_answer" {
				t.Fatalf("device %+v", d)
			}
			l.ok(l.svc.SendFiles(paths[:1]))
		})
	}
}
