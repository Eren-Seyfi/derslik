//go:build server

package shell

import "github.com/wailsapp/wails/v3/pkg/application"

// onStarted runs fn at once: the browser mode used in trials never reports
// that the application started.
func onStarted(_ *application.App, fn func()) { fn() }
