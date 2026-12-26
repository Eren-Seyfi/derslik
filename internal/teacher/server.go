package teacher

import (
	"context"
	"crypto/ed25519"
	"crypto/tls"
	"errors"
	"fmt"
	"image"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"time"

	"derslik/internal/capture"
	"derslik/internal/discovery"
	"derslik/internal/identity"
	"derslik/internal/netguard"
	"derslik/internal/protocol"
	"derslik/internal/stream"
	"derslik/internal/transport"
)

// Status of a device in the grid.
type Status string

const (
	StatusOffline  Status = "offline"
	StatusOnline   Status = "online"
	StatusStarting Status = "starting"
	StatusWatching Status = "watching"
	StatusUpdate   Status = "update"
	StatusProblem  Status = "problem"
)

// Grid settings from the project brief.
const (
	gridWidth  = 320
	gridHeight = 180
	gridFPS    = 1
)

// retryWatch is the pause before asking again after a student refused a watch.
const retryWatch = 10 * time.Second

// Ports the teacher listens on; zero picks a free one (tests).
type Ports struct{ UDP, Session, Pairing int }

var DefaultPorts = Ports{netguard.UDPPort, netguard.SessionPort, netguard.PairingPort}

// ServerConfig is what Start needs besides the identity.
type ServerConfig struct {
	Dir      string
	Hostname string
	Host     string // listen address; empty means all
	Ports    Ports
	Policy   netguard.Policy
	Log      *slog.Logger
	OnChange func()                      // something in State changed
	OnFrame  func(id string, seq uint32) // a new picture is ready

	Screen capture.Capturer // the teacher's own, for broadcasts
	// OnBroadcast runs before the first and after the last captured picture.
	OnBroadcast func(on bool)
	// Covered reports whether the teacher's window is really kept out of
	// captures. Without it no picture of the broadcast leaves.
	Covered func() bool

	// PickFile asks for the backup file to write or read; "" means none.
	PickFile func(save bool, name string) (string, error)
	// PickBoard asks where to save a whiteboard file, or which one to open;
	// "" means none.
	PickBoard func(save bool, kind BoardFile, name string) (string, error)
	// PickSend asks for files, or for one folder, to send to the students.
	PickSend func(folder bool) ([]string, error)
	// FilesTimeout is how long a student may take to answer for the files
	// it got. Zero means defaultFilesTimeout.
	FilesTimeout time.Duration
	// ChatGap is the least time between two messages of one student. Zero
	// means defaultChatGap.
	ChatGap time.Duration
	// RememberDir is a folder only the current Windows user can write, where
	// the teacher identity is kept so that the password is not asked again.
	// Empty means the password is always asked.
	RememberDir string
	// DevPassword is typed by the program itself when it starts, in a
	// development build. Empty in a released build.
	DevPassword string

	// ReleaseKey checks update files; without it updates are off.
	ReleaseKey ed25519.PublicKey
	// BuildMode is config.BuildMode; empty means production.
	BuildMode string
	// PickUpdate asks for an update file; "" means none.
	PickUpdate func() (string, error)
	// RunInstaller starts a setup program with administrator rights.
	RunInstaller func(exe string) error
	// RunUpdateTask starts the update task, which installs what this program
	// left in its UpdateInboxDir; nil without one.
	RunUpdateTask func() error
	// Releases is asked for a newer version at start-up and every 6 hours; nil asks nobody.
	Releases Releases
	// UpdateResult is the file the update task's setup writes; "" without one.
	UpdateResult string
	// ProgramFile is the running program, whose time tells when it was
	// installed when UpdateResult does not; "" without one.
	ProgramFile string
}

// Server exists only while the teacher is logged in.
type Server struct {
	cfg   ServerConfig
	id    *identity.Identity
	store *Store
	audit *audit

	ctx    context.Context
	cancel context.CancelFunc
	udp    *net.UDPConn
	ln     net.Listener
	served sync.WaitGroup // connections still running; Close waits for them

	mu       sync.Mutex
	closed   bool
	sessions map[identity.Fingerprint]*session
	outdated map[identity.Fingerprint]bool
	lesson   time.Time            // zero while no lesson runs
	adding   *addition            // see adding.go
	enlarged identity.Fingerprint // zero while the grid is shown; see control.go

	broadcast     *broadcast // nil while the teacher's screen is not shown
	lastBroadcast *broadcast // may still be winding down
	broadcastID   uint32
	pending       *presentation // a student's screen, until its notice is up
	presentID     uint32
	presentFailed bool // the last presentation never started
	lock          lockState
	lockID        uint32
	board         *image.RGBA // newest picture of the whiteboard, see board.go
	files         *transfer   // the last sending of files, see files.go
	transferID    uint32
	update        *updateFile // to install here or hand out, see update.go
	updateID      uint32
	updates       map[identity.Fingerprint]*updateDelivery // see update_send.go
	failedUpdate  map[identity.Fingerprint]string          // version a student failed to install
	// The last failure each student reported, and the ones a retry set
	// aside: the same report coming again does not stop the retry.
	reported, setAside map[identity.Fingerprint]time.Time
	versions           map[identity.Fingerprint]string // from the last hello
	updateOnly         map[identity.Fingerprint]int    // connections of another protocol being updated
	chat               chatState
}

// session is one connected student. Fields below mu belong to Server.mu.
type session struct {
	fp     identity.Fingerprint
	conn   *transport.Conn
	ctx    context.Context // ends with the connection
	cancel context.CancelFunc
	out    chan protocol.Message
	done   <-chan struct{}
	// welcomed closes once Welcome is written: nothing may overtake it.
	welcomed chan struct{}

	watchID  uint32 // last requested watch
	asked    bool
	watching bool
	problem  bool
	retryAt  time.Time
	frame    []byte
	frameAt  time.Time // when the student took it, by its clock
	seq      uint32

	controlID uint32
	control   Control

	version string // of the program on the student computer

	pictures *stream.Latest[[]byte] // of the broadcast
	showing  bool                   // the broadcast is on this screen
	sharp    bool                   // has the best picture of a still screen

	lock       uint32 // id of the lock this student confirmed
	lockSent   uint32 // id of the last lock sent, 0 if none holds
	lockFailed bool

	wantsToPresent bool    // the student asked to show its screen
	rate           float64 // measured bytes per second, zero if unknown
	offered        int     // pictures since the last look
	missed         int     // of these, replaced before they were sent
}

// Start opens the ports. Without an unlocked identity there is no Server, and
// so no connection of any kind.
func Start(cfg ServerConfig, id *identity.Identity, store *Store) (*Server, error) {
	a, err := openAudit(cfg.Dir)
	if err != nil {
		return nil, err
	}
	s := &Server{cfg: cfg, id: id, store: store, audit: a,
		sessions: map[identity.Fingerprint]*session{}, outdated: map[identity.Fingerprint]bool{},
		updates: map[identity.Fingerprint]*updateDelivery{}, failedUpdate: map[identity.Fingerprint]string{},
		reported: map[identity.Fingerprint]time.Time{}, setAside: map[identity.Fingerprint]time.Time{},
		versions: map[identity.Fingerprint]string{}, updateOnly: map[identity.Fingerprint]int{}, chat: newChatState()}
	s.update = loadUpdate(updateDir(cfg.Dir), cfg.ReleaseKey, s.buildMode(), s.ownVersion())
	tlsCfg, err := identity.Server(id, store.Has)
	if err != nil {
		return nil, err
	}
	if s.ln, err = s.listen(cfg.Ports.Session); err != nil {
		return nil, err
	}
	s.udp, err = net.ListenUDP("udp4", &net.UDPAddr{IP: net.ParseIP(cfg.Host), Port: cfg.Ports.UDP})
	if err != nil {
		s.ln.Close()
		return nil, portError(err)
	}
	s.ctx, s.cancel = context.WithCancel(context.Background())
	go discovery.Responder{Conn: s.udp, Policy: cfg.Policy, Answer: s.answer}.Run()
	go func() {
		if err := transport.Serve(s.ln, tlsCfg, cfg.Policy, protocol.FromStudent, s.track); err != nil {
			cfg.Log.Error("oturum portu kapandı", "hata", err)
		}
	}()
	go s.keepWatching()
	return s, nil
}

func (s *Server) listen(port int) (net.Listener, error) {
	ln, err := net.Listen("tcp4", fmt.Sprintf("%s:%d", s.cfg.Host, port))
	if err != nil {
		return nil, portError(err)
	}
	return ln, nil
}

func portError(err error) error {
	return fmt.Errorf("Ağ bağlantısı açılamadı. Uygulama bu bilgisayarda başka bir Windows oturumunda açık olabilir. (%w)", err)
}

// Close ends the lesson and drops every connection.
func (s *Server) Close() {
	s.StopLesson()
	s.StopBroadcast()
	s.CloseAdding()
	s.mu.Lock()
	s.closed = true
	s.mu.Unlock()
	s.cancel()
	s.ln.Close()
	s.udp.Close()
	s.served.Wait() // a connection still ending writes devices.json
}

// track runs serve so that Close can wait for it.
func (s *Server) track(ctx context.Context, c *transport.Conn, cs *tls.ConnectionState, from netip.Addr) {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return
	}
	s.served.Add(1)
	s.mu.Unlock()
	defer s.served.Done()
	ctx, cancel := context.WithCancel(ctx)
	defer context.AfterFunc(s.ctx, cancel)()
	defer cancel()
	s.serve(ctx, c, cs, from)
}

func (s *Server) answer(q discovery.Query, from netip.Addr) (discovery.Reply, bool) {
	if q.Teacher.IsZero() {
		return s.answerCall(q, from)
	}
	return discovery.Reply{Port: uint16(s.ln.Addr().(*net.TCPAddr).Port)}, q.Teacher == s.id.Fingerprint()
}

// serve runs one student connection from handshake to disconnect.
func (s *Server) serve(ctx context.Context, c *transport.Conn, cs *tls.ConnectionState, from netip.Addr) {
	peer, err := identity.Verified(cs, s.store.Has)
	if err != nil {
		return
	}
	hctx, hcancel := context.WithTimeout(ctx, 5*time.Second)
	hello, err := transport.RecvMessage[protocol.Hello](hctx, c)
	hcancel()
	if err != nil {
		return
	}
	outdated := hello.Protocol != protocol.Version
	s.mu.Lock()
	s.outdated[peer.Fingerprint] = outdated
	s.noteHello(peer.Fingerprint, hello)
	var update *updateDelivery
	if outdated {
		update = s.startUpdate(peer.Fingerprint, hello.AppVersion)
	}
	s.mu.Unlock()
	if outdated {
		s.cfg.Log.Warn("sürüm uyuşmuyor", "cihaz", peer.Fingerprint.Short(), "uygulama", hello.AppVersion)
		s.cfg.OnChange()
		if update != nil {
			s.serveUpdateOnly(ctx, c, peer.Fingerprint, from, update)
		}
		c.Close(transport.CloseUpdateRequired, "update")
		return
	}

	sess, ctx, ok := s.register(ctx, peer, c)
	if !ok {
		return
	}
	s.mu.Lock()
	sess.version = hello.AppVersion
	update = s.startUpdate(peer.Fingerprint, hello.AppVersion)
	s.mu.Unlock()
	if update != nil {
		go s.sendUpdate(ctx, c, peer.Fingerprint, update, sess.welcomed)
	}
	s.seen(peer.Fingerprint, hello.Hostname, from)
	defer func() {
		s.unregister(sess)
		s.seen(peer.Fingerprint, "", netip.Addr{})
	}()
	s.cfg.Log.Info("öğrenci bağlandı", "cihaz", peer.Fingerprint.Short(), "adres", from)
	go s.write(ctx, sess)
	go s.writePictures(ctx, sess)
	go func() {
		c.KeepAlive(ctx)
		sess.cancel()
	}()
	for {
		m, f, err := c.Recv(ctx)
		if err != nil {
			if errors.Is(err, protocol.ErrInvalid) {
				s.cfg.Log.Warn("geçersiz mesaj, bağlantı kesildi", "cihaz", peer.Fingerprint.Short(), "hata", err)
			}
			return
		}
		if f, ok := f.(*protocol.Frame); ok {
			s.onFrame(sess, f)
			continue
		}
		switch m := m.(type) {
		case protocol.WatchStarted:
			s.onWatchStarted(sess, m.WatchID)
		case protocol.WatchStopped:
			s.onWatchStopped(sess, m)
		case protocol.ControlStarted:
			s.onControlStarted(sess, m.ControlID)
		case protocol.ControlStopped:
			s.onControlStopped(sess, m)
		case protocol.BroadcastShowing:
			s.onShowing(sess, m)
		case protocol.Locked:
			s.onLocked(sess, m)
		case protocol.FilesResult:
			s.onFilesResult(sess, m)
		case protocol.UpdateResult:
			s.onUpdateResult(sess.fp, m)
		case protocol.UpdateRequest:
			s.onUpdateRequest(ctx, c, sess.fp)
		case protocol.PresentShown:
			s.onPresentShown(sess, m)
		case protocol.PresentRequest:
			s.onPresentRequest(sess, m)
		case protocol.HandRaise:
			s.onHandRaise(sess, m)
		case protocol.ChatSend:
			s.onChatSend(sess, m)
		default:
			return
		}
	}
}

// register makes c the only connection of its device.
func (s *Server) register(ctx context.Context, peer identity.VerifiedPeer, c *transport.Conn) (*session, context.Context, bool) {
	ctx, cancel := context.WithCancel(ctx)
	stop := context.AfterFunc(s.ctx, cancel)
	sess := &session{fp: peer.Fingerprint, conn: c, ctx: ctx, out: make(chan protocol.Message, 128), done: ctx.Done(), control: ControlOff, welcomed: make(chan struct{}),
		pictures: stream.NewLatest[[]byte](),
		cancel:   func() { stop(); cancel() }}

	s.mu.Lock()
	// Removing a device also takes mu, so it cannot slip in between.
	if !s.store.Has(sess.fp) || s.ctx.Err() != nil {
		s.mu.Unlock()
		sess.cancel()
		return nil, nil, false
	}
	if old := s.sessions[sess.fp]; old != nil {
		s.endWatch(old, "replaced")
		old.cancel()
	}
	s.sessions[sess.fp] = sess
	s.queue(sess, protocol.Welcome{Protocol: protocol.Version, AppVersion: s.ownVersion()})
	s.greetChat(sess) // what was said fits in out: at most 2*chatHistory messages
	if s.lock.mode != LockOff {
		s.sendLock(sess)
	}
	if !s.lesson.IsZero() {
		s.askWatch(sess)
	}
	if s.broadcast != nil && s.broadcast.audience(sess) {
		s.queue(sess, protocol.BroadcastStart{BroadcastID: s.broadcast.id})
		if s.broadcast.picture != nil {
			sess.pictures.Put(s.broadcast.picture) // a still screen is sharpened after it
		}
	}
	s.mu.Unlock()
	s.cfg.OnChange()
	return sess, ctx, true
}

// seen keeps what the grid shows of a computer that is gone. A device removed
// meanwhile is no error.
func (s *Server) seen(fp identity.Fingerprint, hostname string, from netip.Addr) {
	err := s.store.Seen(fp, hostname, from, time.Now())
	if err != nil && !errors.Is(err, ErrUnknownDevice) {
		s.cfg.Log.Warn("cihaz bilgisi kaydedilemedi", "cihaz", fp.Short(), "hata", err)
	}
	s.cfg.OnChange()
}

func (s *Server) unregister(sess *session) {
	sess.cancel()
	s.mu.Lock()
	s.endFiles(sess) // also when a newer connection replaced it
	if s.sessions[sess.fp] == sess {
		s.endWatch(sess, "disconnected")
		s.dropHand(sess.fp, false)
		delete(s.sessions, sess.fp)
	}
	s.mu.Unlock()
	s.cfg.OnChange()
}

// write sends all messages of a session, so one slow student holds up nobody.
func (s *Server) write(ctx context.Context, sess *session) {
	welcomed := false
	for {
		select {
		case <-ctx.Done():
			return
		case m := <-sess.out:
			if err := sess.conn.Send(ctx, m); err != nil {
				sess.cancel()
				return
			}
			if !welcomed { // Welcome is queued first
				welcomed = true
				close(sess.welcomed)
			}
		}
	}
}

// The functions from here to onFrame's helpers need s.mu held.

func (s *Server) queue(sess *session, m protocol.Message) {
	select {
	case sess.out <- m:
	default: // the student stopped reading long ago
		sess.cancel()
	}
}

func (s *Server) askWatch(sess *session) {
	sess.watchID++
	sess.asked, sess.problem = true, false
	sess.retryAt = time.Now().Add(retryWatch)
	s.queue(sess, protocol.WatchStart(s.viewOf(sess)))
}

func (s *Server) endWatch(sess *session, reason string) {
	s.stopPresentOf(sess.fp) // it is the watch's pictures that are shown
	s.endControl(sess, reason)
	if sess.watching {
		s.record(EventWatchStopped, sess.fp, reason)
	}
	sess.watching, sess.asked, sess.frame, sess.frameAt = false, false, nil, time.Time{}
}

func (s *Server) record(event string, fp identity.Fingerprint, reason string) error {
	d, ok := s.store.Get(fp)
	if !ok {
		d = Device{Fingerprint: fp}
	}
	err := s.audit.write(event, d, reason)
	if err != nil {
		s.cfg.Log.Error("izleme kaydı yazılamadı", "hata", err)
	}
	return err
}

func (s *Server) onWatchStarted(sess *session, id uint32) {
	s.mu.Lock()
	if s.lesson.IsZero() || !sess.asked || sess.watching || id != sess.watchID {
		s.mu.Unlock()
		return
	}
	if s.record(EventWatchStarted, sess.fp, "") != nil {
		// No watching without a record of it.
		s.queue(sess, protocol.WatchStop{WatchID: id})
		sess.asked, sess.problem = false, true
	} else {
		sess.watching = true
	}
	s.mu.Unlock()
	s.cfg.OnChange()
}

func (s *Server) onWatchStopped(sess *session, m protocol.WatchStopped) {
	s.mu.Lock()
	if m.WatchID != sess.watchID || !sess.asked {
		s.mu.Unlock()
		return
	}
	s.endWatch(sess, m.Reason)
	sess.problem = true
	sess.retryAt = time.Now().Add(retryWatch)
	s.mu.Unlock()
	s.cfg.OnChange()
}

func (s *Server) onFrame(sess *session, f *protocol.Frame) {
	s.mu.Lock()
	want := s.viewOf(sess)
	// Frames of a stopped watch, or still at full size after shrinking, may be
	// on their way.
	if !sess.watching || f.ID != sess.watchID || f.Width > want.MaxWidth || f.Height > want.MaxHeight {
		s.mu.Unlock()
		return
	}
	sess.frame, sess.frameAt = f.Picture, f.Captured
	sess.seq++
	id, seq := sess.fp.String(), sess.seq
	s.mu.Unlock()
	s.cfg.OnFrame(id, seq)
}

// keepWatching repeats requests that failed or got no answer.
func (s *Server) keepWatching() {
	t := time.NewTicker(time.Second)
	defer t.Stop()
	for {
		select {
		case <-s.ctx.Done():
			return
		case now := <-t.C:
			s.mu.Lock()
			for _, sess := range s.sessions {
				if !s.lesson.IsZero() && !sess.watching && now.After(sess.retryAt) {
					s.askWatch(sess)
				}
			}
			s.mu.Unlock()
		}
	}
}

// StartLesson begins watching every connected student, and later arrivals too.
func (s *Server) StartLesson() error {
	s.mu.Lock()
	defer s.cfg.OnChange()
	defer s.mu.Unlock()
	if !s.lesson.IsZero() {
		return nil
	}
	if err := s.audit.write(EventLessonStarted, Device{}, ""); err != nil {
		return fmt.Errorf("İzleme kaydı yazılamadığı için ders başlatılmadı. (%w)", err)
	}
	s.lesson = time.Now()
	s.chat.class = nil // nor what was said between lessons
	for _, sess := range s.sessions {
		s.askWatch(sess)
	}
	return nil
}

// StopLesson ends all watching and the broadcast.
func (s *Server) StopLesson() {
	s.mu.Lock()
	defer s.cfg.OnChange()
	defer s.mu.Unlock()
	if s.lesson.IsZero() {
		return
	}
	s.lesson = time.Time{}
	s.dropHands()
	// The next lesson does not get this one's class chat. Windows open now
	// keep it: a 1.1.0 student knows no message that clears them.
	s.chat.class = nil
	s.stopBroadcast()
	s.unlock()
	s.setEnlarged(identity.Fingerprint{})
	for _, sess := range s.sessions {
		if sess.asked {
			s.queue(sess, protocol.WatchStop{WatchID: sess.watchID})
		}
		s.endWatch(sess, "lesson_stopped")
		sess.problem = false
	}
	if err := s.audit.write(EventLessonStopped, Device{}, ""); err != nil {
		s.cfg.Log.Error("izleme kaydı yazılamadı", "hata", err)
	}
}

// Remove forgets a device and cuts its connection. The student cannot come
// back without a new approval.
func (s *Server) Remove(fp identity.Fingerprint) error {
	s.mu.Lock()
	d, err := s.store.Remove(fp)
	if err == nil {
		if s.enlarged == fp {
			s.enlarged = identity.Fingerprint{}
		}
		if sess := s.sessions[fp]; sess != nil {
			s.endWatch(sess, "removed")
			sess.cancel()
			delete(s.sessions, fp)
		}
		delete(s.outdated, fp)
		s.forgetChat(fp)
		s.audit.write(EventRemoved, d, "")
	}
	s.mu.Unlock()
	s.cfg.OnChange()
	return err
}

// DeviceView is one tile of the grid.
type DeviceView struct {
	ID       string      `json:"id"`
	Name     string      `json:"name"`
	Hostname string      `json:"hostname"` // the user logged in there
	Address  string      `json:"address"`  // empty before the first connection
	Print    string      `json:"print"`    // fingerprint for people to compare
	PairedAt int64       `json:"pairedAt"` // Unix milliseconds
	SeenAt   int64       `json:"seenAt"`   // Unix milliseconds, zero if never
	Status   Status      `json:"status"`
	Lock     DeviceLock  `json:"lock"`
	Files    DeviceFiles `json:"files"`
	// FilesPercent is how much of the sending went out; FilesReason why it failed.
	FilesPercent int    `json:"filesPercent"`
	FilesReason  string `json:"filesReason"`
	Seq          uint32 `json:"seq"`     // zero while there is no picture
	Showing      bool   `json:"showing"` // the broadcast is on this screen
	// WantsToPresent: the student asked to show its screen to the class.
	WantsToPresent bool `json:"wantsToPresent"`
	// Presenting: this screen is shown to the class now.
	Presenting bool `json:"presenting"`
	// HandUp: the student asks for the word.
	HandUp bool `json:"handUp"`
	// Unread private messages from this student.
	Unread int `json:"unread"`
	// Version is of the program there, as it said at its last connection.
	Version string       `json:"version"`
	Update  DeviceUpdate `json:"update"`
}

// Devices returns the grid in its saved order.
func (s *Server) Devices() []DeviceView {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := []DeviceView{}
	for _, d := range s.store.List() {
		v := DeviceView{ID: d.Fingerprint.String(), Name: d.Name, Hostname: d.Hostname, Print: d.Fingerprint.Display(),
			PairedAt: d.PairedAt.UnixMilli(), Status: StatusOffline}
		if d.Address.IsValid() {
			v.Address = d.Address.String()
		}
		if !d.SeenAt.IsZero() {
			v.SeenAt = d.SeenAt.UnixMilli()
		}
		if s.outdated[d.Fingerprint] {
			v.Status = StatusUpdate
		}
		v.Files, v.FilesPercent, v.FilesReason = s.deviceFiles(d.Fingerprint)
		v.Version = s.versions[d.Fingerprint]
		v.HandUp = s.handUp(d.Fingerprint)
		v.Unread = s.chat.unread[d.Fingerprint]
		if u := s.updates[d.Fingerprint]; u != nil {
			v.Update = DeviceUpdate{State: u.state, Reason: u.reason}
			if u.size > 0 {
				v.Update.Percent = int(u.sent.Load() * 100 / u.size)
			}
		}
		if sess := s.sessions[d.Fingerprint]; sess != nil {
			v.Showing = sess.showing
			v.Lock = s.deviceLock(sess)
			v.WantsToPresent = sess.wantsToPresent
			v.Presenting = s.broadcast != nil && s.broadcast.student == sess.fp
			switch {
			case sess.watching:
				v.Status = StatusWatching
				if sess.frame != nil {
					v.Seq = sess.seq
				}
			case sess.problem:
				v.Status = StatusProblem
			case sess.asked:
				v.Status = StatusStarting
			default:
				v.Status = StatusOnline
			}
		}
		out = append(out, v)
	}
	return out
}

// Enlarged returns the enlarged device, or an empty id while the grid is shown.
func (s *Server) Enlarged() (id string, c Control) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.enlarged.IsZero() {
		return "", ControlOff
	}
	if sess := s.sessions[s.enlarged]; sess != nil {
		return s.enlarged.String(), sess.control
	}
	return s.enlarged.String(), ControlOff
}

// Lesson returns when the running lesson started.
func (s *Server) Lesson() (time.Time, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.lesson, !s.lesson.IsZero()
}

// FramesPath is where the interface fetches pictures: FramesPath + device id.
const FramesPath = "/frames/"

// ServeFrame returns the newest picture of one device.
func (s *Server) ServeFrame(w http.ResponseWriter, r *http.Request) {
	fp, err := identity.ParseFingerprint(strings.TrimPrefix(r.URL.Path, FramesPath))
	var jpg []byte
	if err == nil {
		s.mu.Lock()
		if sess := s.sessions[fp]; sess != nil {
			jpg = sess.frame
		}
		s.mu.Unlock()
	}
	w.Header().Set("Cache-Control", "no-store")
	if jpg == nil {
		http.Error(w, "", http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "image/jpeg")
	w.Write(jpg)
}
