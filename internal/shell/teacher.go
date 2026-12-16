package shell

import (
	"io/fs"
	"path/filepath"

	"github.com/wailsapp/wails/v3/pkg/application"

	"derslik/internal/capture"
	"derslik/internal/config"
	"derslik/internal/netguard"
	"derslik/internal/teacher"
)

// FrameEvent tells the window to fetch a new picture.
type FrameEvent struct {
	ID  string `json:"id"`
	Seq uint32 `json:"seq"`
}

// Events the teacher window listens to.
const (
	eventState = "teacher:state"
	eventFrame = "teacher:frame"
)

func runTeacher(assets fs.FS, icon []byte, opts config.Options) error {
	log := openLog(filepath.Join(opts.TeacherDir(), "logs", "app.log"))
	var app *application.App
	var window *application.WebviewWindow
	svc, err := teacher.NewService(teacher.ServerConfig{
		Dir:      opts.TeacherDir(),
		Hostname: hostname(),
		Ports:    teacher.DefaultPorts,
		Policy:   netguard.Default(),
		Log:      log,
		OnChange: func() { app.Event.Emit(eventState) },
		OnFrame:  func(id string, seq uint32) { app.Event.Emit(eventFrame, FrameEvent{id, seq}) },
		Screen:   capture.New(),
		// The class must not see the grid with everybody's screens in it.
		OnBroadcast: func(on bool) { window.SetContentProtection(on) },
		Covered:     func() bool { return !window.IsVisible() || hiddenFromCapture(window.NativeWindow()) },
	})
	if err != nil {
		return err
	}
	o := baseOptions(assets, icon, opts, "teacher", log, svc.FrameHandler)
	o.Services = []application.Service{application.NewService(svc)}
	o.OnShutdown = svc.Close
	o.SingleInstance.OnSecondInstanceLaunch = func(application.SecondInstanceData) {
		window.UnMinimise()
		window.Show()
		window.Focus()
	}
	app = application.New(o)
	window = app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name: "teacher", Title: "Sınıf", URL: "/?view=teacher",
		Width: 1280, Height: 800, MinWidth: 760, MinHeight: 520,
		BackgroundColour:           application.NewRGB(243, 245, 242),
		DefaultContextMenuDisabled: !config.DevBuild,
	})
	return app.Run()
}
