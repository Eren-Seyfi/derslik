package teacher

import (
	"encoding/json"
	"os"
	"os/user"
	"path/filepath"
	"sync"
	"time"
)

// maxAudit is the size at which the log is moved aside, keeping one older file.
const maxAudit = 10 << 20

// AuditEntry says who watched or controlled which computer, and when. It never
// holds images or input.
type AuditEntry struct {
	Time   time.Time `json:"time"`
	Event  string    `json:"event"`
	Device string    `json:"device,omitempty"`
	Name   string    `json:"name,omitempty"`
	User   string    `json:"user"`
	Reason string    `json:"reason,omitempty"`
}

const (
	EventLessonStarted    = "lesson_started"
	EventLessonStopped    = "lesson_stopped"
	EventWatchStarted     = "watch_started"
	EventWatchStopped     = "watch_stopped"
	EventControlStarted   = "control_started"
	EventControlStopped   = "control_stopped"
	EventBroadcastStarted = "broadcast_started"
	EventBroadcastStopped = "broadcast_stopped"
	EventPaired           = "paired"
	EventRemoved          = "removed"
	EventBackupSaved      = "backup_saved"
	EventBackupRestored   = "backup_restored"
)

type audit struct {
	path string
	user string
	mu   sync.Mutex
}

func openAudit(dir string) (*audit, error) {
	dir = filepath.Join(dir, "logs")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	a := &audit{path: filepath.Join(dir, "audit.jsonl"), user: "?"}
	if u, err := user.Current(); err == nil {
		a.user = u.Username
	}
	return a, nil
}

func (a *audit) write(event string, d Device, reason string) error {
	e := AuditEntry{Time: time.Now(), Event: event, Name: d.Name, User: a.user, Reason: reason}
	if !d.Fingerprint.IsZero() {
		e.Device = d.Fingerprint.String()
	}
	line, err := json.Marshal(e)
	if err != nil {
		return err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if fi, err := os.Stat(a.path); err == nil && fi.Size() > maxAudit {
		if err := os.Rename(a.path, a.path+".old"); err != nil {
			return err
		}
	}
	f, err := os.OpenFile(a.path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, err = f.Write(append(line, '\n'))
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	return err
}
