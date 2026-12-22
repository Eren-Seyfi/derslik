// Package config resolves the role, the data directory and the command line.
package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

type Role string

const (
	RoleStudent Role = "student"
	RoleTeacher Role = "teacher"
)

func (r Role) Valid() bool { return r == RoleStudent || r == RoleTeacher }

// Version is the application version shown to the other side.
var Version = "0.11.1"

// UpdateRepo is the GitHub repository (owner/name) whose newest release the
// teacher program checks at start-up, the program's only way to the internet.
// Empty checks nothing; set it with -ldflags "-X derslik/internal/config.UpdateRepo=…".
var UpdateRepo = "Eren-Seyfi/derslik"

// PortableRole is set at build time, with -ldflags "-X derslik/internal/config.PortableRole=student",
// for a copy that runs without setup. Its role cannot be changed.
var PortableRole string

// BuildMode is "development" in a build for trying things out, set with
// -ldflags "-X derslik/internal/config.BuildMode=development" from BUILD_MODE in
// .env. It only adds a way to close the student program; paths and security
// stay as in the released program.
var BuildMode = "production"

// RememberGeneration is a file in the teacher folder with a random value that
// every remembered teacher identity is bound to. Replacing or removing it
// forgets them all, whoever's profile they are in. Setup removes it when it
// keeps the teacher's other files.
const RememberGeneration = "remember.gen"

// LegacyRemembered matches the copies that 0.9.1 and 0.9.2 kept in the
// teacher folder, where every user could write.
const LegacyRemembered = "remembered*.json"

// DevPassword is the teacher password of a development build, typed by the
// program itself. A teacher identity made with it is only fit for trying out.
const DevPassword = "gelistirme"

// Development says whether the program may be closed from its tray menu: in a
// development build, and in the Linux developer program.
func Development() bool { return BuildMode == "development" || DevBuild }

type Options struct {
	Role    Role
	DataDir string
	Pair    bool // open the pairing window

	// Portable runs without setup: data belongs to the Windows user, nothing
	// needs an administrator, and nothing protects the files from that user.
	Portable bool

	// Background is how the scheduled task starts the student: without any
	// window, and without disturbing a copy that already runs.
	Background bool

	// The two steps that need administrator rights. They open no window.
	Prepare     bool   // create the student identity; run by setup
	SavePairing string // store a teacher; started by the pairing window
	ApplyUpdate bool   // install an update left for the update task; run by it as SYSTEM
}

// FirstPairingDir, below StudentDir, takes a computer's first teacher.
const FirstPairingDir = "onay"

// Below StudentDir and TeacherDir, a program leaves an update in UpdateInboxDir
// as StagedUpdate: the student one from its teacher, the teacher one from
// GitHub. Setup writes how it went to UpdateResult, below StudentDir for the
// student and in the data folder for the teacher.
const (
	UpdateInboxDir = "gelen-guncelleme"
	StagedUpdate   = "gelen.sinifguncelleme"
	UpdateResult   = "son-guncelleme.json"
)

// StudentDir and TeacherDir are separate so each can carry its own permissions.
func (o Options) StudentDir() string { return filepath.Join(o.DataDir, "student") }
func (o Options) TeacherDir() string { return filepath.Join(o.DataDir, "teacher") }

// Parse reads the command line and, unless a development build overrides it,
// the role file written by the installer.
func Parse(args []string) (Options, error) {
	var o Options
	for _, arg := range args {
		name, value, _ := strings.Cut(strings.TrimLeft(arg, "-"), "=")
		switch name {
		case "pair":
			o.Pair = true
		case "background":
			o.Background = true
		case "prepare":
			o.Prepare = true
		case "save-pairing":
			o.SavePairing = value
		case "apply-update":
			o.ApplyUpdate = true
		case "role", "data-dir":
			if !DevBuild {
				return o, fmt.Errorf("--%s yalnızca geliştirme sürümünde kullanılabilir", name)
			}
			if name == "role" {
				o.Role = Role(value)
			} else {
				o.DataDir = value
			}
		default:
			return o, fmt.Errorf("bilinmeyen parametre: %s", arg)
		}
	}
	if PortableRole != "" {
		if err := o.portable(Role(PortableRole), installed); err != nil {
			return o, err
		}
	}
	if o.DataDir == "" {
		dir, err := defaultDataDir()
		if err != nil {
			return o, fmt.Errorf("veri klasörü bulunamadı: %w", err)
		}
		o.DataDir = dir
	}
	abs, err := filepath.Abs(o.DataDir)
	if err != nil {
		return o, err
	}
	o.DataDir = abs
	if o.Role == "" {
		if o.Role, err = readRole(filepath.Join(o.DataDir, "role.json")); err != nil {
			return o, err
		}
	}
	if !o.Role.Valid() {
		return o, fmt.Errorf("geçersiz rol: %q", o.Role)
	}
	return o, checkRoleFlags(o)
}

// checkRoleFlags refuses what only the other role runs. The update task runs
// on both.
func checkRoleFlags(o Options) error {
	if (o.Pair || o.Prepare || o.SavePairing != "") && o.Role != RoleStudent {
		return errors.New("eşleştirme yalnızca öğrenci bilgisayarında kullanılabilir")
	}
	return nil
}

// portable fills in a copy that runs without setup. It refuses to run beside
// an installed copy: both would use the same ports and the same window.
func (o *Options) portable(role Role, installed func() bool) error {
	if o.Prepare || o.SavePairing != "" || o.ApplyUpdate {
		return errors.New("bu parametre taşınabilir sürümde kullanılmaz")
	}
	if installed() {
		return errors.New("Bu bilgisayarda Sınıf programı kurulu. Kurulu programı kullanın ya da taşınabilir sürümden önce onu kaldırın.")
	}
	o.Portable = true
	if o.Role == "" { // a development build may still choose
		o.Role = role
	}
	if o.DataDir == "" {
		dir, err := portableDataDir()
		if err != nil {
			return fmt.Errorf("veri klasörü bulunamadı: %w", err)
		}
		o.DataDir = dir
	}
	return nil
}

// installed reports whether setup has run on this computer.
func installed() bool {
	dir, err := defaultDataDir()
	if err != nil {
		return false
	}
	_, err = os.Stat(filepath.Join(dir, "role.json"))
	return err == nil
}

func readRole(path string) (Role, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return "", fmt.Errorf("Program bu bilgisayara henüz kurulmamış.\n\nsinif.exe doğrudan açılmaz. SinifKurulum.exe dosyasını çalıştırıp öğretmen veya öğrenciyi seçin.\n\n(%w)", err)
	}
	if err != nil {
		return "", fmt.Errorf("rol dosyası okunamadı, programı yeniden kurun: %w", err)
	}
	var f struct {
		Role Role `json:"role"`
	}
	if err := json.Unmarshal(data, &f); err != nil {
		return "", fmt.Errorf("rol dosyası bozuk, programı yeniden kurun: %w", err)
	}
	return f.Role, nil
}

// WriteFileAtomic replaces path in one step, so a crash never leaves half a file.
func WriteFileAtomic(path string, data []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".tmp-*") // created 0600
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

// WriteJSON writes v with WriteFileAtomic.
func WriteJSON(path string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return WriteFileAtomic(path, data)
}

// ReadJSON reads a file written by WriteJSON.
func ReadJSON(path string, v any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(data, v); err != nil {
		return fmt.Errorf("%s bozuk: %w", filepath.Base(path), err)
	}
	return nil
}
