package shell

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"derslik/internal/input"
)

const eventLock = "lock:mode"

// Kinds of lock notice.
const (
	lockScreen = "screen" // covers the primary screen
	lockInput  = "input"  // a banner at the bottom
)

// LockPage lets the lock window's page ask what to show and report that it is
// drawn.
type LockPage struct {
	mu          sync.Mutex
	want, shown string
}

// Mode returns the notice the page should show: "screen", "input" or "".
func (p *LockPage) Mode() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.want
}

// Shown is called by the page after it has drawn mode.
func (p *LockPage) Shown(mode string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.shown = mode
}

func (p *LockPage) set(mode string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.want = mode
	if mode == "" {
		p.shown = ""
	}
}

func (p *LockPage) drawn() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.shown
}

const (
	lockBannerWidth  = 520
	lockBannerHeight = 48
)

// locker is the student's lock: a notice that cannot be closed, and the
// blocker behind it. Input is held only while the notice is up.
type locker struct {
	app     *application.App
	window  *application.WebviewWindow
	page    *LockPage
	notice  *indicator // stays above the lock
	blocker input.Blocker

	mu     sync.Mutex
	mode   string
	cancel context.CancelFunc // of the raise loop
}

func newLocker(app *application.App, page *LockPage, notice *indicator) *locker {
	w := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name: "lock", Title: "Kilitli", URL: "/?view=lock",
		Hidden: true, Frameless: true, AlwaysOnTop: true, DisableResize: true,
		DefaultContextMenuDisabled: true,
		BackgroundColour:           application.NewRGB(24, 54, 45),
		Windows:                    application.WindowsWindow{HiddenOnTaskbar: true, ExStyle: indicatorStyle},
	})
	w.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) { e.Cancel() })
	return &locker{app: app, window: w, page: page, notice: notice}
}

func (l *locker) Lock(ctx context.Context, screen bool) error {
	mode := lockInput
	if screen {
		mode = lockScreen
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.page.set(mode)
	l.app.Event.Emit(eventLock, mode)
	if mode != l.mode || !l.window.IsVisible() {
		l.place(mode)
	}
	l.mode = mode
	t := time.NewTicker(20 * time.Millisecond)
	defer t.Stop()
	for !l.window.IsVisible() || l.page.drawn() != mode {
		select {
		case <-ctx.Done():
			l.unlock()
			return errors.New("kilit uyarısı zamanında görünmedi")
		case <-t.C:
		}
	}
	if err := l.blocker.Start(); err != nil {
		l.unlock()
		return err
	}
	l.raise()
	if l.cancel == nil {
		var rctx context.Context
		rctx, l.cancel = context.WithCancel(context.Background())
		go l.keepOnTop(rctx)
	}
	return nil
}

// place fits the window to the notice. Only the primary screen is covered,
// as only it is watched.
func (l *locker) place(mode string) {
	s := l.app.Screen.GetPrimary()
	if s == nil {
		return
	}
	b := s.Bounds
	if l.window.IsMinimised() {
		l.window.UnMinimise()
	}
	if mode == lockScreen {
		l.window.SetPosition(b.X, b.Y)
		l.window.Show()
		l.window.Fullscreen()
	} else {
		l.window.UnFullscreen()
		l.window.SetSize(lockBannerWidth, lockBannerHeight)
		l.window.SetPosition(b.X+(b.Width-lockBannerWidth)/2, b.Y+b.Height-lockBannerHeight-48)
		l.window.Show()
	}
	l.window.SetAlwaysOnTop(true)
	l.notice.raise()
}

// raise puts the input cover on top, then the lock notice above it and the
// watch notice above both.
func (l *locker) raise() {
	l.blocker.Raise()
	l.window.SetAlwaysOnTop(true)
	l.notice.raise()
}

// keepOnTop puts the lock back over windows that came up since, and the
// watch notice back over the lock.
func (l *locker) keepOnTop(ctx context.Context) {
	t := time.NewTicker(raiseInterval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			l.mu.Lock()
			if l.mode != "" {
				if !l.window.IsVisible() || l.window.IsMinimised() {
					l.place(l.mode)
				}
				l.raise()
			}
			l.mu.Unlock()
		}
	}
}

func (l *locker) Unlock() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.unlock()
}

// unlock needs mu. Input flows again before the notice goes.
func (l *locker) unlock() {
	l.blocker.Stop()
	if l.cancel != nil {
		l.cancel()
		l.cancel = nil
	}
	if l.mode != "" || l.window.IsVisible() {
		l.window.UnFullscreen()
		l.window.Hide()
	}
	l.mode = ""
	l.page.set("")
	l.app.Event.Emit(eventLock, "")
}

func (l *locker) AllowTeacher(on bool) { l.blocker.AllowTeacher(on) }
