package e2e

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"derslik/internal/config"
	"derslik/internal/protocol"
	"derslik/internal/release"
	"derslik/internal/student"
	"derslik/internal/teacher"
	"derslik/internal/transport"
)

// releaser signs update files like the developer does.
type releaser struct {
	pub  ed25519.PublicKey
	priv ed25519.PrivateKey
}

func newReleaser(t *testing.T) releaser {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return releaser{pub, priv}
}

// file makes an update file of version with a setup program of n bytes.
func (r releaser) file(t *testing.T, version string, n int) (path string, installer []byte) {
	installer = bytes.Repeat([]byte{'k'}, n)
	var b bytes.Buffer
	if err := release.Write(&b, release.Header{Version: version, Mode: release.ModeProduction, Size: int64(n)}, bytes.NewReader(installer), r.priv); err != nil {
		t.Fatal(err)
	}
	path = filepath.Join(t.TempDir(), "Sinif-"+version+release.Extension)
	if err := os.WriteFile(path, b.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	return path, installer
}

// updateLab is a lab whose teacher holds an update file of its own version.
func updateLab(t *testing.T) (*lab, releaser, []byte) {
	r := newReleaser(t)
	path, installer := r.file(t, config.Version, 3*protocol.ChunkSize+17)
	l := newLab(t, func(l *lab) { l.releaseKey, l.updateFile = r.pub, path })
	if _, err := l.svc.ChooseUpdate(); err != nil {
		t.Fatal(err)
	}
	return l, r, installer
}

// installer is the update part of a student computer.
type installer struct {
	mu      sync.Mutex
	applied int
	fails   error
	states  []student.UpdateState
}

func (i *installer) apply() error {
	i.mu.Lock()
	defer i.mu.Unlock()
	i.applied++
	return i.fails
}
func (i *installer) count() int { i.mu.Lock(); defer i.mu.Unlock(); return i.applied }
func (i *installer) failWith(err error) {
	i.mu.Lock()
	i.fails = err
	i.mu.Unlock()
}
func (i *installer) note(s student.UpdateState) {
	i.mu.Lock()
	i.states = append(i.states, s)
	i.mu.Unlock()
}
func (i *installer) last() student.UpdateState {
	i.mu.Lock()
	defer i.mu.Unlock()
	if len(i.states) == 0 {
		return student.UpdateState{}
	}
	return i.states[len(i.states)-1]
}

// oldPupil runs an older version that takes updates.
func (l *lab) oldPupil(name string, r releaser) (*pupil, *installer) {
	p := l.pupil(name)
	inst := &installer{}
	p.version = "0.0.1"
	p.update = student.UpdateInbox{Dir: filepath.Join(l.T.TempDir(), "gelen-guncelleme"),
		ResultFile: filepath.Join(l.T.TempDir(), "son-guncelleme.json"), Key: r.pub, Mode: release.ModeProduction, Apply: inst.apply}
	p.onUpdate = inst.note
	return p, inst
}

func (l *lab) updateState(name string) teacher.DeviceUpdate {
	return l.device(name).Update
}

func (l *lab) hasAudit(event string) bool {
	return slices.ContainsFunc(l.audit(), func(e teacher.AuditEntry) bool { return e.Event == event })
}

func TestOldStudentIsUpdated(t *testing.T) {
	l, r, setup := updateLab(t)
	p, inst := l.oldPupil("PC-A", r)
	l.pair(p)
	l.run(p)
	eventually(t, "installed", func() bool { return inst.count() == 1 })
	staged := filepath.Join(p.update.Dir, student.StagedName)
	f, err := os.Open(staged)
	l.ok(err)
	defer f.Close()
	fi, _ := f.Stat()
	h, body, err := release.Verify(f, fi.Size(), r.pub)
	l.ok(err)
	got := make([]byte, body.Size())
	body.ReadAt(got, 0)
	if h.Version != config.Version || !bytes.Equal(got, setup) {
		t.Fatalf("staged %+v", h)
	}
	eventually(t, "teacher sees it", func() bool { return l.updateState("PC-A").State == teacher.UpdateInstalling })
	if d := l.device("PC-A"); d.Version != "0.0.1" {
		t.Fatalf("version %q", d.Version)
	}
	if !l.hasAudit(teacher.EventUpdateSent) {
		t.Fatal("not in the log")
	}
	if s := inst.last(); s.TeacherVersion != config.Version || s.State != student.UpdateInstallingState {
		t.Fatalf("student state %+v", s)
	}
	if entries, _ := os.ReadDir(p.update.Dir); len(entries) != 1 {
		t.Fatalf("left behind: %v", entries)
	}
	v, err := l.svc.UpdateView()
	l.ok(err)
	if v.Package != config.Version || v.CanInstall || v.Students["0.0.1"] != 1 {
		t.Fatalf("view %+v", v)
	}
}

func TestCurrentStudentIsLeftAlone(t *testing.T) {
	l, r, _ := updateLab(t)
	p, inst := l.oldPupil("PC-A", r)
	p.version = config.Version
	l.pair(p)
	l.run(p)
	l.status("PC-A", teacher.StatusOnline)
	time.Sleep(300 * time.Millisecond)
	if inst.count() != 0 || l.updateState("PC-A").State != "" {
		t.Fatal("a current student was updated")
	}
	if s := inst.last(); s.State != student.UpdateCurrent {
		t.Fatalf("student state %+v", s)
	}
}

// oldClient is a student of the previous protocol: it knows only the frozen
// messages.
type oldClient struct {
	l *lab
	c *transport.Conn
}

func (l *lab) oldClient(p *pupil, last *protocol.UpdateOutcome) oldClient {
	id, err := p.store.Identity()
	l.ok(err)
	c, err := l.dial(id)
	l.ok(err)
	l.Cleanup(func() { c.CloseNow() })
	l.ok(c.Send(l.Context(), protocol.Hello{Protocol: protocol.Version - 1, AppVersion: "0.0.1", Hostname: p.name, LastUpdate: last}))
	return oldClient{l, c}
}

// take reads the whole update. It fails the test on any other message.
func (o oldClient) take() (protocol.UpdateOffer, []byte, error) {
	var offer protocol.UpdateOffer
	var data []byte
	for {
		m, b, err := o.c.Recv(o.l.Context())
		if err != nil {
			return offer, data, err
		}
		if c, ok := b.(*protocol.UpdateChunk); ok {
			data = append(data, c.Data...)
			continue
		}
		switch m := m.(type) {
		case protocol.Welcome:
			if m.AppVersion != config.Version {
				o.l.Fatalf("welcome %+v", m)
			}
		case protocol.UpdateOffer:
			offer = m
		case protocol.UpdateEnd:
			return offer, data, nil
		default:
			o.l.Fatalf("an old student got %T", m)
		}
	}
}

func TestOldProtocolStudentIsUpdated(t *testing.T) {
	l, r, _ := updateLab(t)
	p := l.pupil("PC-A")
	l.pair(p)
	l.ok(l.svc.StartLesson()) // busy: nothing is offered
	o := l.oldClient(p, nil)
	if _, _, err := o.take(); err == nil {
		t.Fatal("offered during a lesson")
	}
	l.svc.StopLesson()

	o = l.oldClient(p, nil)
	if _, err := transport.RecvMessage[protocol.Welcome](t.Context(), o.c); err != nil {
		t.Fatal(err)
	}
	l.ok(l.svc.StartLesson()) // once it runs, it is finished, but nothing else is sent
	offer, data, err := o.take()
	l.ok(err)
	if _, _, err := release.Verify(bytes.NewReader(data), int64(len(data)), r.pub); err != nil || offer.Size != int64(len(data)) || offer.Version != config.Version {
		t.Fatalf("offer %+v, %v", offer, err)
	}
	l.ok(o.c.Send(t.Context(), protocol.UpdateResult{UpdateID: offer.UpdateID, OK: true}))
	eventually(t, "installing", func() bool { return l.updateState("PC-A").State == teacher.UpdateInstalling })
	if l.frames.Load() != 0 {
		t.Fatal("an old student was watched")
	}
}

func TestUpdateCutShort(t *testing.T) {
	l, _, _ := updateLab(t)
	p := l.pupil("PC-A")
	l.pair(p)
	o := l.oldClient(p, nil)
	for {
		_, b, err := o.c.Recv(t.Context())
		l.ok(err)
		if _, ok := b.(*protocol.UpdateChunk); ok {
			break
		}
	}
	o.c.CloseNow()
	eventually(t, "failed", func() bool { return l.updateState("PC-A").State == teacher.UpdateFailed })
	// A lost connection is not the student's failure: it is tried again.
	if _, data, err := l.oldClient(p, nil).take(); err != nil || len(data) == 0 {
		t.Fatalf("not tried again: %v", err)
	}
}

func TestNoAutoRetryAfterFailure(t *testing.T) {
	l, _, _ := updateLab(t)
	p := l.pupil("PC-A")
	l.pair(p)
	o := l.oldClient(p, nil)
	offer, _, err := o.take()
	l.ok(err)
	l.ok(o.c.Send(t.Context(), protocol.UpdateResult{UpdateID: offer.UpdateID, Reason: "Disk dolu"}))
	eventually(t, "failed", func() bool {
		u := l.updateState("PC-A")
		return u.State == teacher.UpdateFailed && u.Reason == "Disk dolu"
	})
	if !l.hasAudit(teacher.EventUpdateFailed) {
		t.Fatal("not in the log")
	}
	o.c.CloseNow()
	if _, _, err := l.oldClient(p, nil).take(); err == nil {
		t.Fatal("offered again by itself")
	}
	// A failure reported after a restart counts the same.
	failed := &protocol.UpdateOutcome{Version: config.Version, Error: "olmadı", At: time.Now()}
	if _, _, err := l.oldClient(p, failed).take(); err == nil {
		t.Fatal("offered again after a reported failure")
	}
	if _, err := l.svc.UpdateStudents(); err != nil {
		t.Fatal(err)
	}
	// The failure from before the button does not count any more.
	if _, data, err := l.oldClient(p, failed).take(); err != nil || len(data) == 0 {
		t.Fatalf("button did not try again: %v", err)
	}
}

func TestUpdateStudentsWhileBusy(t *testing.T) {
	l, _, _ := updateLab(t)
	l.ok(l.svc.StartLesson())
	if _, err := l.svc.UpdateStudents(); err == nil {
		t.Fatal("updated during a lesson")
	}
	if v, _ := l.svc.UpdateView(); v.Busy == "" {
		t.Fatal("not shown as busy")
	}
}

func TestRequestUpdate(t *testing.T) {
	l, r, _ := updateLab(t)
	p, inst := l.oldPupil("PC-A", r)
	inst.failWith(errors.New("görev yok"))
	l.pair(p)
	l.run(p)
	eventually(t, "failed", func() bool { return l.updateState("PC-A").State == teacher.UpdateFailed })
	if s := inst.last(); s.State != student.UpdateFailedState || s.Error == "" {
		t.Fatalf("student state %+v, teacher %+v, applied %d, status %v", s, l.updateState("PC-A"), inst.count(), p.status.Load())
	}
	time.Sleep(300 * time.Millisecond)
	if inst.count() != 1 {
		t.Fatal("tried again by itself")
	}
	inst.failWith(nil)
	p.agent.Load().RequestUpdate()
	eventually(t, "installed", func() bool { return inst.count() == 2 })
	eventually(t, "teacher sees it", func() bool { return l.updateState("PC-A").State == teacher.UpdateInstalling })
}

// The outcome setup wrote reaches the teacher with the next hello.
func TestLastUpdateIsReported(t *testing.T) {
	l, r, _ := updateLab(t)
	p, inst := l.oldPupil("PC-A", r)
	out, _ := json.Marshal(protocol.UpdateOutcome{Version: config.Version, Error: "Kurulum başarısız", At: time.Now()})
	l.ok(os.WriteFile(p.update.ResultFile, out, 0o644))
	l.pair(p)
	l.run(p)
	eventually(t, "failed", func() bool {
		u := l.updateState("PC-A")
		return u.State == teacher.UpdateFailed && u.Reason == "Kurulum başarısız"
	})
	time.Sleep(300 * time.Millisecond)
	if inst.count() != 0 {
		t.Fatal("offered again after setup failed")
	}
}
