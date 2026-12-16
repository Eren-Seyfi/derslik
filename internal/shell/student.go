package shell

import (
	"context"
	"errors"
	"io/fs"
	"sync/atomic"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"derslik/internal/capture"
	"derslik/internal/config"
	"derslik/internal/student"
)

var trayText = map[student.Status]string{
	student.StatusUnpaired:  "Bu bilgisayar eşleştirilmemiş",
	student.StatusSearching: "Öğretmen aranıyor",
	student.StatusConnected: "Öğretmene bağlı",
	student.StatusWatched:   "Ekranınız izleniyor",
	student.StatusRejected:  "Öğretmen bu bilgisayarı tanımıyor",
	student.StatusUpdate:    "Güncelleme gerekli",
}

func runStudent(assets fs.FS, icon, trayIcon []byte, opts config.Options) error {
	log := studentLog(opts)
	page := &IndicatorPage{}
	o := baseOptions(assets, icon, opts, "student", log, passThrough)
	o.Services = []application.Service{application.NewService(page)}
	o.Windows.DisableQuitOnLastWindowClosed = true
	o.Linux.DisableQuitOnLastWindowClosed = true
	app := application.New(o)

	// The menu shows the state and offers nothing to click: there is no "quit".
	menu := app.NewMenu()
	status := menu.Add(trayText[student.StatusSearching]).SetEnabled(false)
	tray := app.SystemTray.New().SetIcon(trayIcon).SetMenu(menu)
	tray.SetTooltip("Sınıf")

	agent := student.NewAgent(student.Store{Dir: opts.StudentDir()}, hostname(), capture.New(), newIndicator(app, page), log)
	agent.OnStatus = func(s student.Status) {
		status.SetLabel(trayText[s])
		menu.Update()
		tray.SetTooltip("Sınıf: " + trayText[s])
	}
	app.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(*application.ApplicationEvent) {
		go agent.Run(app.Context())
	})
	return app.Run()
}

// IndicatorPage lets the notice's page report that its text is on screen.
type IndicatorPage struct{ ready atomic.Bool }

// Ready is called by the page after it has been drawn.
func (p *IndicatorPage) Ready() { p.ready.Store(true) }

// indicator is the always-on-top notice the student sees while being watched.
type indicator struct {
	window *application.WebviewWindow
	page   *IndicatorPage
}

const (
	indicatorWidth  = 400
	indicatorHeight = 44

	// WS_EX_NOACTIVATE | WS_EX_CONTROLPARENT | WS_EX_TOOLWINDOW | WS_EX_TOPMOST:
	// appearing must not take the keyboard away from what the student is typing.
	indicatorStyle = 0x08000000 | 0x00010000 | 0x00000080 | 0x00000008
)

func newIndicator(app *application.App, page *IndicatorPage) *indicator {
	w := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name: "indicator", Title: "Ekranınız izleniyor", URL: "/?view=indicator",
		Width: indicatorWidth, Height: indicatorHeight,
		Hidden: true, Frameless: true, AlwaysOnTop: true, DisableResize: true,
		DefaultContextMenuDisabled: true,
		BackgroundColour:           application.NewRGB(242, 200, 75),
		Windows:                    application.WindowsWindow{HiddenOnTaskbar: true, ExStyle: indicatorStyle},
	})
	// Alt+F4 and friends do nothing. Only Hide removes the notice, and the
	// capture loop calls it after the last picture.
	w.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) { e.Cancel() })
	return &indicator{w, page}
}

func (i *indicator) Show(ctx context.Context) error {
	i.window.Show()
	i.window.SetAlwaysOnTop(true)
	if s := application.Get().Screen.GetPrimary(); s != nil {
		i.window.SetPosition(s.Bounds.X+(s.Bounds.Width-indicatorWidth)/2, s.Bounds.Y)
	}
	t := time.NewTicker(50 * time.Millisecond)
	defer t.Stop()
	for !i.Visible() {
		select {
		case <-ctx.Done():
			return errors.New("gösterge zamanında görünmedi")
		case <-t.C:
		}
	}
	return nil
}

// Visible needs both the window and its drawn page: an empty window tells the
// student nothing.
func (i *indicator) Visible() bool {
	return i.page.ready.Load() && i.window.IsVisible() && !i.window.IsMinimised()
}

func (i *indicator) Hide() { i.window.Hide() }
