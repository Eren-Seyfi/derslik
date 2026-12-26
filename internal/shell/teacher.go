package shell

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/application"

	"derslik/internal/capture"
	"derslik/internal/config"
	"derslik/internal/netguard"
	"derslik/internal/online"
	"derslik/internal/release"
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

func pickBackup(app *application.App, window application.Window, save bool, name string) (string, error) {
	const kind, pattern = "Sınıf yedeği", "*.sinifyedek"
	var path string
	var err error
	if save {
		path, err = app.Dialog.SaveFile().SetFilename(name).AddFilter(kind, pattern).AttachToWindow(window).PromptForSingleSelection()
	} else {
		path, err = app.Dialog.OpenFile().SetTitle("Yedek dosyasını seçin").AddFilter(kind, pattern).AttachToWindow(window).PromptForSingleSelection()
	}
	if err != nil && strings.Contains(err.Error(), "cancelled") { // Wails keeps this error to itself
		return "", nil
	}
	return path, err
}

// pickBoard asks where to save the whiteboard, or which saved one to open;
// for every page as a picture it asks for a folder.
func pickBoard(app *application.App, window application.Window, save bool, kind teacher.BoardFile, name string) (string, error) {
	if kind == teacher.BoardFilePictures {
		path, err := app.Dialog.OpenFile().SetTitle("Sayfaların kaydedileceği klasörü seçin").CanChooseDirectories(true).CanChooseFiles(false).
			AttachToWindow(window).PromptForSingleSelection()
		if err != nil && strings.Contains(err.Error(), "cancelled") {
			return "", nil
		}
		return path, err
	}
	filter, pattern := "Sınıf tahtası", "*.siniftahta"
	switch kind {
	case teacher.BoardFilePicture:
		filter, pattern = "PNG resmi", "*.png"
	case teacher.BoardFilePDF:
		filter, pattern = "PDF belgesi", "*.pdf"
	}
	var path string
	var err error
	if save {
		path, err = app.Dialog.SaveFile().SetFilename(name).AddFilter(filter, pattern).AttachToWindow(window).PromptForSingleSelection()
	} else {
		path, err = app.Dialog.OpenFile().SetTitle("Tahta dosyasını seçin").AddFilter(filter, pattern).AttachToWindow(window).PromptForSingleSelection()
	}
	if err != nil && strings.Contains(err.Error(), "cancelled") {
		return "", nil
	}
	return path, err
}

// pickSend asks for files to send, or for one folder: the Windows dialog
// cannot offer both at once.
func pickSend(app *application.App, window application.Window, folder bool) ([]string, error) {
	d := app.Dialog.OpenFile().AttachToWindow(window)
	var paths []string
	var err error
	if folder {
		var p string
		p, err = d.SetTitle("Öğrencilere gönderilecek klasörü seçin").CanChooseDirectories(true).CanChooseFiles(false).PromptForSingleSelection()
		if p != "" {
			paths = []string{p}
		}
	} else {
		paths, err = d.SetTitle("Öğrencilere gönderilecek dosyaları seçin").PromptForMultipleSelection()
	}
	if err != nil && strings.Contains(err.Error(), "cancelled") {
		return nil, nil
	}
	return paths, err
}

// pickUpdate asks for an update file.
func pickUpdate(app *application.App, window application.Window) (string, error) {
	path, err := app.Dialog.OpenFile().SetTitle("Güncelleme dosyasını seçin").AddFilter("Sınıf güncellemesi", "*"+release.Extension).
		AttachToWindow(window).PromptForSingleSelection()
	if err != nil && strings.Contains(err.Error(), "cancelled") {
		return "", nil
	}
	return path, err
}

func runTeacher(assets fs.FS, icon []byte, opts config.Options) error {
	log := openLog(filepath.Join(opts.TeacherDir(), "logs", "app.log"))
	var app *application.App
	var window *application.WebviewWindow
	key, _ := release.Key()
	svc, err := teacher.NewService(teacher.ServerConfig{
		Dir:         opts.TeacherDir(),
		RememberDir: rememberDir(opts),
		DevPassword: devPassword(),
		Hostname:    hostname(),
		Ports:       teacher.DefaultPorts,
		Policy:      netguard.Default(),
		Log:         log,
		OnChange:    func() { app.Event.Emit(eventState) },
		OnFrame:     func(id string, seq uint32) { app.Event.Emit(eventFrame, FrameEvent{id, seq}) },
		Screen:      capture.NewTeacher(),
		// The class must not see the grid with everybody's screens in it.
		OnBroadcast: func(on bool) { window.SetContentProtection(on) },
		Covered:     func() bool { return !window.IsVisible() || hiddenFromCapture(window.NativeWindow()) },
		PickFile:    func(save bool, name string) (string, error) { return pickBackup(app, window, save, name) },
		PickSend:    func(folder bool) ([]string, error) { return pickSend(app, window, folder) },
		PickBoard: func(save bool, kind teacher.BoardFile, name string) (string, error) {
			return pickBoard(app, window, save, kind, name)
		},
		// Updates: a file signed with the release key, given to students of
		// an older version and run here with administrator rights.
		ReleaseKey:   key,
		BuildMode:    releaseMode(),
		PickUpdate:   func() (string, error) { return pickUpdate(app, window) },
		RunInstaller: startElevated,
		// New versions come from GitHub, signed with the release key; the
		// update task installs them without asking for administrator rights.
		Releases:      releases(),
		RunUpdateTask: startUpdateTask,
		UpdateResult:  updateResultPath(opts),
		ProgramFile:   programFile(),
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
	onStarted(app, func() { go svc.RunChecks() })
	return app.Run()
}

// programFile is the running program, "" if Windows does not say.
func programFile() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	return exe
}

// releases is where the teacher program looks for a new version: nowhere in
// the Linux trial build.
func releases() teacher.Releases {
	if config.DevBuild || config.UpdateRepo == "" {
		return nil
	}
	return online.GitHub(config.UpdateRepo)
}

// updateResultPath is where the update task's setup says how it went: in the
// data folder, which only administrators write.
func updateResultPath(opts config.Options) string {
	return filepath.Join(opts.DataDir, config.UpdateResult)
}

// devPassword is typed by the program itself in a development build.
func devPassword() string {
	if config.Development() {
		return config.DevPassword
	}
	return ""
}
