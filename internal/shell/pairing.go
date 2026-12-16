package shell

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"derslik/internal/config"
	"derslik/internal/netguard"
	"derslik/internal/protocol"
	"derslik/internal/student"
)

// The pairing window belongs to the normal program, without administrator
// rights: WebView2 gives such rights up by itself and then cannot open a data
// directory that only administrators may write. The two steps that do need
// rights run in short programs of their own that open no window.

// pairWindow shows the code and a teacher's request for approval.
type pairWindow struct {
	window *application.WebviewWindow
	pair   *student.PairMode
}

func newPairWindow(app *application.App, pair *student.PairMode, visible bool) *pairWindow {
	w := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name: "pair", Title: "Öğretmenle eşleştir", URL: "/?view=pair",
		Width: 560, Height: 500, DisableResize: true, Hidden: !visible,
		BackgroundColour:           application.NewRGB(243, 245, 242),
		DefaultContextMenuDisabled: !config.DevBuild,
	})
	pair.SetOpen(visible)
	w.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		e.Cancel() // the program goes on without it
		w.Hide()
		pair.SetOpen(false)
	})
	return &pairWindow{w, pair}
}

func (p *pairWindow) show() {
	p.pair.SetOpen(true)
	if p.window.IsMinimised() {
		p.window.UnMinimise()
	}
	p.window.Show()
	p.window.Focus()
}

func createIdentity(store student.Store) error {
	if err := store.Prepare(); err != nil {
		return err
	}
	_, err := store.CreateIdentity()
	return err
}

// prepareStudent is `--prepare`, run by setup.
func prepareStudent(opts config.Options) error {
	if !elevated() {
		return errors.New("Bu adım yönetici izni gerektirir. Kur.cmd dosyasını çalıştırın.")
	}
	return createIdentity(student.Store{Dir: opts.StudentDir()})
}

// savePairing returns the function that stores a proven teacher. Students may
// not change their teacher, so Windows asks for an administrator.
func savePairing(store student.Store) func(student.Record) error {
	return func(r student.Record) error {
		if elevated() {
			return store.SavePairing(r)
		}
		data, err := json.Marshal(r)
		if err != nil {
			return err
		}
		if err := runElevated("--save-pairing=" + base64.RawURLEncoding.EncodeToString(data)); err != nil {
			return err
		}
		for end := time.Now().Add(20 * time.Second); time.Now().Before(end); time.Sleep(200 * time.Millisecond) {
			if now, err := store.Pairing(); err == nil && now != nil && now.Teacher == r.Teacher && now.PairedAt.Equal(r.PairedAt) {
				return nil
			}
		}
		return errors.New("eşleşme kaydı yazılmadı")
	}
}

// saveRequested is `--save-pairing`, the other end of savePairing.
func saveRequested(opts config.Options) error {
	if !elevated() {
		return errors.New("Eşleşmeyi kaydetmek yönetici izni gerektirir.")
	}
	rec, err := parseRecord(opts.SavePairing)
	if err != nil {
		return err
	}
	store := student.Store{Dir: opts.StudentDir()}
	if err := store.Prepare(); err != nil {
		return err
	}
	return store.SavePairing(rec)
}

func parseRecord(arg string) (student.Record, error) {
	var r student.Record
	data, err := base64.RawURLEncoding.DecodeString(arg)
	if err == nil {
		err = json.Unmarshal(data, &r)
	}
	if err != nil || r.Teacher.IsZero() || !protocol.ValidName(r.TeacherName) || r.PairedAt.IsZero() ||
		(r.Address.IsValid() && !netguard.Default().Allows(r.Address)) {
		return r, errors.New("Eşleşme bilgisi geçersiz.")
	}
	return r, nil
}
