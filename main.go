// Command sinif is the classroom program. One executable plays every role.
package main

import (
	"embed"
	"io/fs"
	"os"

	"derslik/internal/config"
	"derslik/internal/shell"
)

//go:embed all:frontend/dist
var embedded embed.FS

//go:embed build/icon.png
var icon []byte

//go:embed build/tray.png
var trayIcon []byte

func main() {
	opts, err := config.Parse(os.Args[1:])
	if err != nil {
		shell.Fatal(err)
	}
	assets, err := fs.Sub(embedded, "frontend/dist")
	if err != nil {
		shell.Fatal(err)
	}
	if err := shell.Run(assets, icon, trayIcon, opts); err != nil {
		shell.Fatal(err)
	}
}
