// Package shell connects the roles to Wails: windows, tray and bindings.
package shell

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"

	"github.com/wailsapp/wails/v3/pkg/application"

	"derslik/internal/config"
	"derslik/internal/protocol"
)

// Run starts only the chosen role and blocks until it exits.
func Run(assets fs.FS, icon, trayIcon []byte, opts config.Options) error {
	switch {
	case opts.Prepare:
		return prepareStudent(opts)
	case opts.SavePairing != "":
		return saveRequested(opts)
	case opts.ApplyUpdate:
		if err := applyUpdate(opts); err != nil {
			return quiet{err} // SYSTEM's window would wait unseen
		}
		return nil
	case opts.Role == config.RoleTeacher:
		return runTeacher(assets, icon, opts)
	default:
		return runStudent(assets, icon, trayIcon, opts)
	}
}

func hostname() string {
	h, _ := os.Hostname()
	return protocol.CleanName(h, "Bilgisayar")
}

// baseOptions are shared by all modes. instance makes a second copy in the same
// Windows session exit; the named mutex behind it is local to the session.
func baseOptions(assets fs.FS, icon []byte, opts config.Options, instance string, log *slog.Logger, frames application.Middleware) application.Options {
	if config.DevBuild { // let several data directories run side by side
		sum := sha256.Sum256([]byte(opts.DataDir))
		instance += "-" + hex.EncodeToString(sum[:4])
	}
	return application.Options{
		Name:        "Sınıf",
		Description: "Sınıf yönetimi",
		Icon:        icon,
		Logger:      log,
		LogLevel:    slog.LevelWarn,
		Assets: application.AssetOptions{
			Handler:        application.AssetFileServerFS(assets),
			Middleware:     frames,
			DisableLogging: true,
		},
		SingleInstance: &application.SingleInstanceOptions{UniqueID: "sinif." + instance},
		Linux:          application.LinuxOptions{ProgramName: "sinif"},
	}
}

func passThrough(next http.Handler) http.Handler { return next }

// openLog appends to a file that starts over once it gets large. Codes, keys
// and pictures are never logged.
func openLog(path string) *slog.Logger {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err == nil {
		flags := os.O_CREATE | os.O_WRONLY | os.O_APPEND
		if fi, err := os.Stat(path); err == nil && fi.Size() > 5<<20 {
			flags |= os.O_TRUNC
		}
		if f, err := os.OpenFile(path, flags, 0o600); err == nil {
			return newLog(f)
		}
	}
	return newLog(os.Stderr)
}

func newLog(f *os.File) *slog.Logger {
	var out io.Writer = f
	if config.DevBuild && f != os.Stderr {
		out = io.MultiWriter(f, os.Stderr)
	}
	return slog.New(slog.NewTextHandler(out, nil))
}

// rememberDir is where the teacher program keeps its identity for the
// logged-in Windows user: under %LOCALAPPDATA%, which other users cannot write.
// Empty turns remembering off.
func rememberDir(opts config.Options) string {
	if config.DevBuild {
		return filepath.Join(opts.DataDir, "kullanici")
	}
	dir, err := os.UserCacheDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "Sinif", "hatirlanan")
}

// studentLog belongs to the logged-in user, who cannot write to ProgramData.
func studentLog(opts config.Options) *slog.Logger {
	if config.DevBuild {
		return openLog(filepath.Join(opts.DataDir, "student.log"))
	}
	dir, err := os.UserCacheDir()
	if err != nil {
		return slog.New(slog.DiscardHandler)
	}
	return openLog(filepath.Join(dir, "Sinif", "student.log"))
}

// ErrDeclined means the person at the screen said no; they need no message.
var ErrDeclined = errors.New("vazgeçildi")

// quiet is an error no window may show: nobody would see it.
type quiet struct{ error }

func (q quiet) Unwrap() error { return q.error }

// Fatal shows an error that happened before there was a window.
func Fatal(err error) {
	fmt.Fprintln(os.Stderr, err)
	if !errors.Is(err, ErrDeclined) && !errors.As(err, new(quiet)) {
		messageBox(err.Error())
	}
	os.Exit(1)
}
