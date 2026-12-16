package shell

import (
	"io/fs"
	"log/slog"

	"github.com/wailsapp/wails/v3/pkg/application"

	"derslik/internal/config"
	"derslik/internal/student"
)

func runPair(assets fs.FS, icon []byte, opts config.Options) error {
	if restarted, err := ensureElevated(); err != nil || restarted {
		return err
	}
	// Elevated from here on: every file goes to the administrators' directory.
	store := student.Store{Dir: opts.StudentDir()}
	if err := store.Prepare(); err != nil {
		return err
	}
	log := slog.New(slog.DiscardHandler)
	if f, err := store.CreateLog(); err == nil { // in use if --pair is already open
		defer f.Close()
		log = newLog(f)
	}
	pair, err := student.NewPairMode(store, hostname(), student.DefaultNetwork(), log)
	if err != nil {
		return err
	}
	o := baseOptions(assets, icon, opts, "pair", log, passThrough)
	o.Windows.WebviewUserDataPath = store.WebviewDir()
	o.Services = []application.Service{application.NewService(pair)}
	app := application.New(o) // a second copy ends here, before touching the first one's files
	if err := store.CreateWebviewDir(); err != nil {
		return err
	}
	app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name: "pair", Title: "Öğretmenle eşleştir", URL: "/?view=pair",
		Width: 560, Height: 480, DisableResize: true,
		BackgroundColour:           application.NewRGB(243, 245, 242),
		DefaultContextMenuDisabled: !config.DevBuild,
	})
	go pair.Run(app.Context()) // needs no window, so it need not wait for one
	return app.Run()
}
