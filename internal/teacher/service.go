package teacher

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"

	"derslik/internal/backoff"
	"derslik/internal/identity"
	"derslik/internal/online"
)

// Phase is what the window shows.
type Phase string

const (
	PhaseSetup  Phase = "setup"  // no password yet
	PhaseLocked Phase = "locked" // password needed
	PhaseOpen   Phase = "open"
)

// State is everything the window needs; it is fetched again after each change.
type State struct {
	Phase         Phase        `json:"phase"`
	Fingerprint   string       `json:"fingerprint"` // of this computer, for people to compare
	Devices       []DeviceView `json:"devices"`
	Lesson        bool         `json:"lesson"`
	LessonSeconds int          `json:"lessonSeconds"`
	Enlarged      string       `json:"enlarged"` // device id, or empty for the grid
	Control       Control      `json:"control"`
	Broadcast     Broadcast    `json:"broadcast"`
	// Presenting is the student whose screen is, or is about to be, shown to
	// the class; PresentPending while its notice comes up. PresentFailed:
	// the last one never started.
	Presenting     string    `json:"presenting"`
	PresentPending bool      `json:"presentPending"`
	PresentFailed  bool      `json:"presentFailed"`
	Lock           Lock      `json:"lock"`
	Files          FilesView `json:"files"`
	DevPassword    string    `json:"devPassword"` // shown in a development build
	Chat           ChatView  `json:"chat"`
}

// Service is the teacher interface's only way into the program.
type Service struct {
	cfg ServerConfig
	now func() time.Time

	login    sync.Mutex // one password attempt at a time
	failures int
	retryAt  time.Time
	backup   string // file chosen for RestoreBackup

	mu     sync.Mutex
	server *Server

	emu    sync.Mutex   // guards export
	export *boardExport // see boardexport.go

	ctx    context.Context // ends with Close
	cancel context.CancelFunc
	omu    sync.Mutex // guards online
	online onlineState
	// How long the update task may leave the staged file, how long setup may
	// take after that, and how often both are looked at.
	taskWithin, setupWithin, watchEvery time.Duration
	checkEvery                          time.Duration // between questions to GitHub
}

func NewService(cfg ServerConfig) (*Service, error) {
	if err := os.MkdirAll(cfg.Dir, 0o700); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancel(context.Background())
	return &Service{cfg: cfg, now: time.Now, ctx: ctx, cancel: cancel,
		taskWithin: time.Minute, setupWithin: 5 * time.Minute, watchEvery: time.Second,
		checkEvery: 6 * time.Hour}, nil
}

func (s *Service) identityPath() string { return filepath.Join(s.cfg.Dir, "identity.json") }

func (s *Service) open() (*Server, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.server == nil {
		return nil, errors.New("Önce parolayı girin.")
	}
	return s.server, nil
}

// State never fails: a missing identity file means first use.
func (s *Service) State() State {
	srv, err := s.open()
	if err != nil {
		phase := PhaseLocked
		if _, err := os.Stat(s.identityPath()); errors.Is(err, fs.ErrNotExist) {
			phase = PhaseSetup
		}
		return State{Phase: phase, Devices: []DeviceView{}, Control: ControlOff, Broadcast: BroadcastOff, DevPassword: s.cfg.DevPassword,
			Chat: ChatView{Class: []ChatEntry{}, Hands: []string{}}}
	}
	st := State{Phase: PhaseOpen, Fingerprint: srv.id.Fingerprint().Display(), Devices: srv.Devices(), Broadcast: srv.Broadcast(), Lock: srv.Locked(), Files: srv.Files(), DevPassword: s.cfg.DevPassword,
		Chat: srv.ChatView()}
	st.Enlarged, st.Control = srv.Enlarged()
	st.Presenting, st.PresentPending, st.PresentFailed = srv.Presentation()
	if start, ok := srv.Lesson(); ok {
		st.Lesson, st.LessonSeconds = true, int(time.Since(start).Seconds())
	}
	return st
}

// SetPassword creates the teacher identity on first use.
func (s *Service) SetPassword(password string) error {
	s.login.Lock()
	defer s.login.Unlock()
	if _, err := os.Stat(s.identityPath()); !errors.Is(err, fs.ErrNotExist) {
		return errors.New("Parola zaten belirlenmiş.")
	}
	id, err := identity.Generate()
	if err != nil {
		return err
	}
	// Devices of a lost identity would never connect again; keep the old list
	// aside instead of showing it.
	devices := filepath.Join(s.cfg.Dir, "devices.json")
	if err := keepOld(devices); err != nil {
		return err
	}
	if err := identity.SaveVault(s.identityPath(), id, password); err != nil {
		return weak(err)
	}
	s.remember(id)
	return s.start(id)
}

// Unlock opens the identity. Wrong passwords make the next try wait longer.
func (s *Service) Unlock(password string) error {
	s.login.Lock()
	defer s.login.Unlock()
	if _, err := s.open(); err == nil {
		return nil
	}
	id, err := s.check(password)
	if err != nil {
		return err
	}
	s.remember(id)
	return s.start(id)
}

// check opens the identity with the teacher password. The caller holds login.
func (s *Service) check(password string) (*identity.Identity, error) {
	if wait := s.retryAt.Sub(s.now()); wait > 0 {
		return nil, fmt.Errorf("Çok fazla hatalı deneme. %d saniye sonra yeniden deneyin.", int((wait+time.Second-1)/time.Second))
	}
	id, err := identity.OpenVault(s.identityPath(), password)
	if errors.Is(err, identity.ErrWrongPassword) {
		s.failures++
		s.retryAt = s.now().Add(backoff.Delay(s.failures))
		return nil, errors.New("Parola yanlış.")
	}
	if err != nil {
		return nil, fmt.Errorf("Öğretmen kimliği açılamadı. (%w)", err)
	}
	s.failures = 0
	return id, nil
}

func (s *Service) start(id *identity.Identity) error {
	store, err := OpenStore(s.cfg.Dir)
	if err != nil {
		return fmt.Errorf("Cihaz listesi okunamadı. (%w)", err)
	}
	srv, err := Start(s.cfg, id, store)
	if err != nil {
		return err
	}
	s.mu.Lock()
	s.server = srv
	s.mu.Unlock()
	s.cfg.OnChange()
	return nil
}

func (s *Service) StartLesson() error {
	srv, err := s.open()
	if err != nil {
		return err
	}
	return srv.StartLesson()
}

func (s *Service) StopLesson() error {
	srv, err := s.open()
	if err != nil {
		return err
	}
	srv.StopLesson()
	return nil
}

// StartBroadcast shows the teacher's screen on every connected student.
func (s *Service) StartBroadcast() error {
	srv, err := s.open()
	if err != nil {
		return err
	}
	srv.StartBroadcast()
	return nil
}

func (s *Service) StopBroadcast() error {
	srv, err := s.open()
	if err != nil {
		return err
	}
	srv.StopBroadcast()
	return nil
}

func (s *Service) Enlarge(id string) error {
	return s.edit(id, func(srv *Server, fp identity.Fingerprint) error { return srv.Enlarge(fp) })
}

func (s *Service) Shrink() error {
	srv, err := s.open()
	if err != nil {
		return err
	}
	srv.Shrink()
	return nil
}

// SetLock locks students' keyboards and mice, with or without their screens,
// or unlocks them with LockOff.
func (s *Service) SetLock(mode Lock) error {
	srv, err := s.open()
	if err != nil {
		return err
	}
	return srv.SetLock(mode)
}

// Present shows a watched student's screen to the other students.
func (s *Service) Present(id string) error {
	return s.edit(id, func(srv *Server, fp identity.Fingerprint) error { return srv.Present(fp) })
}

// DismissPresent forgets a student's wish to show its screen.
func (s *Service) DismissPresent(id string) error {
	return s.edit(id, func(srv *Server, fp identity.Fingerprint) error { srv.DismissPresent(fp); return nil })
}

// SetChatSettings opens and closes raising hands, writing to the teacher and
// writing to the class.
func (s *Service) SetChatSettings(c ChatSettings) error {
	srv, err := s.open()
	if err != nil {
		return err
	}
	srv.SetChatSettings(c)
	return nil
}

// SendClassChat writes to every student.
func (s *Service) SendClassChat(text string) error {
	srv, err := s.open()
	if err != nil {
		return err
	}
	return srv.SendClassChat(text)
}

// SendPrivateChat writes to one student.
func (s *Service) SendPrivateChat(id, text string) error {
	return s.edit(id, func(srv *Server, fp identity.Fingerprint) error { return srv.SendPrivateChat(fp, text) })
}

// PrivateChat returns the messages with one student and counts them read.
func (s *Service) PrivateChat(id string) ([]ChatEntry, error) {
	var out []ChatEntry
	err := s.edit(id, func(srv *Server, fp identity.Fingerprint) error { out = srv.PrivateChat(fp); return nil })
	return out, err
}

// DeleteClassChat takes a class message away from every student.
func (s *Service) DeleteClassChat(id uint32) error {
	srv, err := s.open()
	if err != nil {
		return err
	}
	srv.DeleteClassChat(id)
	return nil
}

// LowerHand gives a student the word.
func (s *Service) LowerHand(id string) error {
	return s.edit(id, func(srv *Server, fp identity.Fingerprint) error { srv.LowerHand(fp); return nil })
}

// ShowBoard shows the whiteboard to the students instead of the screen.
func (s *Service) ShowBoard() error {
	srv, err := s.open()
	if err != nil {
		return err
	}
	srv.ShowBoard()
	return nil
}

// SetBoard takes the newest picture of the whiteboard, as PNG.
func (s *Service) SetBoard(png []byte) error {
	srv, err := s.open()
	if err != nil {
		return err
	}
	return srv.SetBoard(png)
}

// ChooseFiles asks for files, or with folder for one folder, to send.
func (s *Service) ChooseFiles(folder bool) ([]Pick, error) {
	srv, err := s.open()
	if err != nil {
		return nil, err
	}
	picks, err := srv.Choose(folder)
	if picks == nil {
		picks = []Pick{}
	}
	return picks, err
}

// SendFiles sends the chosen files and folders to every connected student.
func (s *Service) SendFiles(paths []string) error {
	srv, err := s.open()
	if err != nil {
		return err
	}
	return srv.SendFiles(paths)
}

// CancelFiles stops the sending.
func (s *Service) CancelFiles() error {
	srv, err := s.open()
	if err != nil {
		return err
	}
	srv.CancelFiles()
	return nil
}

func (s *Service) StartControl() error {
	srv, err := s.open()
	if err != nil {
		return err
	}
	return srv.StartControl()
}

func (s *Service) StopControl() error {
	srv, err := s.open()
	if err != nil {
		return err
	}
	srv.StopControl()
	return nil
}

// SendInput passes mouse and keyboard events to the controlled student. The
// window also calls it once a second without events, to show it is alive.
func (s *Service) SendInput(events []InputEvent) error {
	srv, err := s.open()
	if err != nil {
		return err
	}
	return srv.SendInput(events)
}

func (s *Service) OpenAdding() error {
	srv, err := s.open()
	if err != nil {
		return err
	}
	return srv.OpenAdding()
}

func (s *Service) CloseAdding() error {
	srv, err := s.open()
	if err != nil {
		return err
	}
	srv.CloseAdding()
	return nil
}

// Nearby lists every computer on the network that runs the student program.
func (s *Service) Nearby() ([]NearbyDevice, error) {
	srv, err := s.open()
	if err != nil {
		return nil, err
	}
	return srv.Nearby()
}

// Connect asks the person at one of these computers for approval.
func (s *Service) Connect(id string) error {
	return s.edit(id, func(srv *Server, fp identity.Fingerprint) error { return srv.Connect(fp) })
}

// ConnectMany asks the people at all of these computers at once. It returns
// how many could not be asked, such as computers no longer seen.
func (s *Service) ConnectMany(ids []string) (int, error) {
	srv, err := s.open()
	if err != nil {
		return 0, err
	}
	if len(ids) > maxNearby {
		return 0, errors.New("Çok fazla bilgisayar seçildi.")
	}
	defer s.cfg.OnChange()
	failed := 0
	for _, id := range ids {
		fp, err := identity.ParseFingerprint(id)
		if err == nil {
			err = srv.Connect(fp)
		}
		if errors.Is(err, ErrAddingClosed) {
			return 0, err
		}
		if err != nil {
			failed++
		}
	}
	return failed, nil
}

// ConnectAddress does the same for a computer known by its IP address, and
// returns its id in Nearby.
func (s *Service) ConnectAddress(address string) (string, error) {
	srv, err := s.open()
	if err != nil {
		return "", err
	}
	return srv.ConnectAddress(srv.ctx, address)
}

func (s *Service) RenameDevice(id, name string) error {
	return s.edit(id, func(srv *Server, fp identity.Fingerprint) error { return srv.store.Rename(fp, name) })
}

func (s *Service) RemoveDevice(id string) error {
	return s.edit(id, func(srv *Server, fp identity.Fingerprint) error { return srv.Remove(fp) })
}

func (s *Service) edit(id string, f func(*Server, identity.Fingerprint) error) error {
	srv, err := s.open()
	if err != nil {
		return err
	}
	fp, err := identity.ParseFingerprint(id)
	if err != nil {
		return ErrUnknownDevice
	}
	defer s.cfg.OnChange()
	return f(srv, fp)
}

// ReorderDevices saves the grid order after a drag.
func (s *Service) ReorderDevices(ids []string) error {
	srv, err := s.open()
	if err != nil {
		return err
	}
	order := make([]identity.Fingerprint, len(ids))
	for i, id := range ids {
		if order[i], err = identity.ParseFingerprint(id); err != nil {
			return ErrBadOrder
		}
	}
	defer s.cfg.OnChange()
	return srv.store.Reorder(order)
}

// Close runs when the application exits.
//
//wails:ignore
func (s *Service) Close() {
	s.cancel()
	if srv, err := s.open(); err == nil {
		srv.Close()
	}
}

// FrameHandler serves pictures to the window and passes on everything else.
//
//wails:ignore
func (s *Service) FrameHandler(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if len(r.URL.Path) <= len(FramesPath) || r.URL.Path[:len(FramesPath)] != FramesPath {
			next.ServeHTTP(w, r)
			return
		}
		srv, err := s.open()
		if err != nil {
			http.Error(w, "", http.StatusNotFound)
			return
		}
		srv.ServeFrame(w, r)
	})
}

// UpdateView describes versions for the information page.
func (s *Service) UpdateView() (UpdateView, error) {
	srv, err := s.open()
	if err != nil {
		return UpdateView{}, err
	}
	return srv.UpdateView(), nil
}

// ChooseUpdate asks for an update file and keeps it.
func (s *Service) ChooseUpdate() (UpdateView, error) {
	srv, err := s.open()
	if err != nil {
		return UpdateView{}, err
	}
	return srv.ChooseUpdate()
}

// InstallUpdate updates this computer from the chosen file.
func (s *Service) InstallUpdate() error {
	srv, err := s.open()
	if err != nil {
		return err
	}
	u, err := srv.chosenNewer()
	if err != nil {
		return err
	}
	// The same way as a version from GitHub, so that it is watched the same
	// way; the file is kept already, so nothing is downloaded.
	s.omu.Lock()
	if p := s.online.phase; p == OnlineDownloading || p == OnlineInstalling {
		s.omu.Unlock()
		return errors.New("Güncelleme zaten sürüyor.")
	}
	s.online.phase, s.online.latest, s.online.percent, s.online.err = OnlineAvailable, online.Latest{Version: u.h.Version}, 0, ""
	s.omu.Unlock()
	return s.installOnline(true)
}

// UpdateStudents sends the update to every connected student of an older version.
func (s *Service) UpdateStudents() (int, error) {
	srv, err := s.open()
	if err != nil {
		return 0, err
	}
	return srv.UpdateStudents()
}
