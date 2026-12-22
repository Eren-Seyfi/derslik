package student

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"derslik/internal/config"
	"derslik/internal/protocol"
	"derslik/internal/release"
)

// UpdateInbox is where an update from the teacher waits for the update task.
// The task, not this program, checks the file again and installs it.
type UpdateInbox struct {
	Dir        string // the student may write here; the task reads StagedName
	ResultFile string // setup writes how the last update ended here
	Key        ed25519.PublicKey
	Mode       string // release.ModeProduction or release.ModeDevelopment
	Portable   bool   // a portable copy is never updated from afar
	Apply      func() error
}

// StagedName is the update file the task takes.
const StagedName = config.StagedUpdate

const updatePrefix = ".gelen-"

// UpdateState is what the student's information window shows.
type UpdateState struct {
	Version        string `json:"version"`
	TeacherVersion string `json:"teacherVersion"`
	State          string `json:"state"`
	Percent        int    `json:"percent"`
	Error          string `json:"error"`
}

const (
	UpdateCurrent         = "current"
	UpdateTeacherNewer    = "teacher-newer"
	UpdateReceiving       = "receiving"
	UpdateInstallingState = "installing"
	UpdateFailedState     = "failed"
	UpdatePortable        = "portable"
)

// Reasons shown to the teacher.
const (
	reasonPortable  = "Taşınabilir sürüm uzaktan güncellenmez."
	reasonNoKey     = "Bu sürüm güncelleme dosyası almıyor."
	reasonNoTask    = "Güncelleme görevi kurulu değil."
	reasonNotNewer  = "Bu bilgisayardaki sürüm daha yeni ya da aynı."
	reasonBusy      = "Bilgisayar kilitli ya da yayın gösteriyor."
	reasonWrite     = "Güncelleme dosyası yazılamadı."
	reasonNoSpace   = "Diskte yer kalmadı."
	reasonWrongFile = "Dosya teklif edilen sürüm değil."
	reasonApply     = "Güncelleme görevi başlatılamadı: "
)

// lastOutcome reads what setup wrote about the last update, if anything.
func (in UpdateInbox) lastOutcome() *protocol.UpdateOutcome {
	if in.ResultFile == "" {
		return nil
	}
	f, err := os.Open(in.ResultFile)
	if err != nil {
		return nil
	}
	defer f.Close()
	var o protocol.UpdateOutcome
	if json.NewDecoder(io.LimitReader(f, 4096)).Decode(&o) != nil || !o.Valid() {
		return nil
	}
	return &o
}

// updater takes the update of one session. Like receiver, it runs on the
// session's own goroutine.
type updater struct {
	inbox   UpdateInbox
	conn    frameConn
	log     *slog.Logger
	version string      // our own
	busy    func() bool // locked or showing a broadcast
	notify  func(UpdateState)

	state   UpdateState
	cur     *incomingUpdate
	dropped uint32 // the refused update, whose pieces are skipped
	applied bool
}

type incomingUpdate struct {
	m    protocol.UpdateOffer
	root *os.Root
	file *os.File
	seq  uint32
	got  int64
}

// greet sets the first state once the teacher's version is known.
func (u *updater) greet(teacher string) {
	u.state = UpdateState{Version: u.version, TeacherVersion: teacher, State: UpdateCurrent}
	switch {
	case u.inbox.Portable:
		u.state.State = UpdatePortable
	case release.Newer(teacher, u.version):
		u.state.State = UpdateTeacherNewer
	}
	u.notify(u.state)
}

func (u *updater) set(state string, percent int, reason string) {
	u.state.State, u.state.Percent, u.state.Error = state, percent, reason
	u.notify(u.state)
}

func (u *updater) offer(ctx context.Context, m protocol.UpdateOffer) error {
	u.abort()
	if reason := u.refusal(m); reason != "" {
		u.refuse(ctx, m.UpdateID, reason)
		return nil
	}
	if err := os.MkdirAll(u.inbox.Dir, 0o755); err != nil {
		u.log.Warn("güncelleme klasörü açılamadı", "hata", err)
		u.refuse(ctx, m.UpdateID, reasonWrite)
		return nil
	}
	u.cleanStale()
	root, err := os.OpenRoot(u.inbox.Dir)
	if err != nil {
		u.refuse(ctx, m.UpdateID, reasonWrite)
		return nil
	}
	f, err := root.OpenFile(tempName(m.UpdateID), os.O_RDWR|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		root.Close()
		u.log.Warn("güncelleme dosyası açılamadı", "hata", err)
		u.refuse(ctx, m.UpdateID, reasonWrite)
		return nil
	}
	u.cur = &incomingUpdate{m: m, root: root, file: f}
	u.state.TeacherVersion = m.Version
	u.log.Info("güncelleme geliyor", "sürüm", m.Version, "bayt", m.Size)
	u.set(UpdateReceiving, 0, "")
	return nil
}

func (u *updater) refusal(m protocol.UpdateOffer) string {
	switch {
	case u.inbox.Portable:
		return reasonPortable
	case len(u.inbox.Key) != ed25519.PublicKeySize:
		return reasonNoKey
	case u.inbox.Apply == nil || u.inbox.Dir == "":
		return reasonNoTask
	case !release.Newer(m.Version, u.version):
		return reasonNotNewer
	case u.busy():
		return reasonBusy
	}
	return ""
}

func (u *updater) current(id uint32) (*incomingUpdate, bool, error) {
	if id == u.dropped && (u.cur == nil || u.cur.m.UpdateID != id) {
		return nil, false, nil
	}
	if u.cur == nil || u.cur.m.UpdateID != id {
		return nil, false, invalid("beklenmeyen güncelleme")
	}
	return u.cur, true, nil
}

func (u *updater) chunk(ctx context.Context, c *protocol.UpdateChunk) error {
	in, ok, err := u.current(c.UpdateID)
	if !ok {
		return err
	}
	if c.Seq != in.seq || in.got+int64(len(c.Data)) > in.m.Size {
		return invalid("güncelleme parçası sırası")
	}
	in.seq++
	if _, err := in.file.Write(c.Data); err != nil {
		u.fail(ctx, writeUpdateReason(err), err)
		return nil
	}
	in.got += int64(len(c.Data))
	if p := int(in.got * 100 / in.m.Size); p != u.state.Percent {
		u.set(UpdateReceiving, p, "")
	}
	return nil
}

func (u *updater) end(ctx context.Context, m protocol.UpdateEnd) error {
	in, ok, err := u.current(m.UpdateID)
	if !ok {
		return err
	}
	if in.got != in.m.Size {
		return invalid("eksik güncelleme")
	}
	h, _, err := release.Verify(in.file, in.got, u.inbox.Key)
	if err == nil {
		err = release.Check(h, u.version, u.inbox.Mode)
	}
	if err == nil && h.Version != in.m.Version {
		err = errors.New(reasonWrongFile)
	}
	if err != nil {
		u.fail(ctx, err.Error(), err)
		return nil
	}
	if err := in.file.Close(); err != nil {
		in.file = nil
		u.fail(ctx, writeUpdateReason(err), err)
		return nil
	}
	in.file = nil
	if err := in.root.Rename(tempName(in.m.UpdateID), StagedName); err != nil {
		u.fail(ctx, reasonWrite, err)
		return nil
	}
	in.root.Close()
	u.cur = nil
	if err := u.inbox.Apply(); err != nil {
		os.Remove(filepath.Join(u.inbox.Dir, StagedName))
		u.failed(ctx, in.m.UpdateID, reasonApply+err.Error(), err)
		return nil
	}
	u.applied = true
	u.log.Info("güncelleme kuruluyor", "sürüm", h.Version)
	u.set(UpdateInstallingState, 100, "")
	u.conn.Send(ctx, protocol.UpdateResult{UpdateID: in.m.UpdateID, OK: true})
	return nil
}

func (u *updater) cancel(m protocol.UpdateCancel) {
	if u.cur != nil && u.cur.m.UpdateID == m.UpdateID {
		u.dropped = m.UpdateID
		u.abort()
		u.greet(u.state.TeacherVersion)
	}
}

// stop runs when the connection ends.
func (u *updater) stop() { u.abort() }

func (u *updater) refuse(ctx context.Context, id uint32, reason string) {
	u.dropped = id
	u.conn.Send(ctx, protocol.UpdateResult{UpdateID: id, Reason: protocol.ShortReason(reason)})
}

// fail drops the current update and tells the teacher why.
func (u *updater) fail(ctx context.Context, reason string, err error) {
	id := u.cur.m.UpdateID
	u.abort()
	u.failed(ctx, id, reason, err)
}

func (u *updater) failed(ctx context.Context, id uint32, reason string, err error) {
	u.log.Warn("güncelleme alınamadı", "hata", err)
	reason = protocol.ShortReason(reason)
	u.set(UpdateFailedState, 0, reason)
	u.refuse(ctx, id, reason)
}

// abort throws away what came of the current update.
func (u *updater) abort() {
	in := u.cur
	if in == nil {
		return
	}
	u.cur = nil
	if in.file != nil {
		in.file.Close()
	}
	if err := in.root.Remove(tempName(in.m.UpdateID)); err != nil && !errors.Is(err, os.ErrNotExist) {
		u.log.Warn("yarım güncelleme silinemedi", "hata", err)
	}
	in.root.Close()
}

// cleanStale removes what an update left when the program ended during it.
func (u *updater) cleanStale() {
	entries, err := os.ReadDir(u.inbox.Dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), updatePrefix) && !e.IsDir() {
			os.Remove(filepath.Join(u.inbox.Dir, e.Name()))
		}
	}
}

// updateOnly serves a teacher of another protocol: it may only update us.
// Every other message ends the session.
func (u *updater) updateOnly(ctx context.Context, c interface {
	Recv(context.Context) (protocol.Message, protocol.Binary, error)
}) error {
	for {
		m, b, err := c.Recv(ctx)
		if err != nil {
			if u.applied {
				return errUpdate
			}
			return sessionError(err)
		}
		if b != nil {
			ch, ok := b.(*protocol.UpdateChunk)
			if !ok {
				return errUpdate
			}
			if err := u.chunk(ctx, ch); err != nil {
				return err
			}
			continue
		}
		if err := u.handle(ctx, m); err != nil {
			return err
		}
	}
}

// handle takes one update message; any other message is errUpdate.
func (u *updater) handle(ctx context.Context, m protocol.Message) error {
	switch m := m.(type) {
	case protocol.UpdateOffer:
		return u.offer(ctx, m)
	case protocol.UpdateEnd:
		return u.end(ctx, m)
	case protocol.UpdateCancel:
		u.cancel(m)
		return nil
	}
	return errUpdate
}

func tempName(id uint32) string { return fmt.Sprintf("%s%d", updatePrefix, id) }

func writeUpdateReason(err error) string {
	if isDiskFull(err) {
		return reasonNoSpace
	}
	return reasonWrite
}

// appVersion is the version this program says it is.
func (a *Agent) appVersion() string {
	if a.AppVersion != "" {
		return a.AppVersion
	}
	return config.Version
}
