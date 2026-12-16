package shell

import (
	"io/fs"

	"github.com/wailsapp/wails/v3/pkg/application"

	"derslik/internal/config"
	"derslik/internal/student"
)

func runPair(assets fs.FS, icon []byte, opts config.Options) error {
	if restarted, err := ensureElevated(); err != nil || restarted {
		return err
	}
	log := studentLog(opts)
	pair, err := student.NewPairMode(student.Store{Dir: opts.StudentDir()}, hostname(), student.DefaultNetwork(), log)
	if err != nil {
		return err
	}
	o := baseOptions(assets, icon, opts, "pair", log, passThrough)
	o.Services = []application.Service{application.NewService(pair)}
	app := application.New(o)
	app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name: "pair", Title: "Öğretmenle eşleştir", URL: "/?view=pair",
		Width: 560, Height: 480, DisableResize: true,
		BackgroundColour:           application.NewRGB(243, 245, 242),
		DefaultContextMenuDisabled: !config.DevBuild,
	})
	go pair.Run(app.Context()) // needs no window, so it need not wait for one
	return app.Run()
}
