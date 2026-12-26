package shell

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"derslik/internal/capture"
	"derslik/internal/config"
	"derslik/internal/cursor"
	"derslik/internal/input"
	"derslik/internal/student"
)

var trayText = map[student.Status]string{
	student.StatusUnpaired:   "Bu bilgisayar eşleştirilmemiş",
	student.StatusSearching:  "Öğretmen aranıyor",
	student.StatusConnected:  "Öğretmene bağlı",
	student.StatusWatched:    "Ekranınız izleniyor",
	student.StatusControlled: "Öğretmen bilgisayarı kontrol ediyor",
	student.StatusRejected:   "Öğretmen bu bilgisayarı tanımıyor",
	student.StatusUpdate:     "Güncelleme gerekli",
	student.StatusUpdating:   "Güncelleme kuruluyor",
}

func runStudent(assets fs.FS, icon, trayIcon []byte, opts config.Options) error {
	log := studentLog(opts)
	page := &IndicatorPage{want: student.ModeWatch}
	lockPage := &LockPage{}
	files := &FilesPage{}
	cast := &BroadcastPage{}
	chat := &ChatPage{}
	o := baseOptions(assets, icon, opts, "student", log, cast.serve)
	store := student.Store{Dir: opts.StudentDir()}
	info := &InfoPage{store: store}
	if config.DevBuild { // setup does this on an installed computer
		if err := createIdentity(store); err != nil {
			return err
		}
	}
	var window *pairWindow
	pair := student.NewPairMode(store, studentName(), student.DefaultNetwork(), log, savePairing(store), func() { window.show() })
	pair.Prepare = func() error { return runElevated("--prepare") }
	o.Services = []application.Service{application.NewService(page), application.NewService(cast), application.NewService(pair),
		application.NewService(lockPage), application.NewService(files), application.NewService(info), application.NewService(chat)}
	// Starting the program again is how to get its window back. The scheduled
	// task does so as well, but only to bring back a program that was closed.
	o.SingleInstance.OnSecondInstanceLaunch = func(d application.SecondInstanceData) {
		if !slices.Contains(d.Args, "--background") {
			window.invite()
		}
	}
	o.Windows.DisableQuitOnLastWindowClosed = true
	o.Linux.DisableQuitOnLastWindowClosed = true
	app := application.New(o)

	rec, _ := store.Pairing()
	window = newPairWindow(app, pair, opts.Pair || (rec == nil && !opts.Background))

	// The released program has no "quit" in the menu; a development build has,
	// so that it can be closed while trying things out.
	menu := app.NewMenu()
	status := menu.Add(trayText[student.StatusSearching]).SetEnabled(false)
	// Only a question to the teacher, who decides whether the class sees it.
	ask := menu.AddCheckbox("Ekranımı sınıfa göstermek istiyorum", false).SetEnabled(false)
	// The teacher opens these; until then they are greyed out.
	hand := menu.AddCheckbox("Söz istiyorum", false).SetEnabled(false)
	talk := menu.Add("Sohbet").SetEnabled(false).OnClick(func(*application.Context) { chat.show() })
	menu.Add("Öğretmenle eşleştir").OnClick(func(*application.Context) { window.invite() })
	menu.Add("Bilgi").OnClick(func(*application.Context) { info.show() })
	if config.Development() {
		menu.AddSeparator()
		menu.Add("Kapat (geliştirme sürümü)").OnClick(func(*application.Context) { app.Quit() })
	}
	tray := app.SystemTray.New().SetIcon(trayIcon).SetMenu(menu)
	tray.SetTooltip(trayTitle)

	notice := newIndicator(app, page, cast)
	pointer := cursor.NewPointer(log)
	app.OnShutdown(func() { pointer.Mark(false) })
	agent := student.NewAgent(store, studentName(), capture.New(), input.New(log), pointer,
		notice, newProjector(app, cast, notice), newLocker(app, lockPage, notice), log)
	agent.Inbox = inbox(opts)
	files.open(app, agent.Inbox.Dir)
	agent.Inbox.Notice = filesNotice{files}
	info.open(app)
	agent.Update = updateInbox(opts, info)
	agent.OnUpdate = info.noteUpdate
	info.request = agent.RequestUpdate
	ask.OnClick(func(c *application.Context) { agent.AskToPresent(c.IsChecked()) })
	chat.open(app, agent.Chat)
	hand.OnClick(func(c *application.Context) { agent.RaiseHand(c.IsChecked()) })
	agent.Chat.OnPrivate = func() { chat.show() } // the teacher wrote to this student
	agent.Chat.OnChange = func(s student.ChatState) {
		chat.changed(s)
		hand.SetEnabled(s.Connected && s.Settings.Hand)
		hand.SetChecked(s.HandUp)
		talk.SetEnabled(s.Connected)
		if s.Unread > 0 {
			talk.SetLabel(fmt.Sprintf("Sohbet (%d yeni)", s.Unread))
		} else {
			talk.SetLabel("Sohbet")
		}
		menu.Update()
	}
	agent.OnPresent = func(on bool) {
		if on { // the teacher answered
			ask.SetChecked(false)
			menu.Update()
		}
	}
	pair.OnPaired = func() {
		agent.Wake()
		window.closeSoon()
	}
	agent.OnStatus = func(s student.Status) {
		connected := s == student.StatusConnected || s == student.StatusWatched || s == student.StatusControlled
		ask.SetEnabled(connected)
		if !connected {
			ask.SetChecked(false)
		}
		status.SetLabel(trayText[s])
		menu.Update()
		tray.SetTooltip(trayTitle + ": " + trayText[s])
		info.noteStatus(s)
	}
	onStarted(app, func() {
		go func() {
			pointer.Mark(false) // the last run may have ended during control
			agent.Run(app.Context())
		}()
	})
	go pair.Run(app.Context())
	return app.Run()
}

const eventIndicator = "indicator:mode"

// trayTitle says when the program is a development build.
var trayTitle = map[bool]string{false: "Sınıf", true: "Sınıf (geliştirme)"}[config.Development()]

// IndicatorPage lets the notice's page ask what to say and report that the
// text is on screen.
type IndicatorPage struct {
	mu          sync.Mutex
	want, shown student.Mode
}

// Mode returns the text the page should show.
func (p *IndicatorPage) Mode() student.Mode {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.want
}

// Shown is called by the page after it has drawn the text for m.
func (p *IndicatorPage) Shown(m student.Mode) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.shown = m
}

func (p *IndicatorPage) set(m student.Mode) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.want = m
}

func (p *IndicatorPage) drawn() student.Mode {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.shown
}

// indicator is the always-on-top notice the student sees while being watched.
type indicator struct {
	app    *application.App
	window *application.WebviewWindow
	page   *IndicatorPage
	cast   *BroadcastPage // repeats the notice, see there
}

const (
	indicatorWidth  = 480
	indicatorHeight = 44

	// WS_EX_NOACTIVATE | WS_EX_CONTROLPARENT | WS_EX_TOOLWINDOW | WS_EX_TOPMOST:
	// appearing must not take the keyboard away from what the student is typing.
	indicatorStyle = 0x08000000 | 0x00010000 | 0x00000080 | 0x00000008
)

func newIndicator(app *application.App, page *IndicatorPage, cast *BroadcastPage) *indicator {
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
	return &indicator{app, w, page, cast}
}

func (i *indicator) Show(ctx context.Context, mode student.Mode) error {
	i.page.set(mode)
	i.app.Event.Emit(eventIndicator, string(mode))
	i.cast.setNotice(mode)
	i.app.Event.Emit(eventNotice, string(mode))
	if !i.window.IsVisible() {
		i.window.Show()
	}
	i.window.SetAlwaysOnTop(true)
	if s := i.app.Screen.GetPrimary(); s != nil {
		i.window.SetPosition(s.Bounds.X+(s.Bounds.Width-indicatorWidth)/2, s.Bounds.Y)
	}
	t := time.NewTicker(20 * time.Millisecond)
	defer t.Stop()
	for !i.Visible() || i.page.drawn() != mode {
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
	return i.page.drawn() != "" && i.window.IsVisible() && !i.window.IsMinimised()
}

func (i *indicator) Hide() {
	i.window.Hide()
	i.cast.setNotice("")
	i.app.Event.Emit(eventNotice, "")
}

// raise puts the notice back above other topmost windows.
func (i *indicator) raise() {
	if i.window.IsVisible() {
		i.window.SetAlwaysOnTop(true)
	}
}
