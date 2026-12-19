package shell

import (
	"path/filepath"
	"sync"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"derslik/internal/config"
	"derslik/internal/student"
)

const eventFiles = "files:state"

// inboxName is the folder in the student's Documents that takes files.
const inboxName = "Sınıf"

// FilesState is what the files window shows.
type FilesState struct {
	Phase  string `json:"phase"` // "receiving", "received", "failed", or "" for nothing
	Name   string `json:"name"`
	Done   int64  `json:"done"`
	Total  int64  `json:"total"`
	Reason string `json:"reason"`
}

// FilesPage lets the files window ask what to show, open the folder and go
// away. It never opens a file that came.
type FilesPage struct {
	mu     sync.Mutex
	state  FilesState
	folder string
	window *application.WebviewWindow
	app    *application.App
}

func (p *FilesPage) State() FilesState {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.state
}

// Open shows the folder the files went to.
func (p *FilesPage) Open() error {
	if err := openFolder(p.folder); err != nil {
		return err
	}
	p.Close()
	return nil
}

func (p *FilesPage) Close() { p.window.Hide() }

const (
	filesWidth  = 380
	filesHeight = 132
)

// open makes the window once the application exists.
func (p *FilesPage) open(app *application.App, folder string) {
	p.app, p.folder = app, folder
	p.window = p.app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name: "files", Title: "Öğretmenden dosya", URL: "/?view=files",
		Width: filesWidth, Height: filesHeight,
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

func (p *FilesPage) set(s FilesState, show bool) {
	p.mu.Lock()
	p.state = s
	p.mu.Unlock()
	p.app.Event.Emit(eventFiles, s)
	if show {
		if sc := p.app.Screen.GetPrimary(); sc != nil {
			a := sc.WorkArea
			p.window.SetPosition(a.X+a.Width-filesWidth-16, a.Y+a.Height-filesHeight-16)
		}
		p.window.Show()
		p.window.SetAlwaysOnTop(true)
	}
}

// filesNotice is the student.FileNotice of the window. It is not a service:
// the page cannot call it.
type filesNotice struct{ page *FilesPage }

// Only the start of a sending brings the window up; progress does not take
// the keyboard away again.
func (n filesNotice) Receiving(name string, done, total int64) {
	n.page.set(FilesState{Phase: "receiving", Name: name, Done: done, Total: total}, done == 0)
}

func (n filesNotice) Received(name, folder string) {
	n.page.set(FilesState{Phase: "received", Name: name}, !n.page.window.IsVisible())
}

func (n filesNotice) Failed(name, reason string) {
	n.page.set(FilesState{Phase: "failed", Name: name, Reason: reason}, !n.page.window.IsVisible())
}

// inbox is the student's folder for files from the teacher. A development
// build keeps it beside its other data.
func inbox(opts config.Options) student.Inbox {
	dir := ""
	if config.DevBuild {
		dir = filepath.Join(opts.DataDir, "Belgeler", inboxName)
	} else if docs, err := documentsDir(); err == nil {
		dir = filepath.Join(docs, inboxName)
	}
	return student.Inbox{Dir: dir, Free: freeSpace}
}
