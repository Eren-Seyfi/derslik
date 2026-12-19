package shell

import (
	"net/http"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"derslik/internal/student"
)

const (
	eventBroadcast = "broadcast:picture" // number of the newest picture, 0 when it ends
	eventNotice    = "broadcast:notice"  // student.Mode, or empty

	broadcastPath = "/broadcast"

	// raiseInterval is how often the windows are put back in their order. A
	// click on the picture lifts it above the notice.
	raiseInterval = time.Second
)

// BroadcastPage is what the page with the teacher's screen works with. It also
// carries the notice of being watched: the page draws it itself, so that it is
// there even while the separate notice window is covered by this one.
type BroadcastPage struct {
	mu      sync.Mutex
	picture []byte
	seq     uint32
	loaded  bool // the page has fetched a picture since the window opened
	notice  student.Mode
}

// BroadcastState is what a freshly loaded page asks for.
type BroadcastState struct {
	Seq    uint32       `json:"seq"` // zero while there is no picture
	Notice student.Mode `json:"notice"`
}

func (p *BroadcastPage) State() BroadcastState {
	p.mu.Lock()
	defer p.mu.Unlock()
	st := BroadcastState{Notice: p.notice}
	if p.picture != nil {
		st.Seq = p.seq
	}
	return st
}

func (p *BroadcastPage) setNotice(m student.Mode) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.notice = m
}

// put returns the number to announce, or zero if the page has this very picture
// already.
func (p *BroadcastPage) put(picture []byte) (seq uint32, loaded bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.loaded && len(p.picture) == len(picture) && &p.picture[0] == &picture[0] {
		return 0, true
	}
	p.picture = picture
	p.seq++
	return p.seq, p.loaded
}

func (p *BroadcastPage) clear() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.picture, p.loaded = nil, false
}

// serve hands the newest picture to the page.
func (p *BroadcastPage) serve(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != broadcastPath {
			next.ServeHTTP(w, r)
			return
		}
		p.mu.Lock()
		picture := p.picture
		p.loaded = p.loaded || picture != nil
		p.mu.Unlock()
		w.Header().Set("Cache-Control", "no-store")
		if picture == nil {
			http.Error(w, "", http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", http.DetectContentType(picture)) // JPEG or PNG
		w.Write(picture)
	})
}

// projector is the full-screen window with the teacher's screen. It stays
// hidden until there is a picture.
type projector struct {
	app    *application.App
	window *application.WebviewWindow
	page   *BroadcastPage
	notice *indicator
	shown  bool
	bounds application.Rect // of the screen the window was fitted to
	raised time.Time
}

func newProjector(app *application.App, page *BroadcastPage, notice *indicator) *projector {
	w := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name: "broadcast", Title: "Öğretmenin ekranı", URL: "/?view=broadcast",
		Hidden: true, Frameless: true, AlwaysOnTop: true,
		DefaultContextMenuDisabled: true,
		BackgroundColour:           application.NewRGB(0, 0, 0),
		Windows:                    application.WindowsWindow{HiddenOnTaskbar: true},
	})
	w.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) { e.Cancel() })
	return &projector{app: app, window: w, page: page, notice: notice}
}

func (p *projector) Show(picture []byte) bool {
	seq, loaded := p.page.put(picture)
	if seq != 0 {
		p.app.Event.Emit(eventBroadcast, seq)
	}
	if !p.shown || !p.window.IsVisible() || p.window.IsMinimised() {
		p.shown = true
		p.open()
	}
	if time.Since(p.raised) >= raiseInterval {
		p.raised = time.Now()
		p.window.SetAlwaysOnTop(true)
		p.notice.raise()
	}
	return loaded && p.window.IsVisible()
}

func (p *projector) open() {
	p.raised = time.Time{}
	if p.window.IsMinimised() {
		p.window.UnMinimise()
	}
	if s := p.app.Screen.GetPrimary(); s != nil && s.Bounds != p.bounds {
		p.bounds = s.Bounds
		p.window.UnFullscreen() // fitted to a size the screen no longer has
		p.window.SetPosition(s.Bounds.X, s.Bounds.Y)
	}
	p.window.Show()
	p.window.Fullscreen()
	// What the student types now must not end up in a program they cannot see.
	p.window.Focus()
}

func (p *projector) Hide() {
	if !p.shown {
		return
	}
	p.shown = false
	p.window.Hide()
	p.page.clear()
	p.app.Event.Emit(eventBroadcast, uint32(0))
}
