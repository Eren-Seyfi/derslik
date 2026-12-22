package shell

import (
	"path/filepath"
	"sync"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"derslik/internal/config"
	"derslik/internal/release"
	"derslik/internal/student"
)

const eventInfo = "info:state"

// InfoState is what the student's information window shows.
type InfoState struct {
	Version        string `json:"version"`
	Teacher        string `json:"teacher"` // the paired teacher's name
	TeacherVersion string `json:"teacherVersion"`
	State          string `json:"state"` // student.Update… or empty while not connected
	Percent        int    `json:"percent"`
	Error          string `json:"error"`
	Portable       bool   `json:"portable"`
	CanRequest     bool   `json:"canRequest"`
}

// InfoPage lets the information window ask what to show and ask the teacher
// for its update.
type InfoPage struct {
	mu        sync.Mutex
	update    student.UpdateState
	connected bool
	portable  bool
	store     student.Store
	request   func()
	app       *application.App
	window    *application.WebviewWindow
}

func (p *InfoPage) State() InfoState {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.stateLocked()
}

func (p *InfoPage) stateLocked() InfoState {
	s := InfoState{Version: config.Version, Portable: p.portable}
	if rec, err := p.store.Pairing(); err == nil && rec != nil {
		s.Teacher = rec.TeacherName
	}
	if p.update.Version != "" {
		s.Version = p.update.Version
	}
	if p.connected {
		s.TeacherVersion, s.State, s.Percent, s.Error = p.update.TeacherVersion, p.update.State, p.update.Percent, p.update.Error
		s.CanRequest = !p.portable && (s.State == student.UpdateFailedState || s.State == student.UpdateTeacherNewer)
	}
	return s
}

// RequestUpdate asks the teacher to send its update again.
func (p *InfoPage) RequestUpdate() {
	if p.request != nil {
		p.request()
	}
}

func (p *InfoPage) Close() { p.window.Hide() }

const (
	infoWidth  = 380
	infoHeight = 176
)

// open makes the window once the application exists.
func (p *InfoPage) open(app *application.App) {
	p.app = app
	p.window = app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name: "info", Title: "Sınıf: bilgi", URL: "/?view=info",
		Width: infoWidth, Height: infoHeight,
		Hidden: true, Frameless: true, AlwaysOnTop: true, DisableResize: true,
		DefaultContextMenuDisabled: true,
		BackgroundColour:           application.NewRGB(255, 255, 255),
		Windows:                    application.WindowsWindow{HiddenOnTaskbar: true},
	})
	p.window.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		e.Cancel()
		p.window.Hide()
	})
}

// show brings the window up in the corner, like the files window.
func (p *InfoPage) show() {
	if sc := p.app.Screen.GetPrimary(); sc != nil {
		a := sc.WorkArea
		p.window.SetPosition(a.X+a.Width-infoWidth-16, a.Y+a.Height-infoHeight-16)
	}
	p.window.Show()
	p.window.SetAlwaysOnTop(true)
}

func (p *InfoPage) changed() {
	p.mu.Lock()
	s := p.stateLocked()
	p.mu.Unlock()
	if p.app != nil {
		p.app.Event.Emit(eventInfo, s)
	}
}

func (p *InfoPage) noteUpdate(u student.UpdateState) {
	p.mu.Lock()
	p.update = u
	p.mu.Unlock()
	p.changed()
}

func (p *InfoPage) noteStatus(s student.Status) {
	on := s == student.StatusConnected || s == student.StatusWatched || s == student.StatusControlled || s == student.StatusUpdating
	p.mu.Lock()
	changed := p.connected != on
	p.connected = on
	p.mu.Unlock()
	if changed {
		p.changed()
	}
}

// installing tells the student before the update task closes the program.
func (p *InfoPage) installing() {
	p.mu.Lock()
	p.update.State, p.update.Percent, p.update.Error = student.UpdateInstallingState, 100, ""
	p.mu.Unlock()
	p.changed()
	if p.app != nil {
		p.show()
	}
}

// updateInbox is where the student program leaves an update for the update
// task. The installed program only: the update task is part of setup.
func updateInbox(opts config.Options, page *InfoPage) student.UpdateInbox {
	key, _ := release.Key()
	return student.UpdateInbox{
		Dir:        filepath.Join(opts.StudentDir(), config.UpdateInboxDir),
		ResultFile: filepath.Join(opts.StudentDir(), config.UpdateResult),
		Key:        key,
		Mode:       releaseMode(),
		Portable:   opts.Portable,
		Apply: func() error {
			page.installing()
			return startUpdateTask()
		},
	}
}
