package setup

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"

	"derslik/internal/acl"
	"derslik/internal/config"
	"derslik/internal/netguard"
)

const (
	folder       = "Sinif"
	taskName     = "Sinif"
	exeName      = "sinif.exe"
	removerName  = "kaldir.exe"
	webviewName  = "webview2.exe"
	logName      = "kurulum.log"
	uninstallKey = `SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall\Sinif`
	webviewID    = `{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}`
)

// Setup knows the places on this computer. Payload holds the files to install;
// the uninstaller has none.
type Setup struct {
	Payload fs.FS

	program, data, system, root string
	desktop, menu               string
}

func New(payload fs.FS) (*Setup, error) {
	s := &Setup{Payload: payload}
	for _, f := range []struct {
		to *string
		id *windows.KNOWNFOLDERID
	}{
		{&s.program, windows.FOLDERID_ProgramFiles}, {&s.data, windows.FOLDERID_ProgramData}, {&s.system, windows.FOLDERID_System},
		{&s.root, windows.FOLDERID_Windows}, {&s.desktop, windows.FOLDERID_PublicDesktop}, {&s.menu, windows.FOLDERID_CommonPrograms},
	} {
		path, err := windows.KnownFolderPath(f.id, 0)
		if err != nil {
			return nil, fmt.Errorf("Windows klasörleri bulunamadı. (%w)", err)
		}
		*f.to = path
	}
	s.program = filepath.Join(s.program, folder)
	s.data = filepath.Join(s.data, folder)
	return s, nil
}

func (s *Setup) exe() string      { return filepath.Join(s.program, exeName) }
func (s *Setup) remover() string  { return filepath.Join(s.program, removerName) }
func (s *Setup) roleFile() string { return filepath.Join(s.data, "role.json") }

// HasProgram is false in the uninstaller.
func (s *Setup) HasProgram() bool { return s.has(exeName) }
func (s *Setup) has(name string) bool {
	_, err := fs.Stat(s.Payload, name)
	return err == nil
}

type roleFile struct {
	Role config.Role `json:"role"`
}

// Installed trusts the role file only next to a program that just an
// administrator can have put there.
func (s *Setup) Installed() Installed {
	var f roleFile
	if _, err := os.Stat(s.exe()); err != nil || config.ReadJSON(s.roleFile(), &f) != nil || !f.Role.Valid() {
		return Installed{}
	}
	now := Installed{Role: f.Role}
	if k, err := registry.OpenKey(registry.LOCAL_MACHINE, uninstallKey, registry.QUERY_VALUE); err == nil {
		now.Version, _, _ = k.GetStringValue("DisplayVersion")
		k.Close()
	}
	return now
}

// Install puts the program in place, or updates it. It may run again after a
// failure at any point.
func (s *Setup) Install(role config.Role, image bool) (err error) {
	update := s.Installed().Role != ""
	if !webviewInstalled() && !s.has(webviewName) {
		return errors.New("Bu bilgisayarda Microsoft Edge WebView2 Runtime yok ve bu kurulum dosyası onu içermiyor. Önce WebView2'yi kurun.")
	}
	if err := os.MkdirAll(s.program, 0o755); err != nil {
		return fmt.Errorf("Program klasörü oluşturulamadı. (%w)", err)
	}
	s.log("kurulum: sürüm %s, rol %s, güncelleme %t", config.Version, role, update)
	defer func() {
		if err != nil {
			s.log("başarısız: %v", err)
		} else {
			s.log("tamam")
		}
	}()

	// The task would start the program again while its file is replaced.
	if s.taskExists(taskName) {
		if err := s.run("schtasks.exe", "/Change", "/TN", taskName, "/DISABLE"); err != nil {
			return fmt.Errorf("Zamanlanmış görev durdurulamadı. (%w)", err)
		}
		defer func() {
			if err != nil { // the old version goes on
				s.run("schtasks.exe", "/Change", "/TN", taskName, "/ENABLE")
			}
		}()
	}
	if err := s.stopProgram(); err != nil {
		return err
	}
	if !webviewInstalled() {
		if err := s.installWebView(); err != nil {
			return err
		}
	}
	for _, name := range []string{exeName, removerName} {
		if err := s.replace(name); err != nil {
			return fmt.Errorf("%s yazılamadı. Programı kapatıp yeniden deneyin. (%w)", name, err)
		}
	}

	// Also secures the parent. A student's files that were there before the
	// first install may be planted; an update never touches identity and
	// pairing. A teacher's files always belong to a normal user, and an earlier
	// uninstall may have kept them on purpose.
	dir := filepath.Join(s.data, string(role))
	var suspects []string
	if !update && role == config.RoleStudent {
		suspects = []string{filepath.Join(dir, "identity.json"), filepath.Join(dir, "pairing.json")}
	}
	if err := acl.Dir(dir, suspects...); err != nil {
		return err
	}
	if !update {
		if err := config.WriteJSON(s.roleFile(), roleFile{role}); err != nil {
			return fmt.Errorf("Rol kaydedilemedi. (%w)", err)
		}
	}
	if err := acl.File(s.roleFile()); err != nil {
		return err
	}
	s.removeShortcuts()
	if role == config.RoleTeacher {
		err = s.setUpTeacher()
	} else {
		// An update leaves a missing identity missing: this may be the computer
		// a disk image is made from.
		err = s.setUpStudent(!update && !image)
	}
	if err != nil {
		return err
	}
	return s.register()
}

func (s *Setup) setUpTeacher() error {
	if err := acl.SharedDir(filepath.Join(s.data, string(config.RoleTeacher))); err != nil {
		return err
	}
	s.run("netsh.exe", firewallCleanup(s.exe())...) // fails when there is none
	for _, rule := range firewallRules(s.exe(), netguard.UDPPort, netguard.SessionPort, netguard.PairingPort) {
		if err := s.run("netsh.exe", rule...); err != nil {
			return fmt.Errorf("Güvenlik duvarı kuralı eklenemedi. (%w)", err)
		}
	}
	for _, dir := range []string{s.desktop, s.menu} {
		if err := createShortcut(filepath.Join(dir, "Sınıf.lnk"), s.exe(), "", "Sınıf yönetimi"); err != nil {
			return fmt.Errorf("Kısayol oluşturulamadı. (%w)", err)
		}
	}
	// The teacher program leaves an update from GitHub here, as the student
	// program does one from its teacher; the update task installs it and has
	// the program opened again.
	if err := acl.SharedSubDir(filepath.Join(s.data, string(config.RoleTeacher), config.UpdateInboxDir)); err != nil {
		return err
	}
	if err := s.createTask(updateTaskName, updateTaskXML(s.exe())); err != nil {
		return err
	}
	return s.createTask(openTaskName, openTaskXML(s.exe()))
}

// Reopen opens the teacher program again for the people logged on, with their
// own rights, after the update task installed it. Failing only means opening
// it by hand.
func (s *Setup) Reopen() {
	if err := s.run("schtasks.exe", "/Run", "/TN", openTaskName); err != nil {
		s.log("program yeniden açılamadı: %v", err)
	}
}

func (s *Setup) pairShortcut() string { return filepath.Join(s.menu, "Öğretmenle eşleştir.lnk") }

func (s *Setup) setUpStudent(identity bool) error {
	if err := acl.FirstDir(filepath.Join(s.data, string(config.RoleStudent), config.FirstPairingDir)); err != nil {
		return err
	}
	if identity {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		if err := exec.CommandContext(ctx, s.exe(), "--prepare").Run(); err != nil {
			return fmt.Errorf("Bilgisayar kimliği oluşturulamadı. (%w)", err)
		}
	}
	// The student program leaves an update from the teacher here; the update
	// task copies it away before it checks it.
	if err := acl.SharedDir(filepath.Join(s.data, string(config.RoleStudent), config.UpdateInboxDir)); err != nil {
		return err
	}
	if err := createShortcut(s.pairShortcut(), s.exe(), "--pair", "Bu bilgisayarı öğretmen bilgisayarına bağlar"); err != nil {
		return fmt.Errorf("Kısayol oluşturulamadı. (%w)", err)
	}
	if err := s.createTask(updateTaskName, updateTaskXML(s.exe())); err != nil {
		return err
	}
	if err := s.createTask(taskName, taskXML(s.exe())); err != nil {
		return err
	}
	// Its own trigger has started it already; this is for the case it has not.
	// Failing is fine too: the next logon starts it.
	s.run("schtasks.exe", "/Run", "/TN", taskName)
	return nil
}

func (s *Setup) createTask(name string, xml []byte) error {
	file := filepath.Join(s.program, "gorev.xml")
	defer os.Remove(file)
	if err := os.WriteFile(file, xml, 0o600); err != nil {
		return err
	}
	if err := s.run("schtasks.exe", "/Create", "/TN", name, "/XML", file, "/F"); err != nil {
		return fmt.Errorf("Zamanlanmış görev oluşturulamadı. (%w)", err)
	}
	return nil
}

// Open starts the program for the person at the screen. Explorer does it, so
// that the program does not inherit our administrator rights.
func (s *Setup) Open(role config.Role) {
	target := s.exe()
	if role == config.RoleStudent {
		target = s.pairShortcut()
	}
	if err := exec.Command(filepath.Join(s.root, "explorer.exe"), target).Start(); err != nil {
		s.log("program açılamadı: %v", err)
	}
}

// KeepsTeacher reports whether a teacher's identity is on this computer.
func (s *Setup) KeepsTeacher() bool {
	_, err := os.Stat(filepath.Join(s.data, string(config.RoleTeacher), "identity.json"))
	return err == nil
}

// Uninstall removes everything. The teacher's files stay unless purge is set:
// without a backup they cannot be made again.
func (s *Setup) Uninstall(purge bool) error {
	for _, name := range []string{taskName, updateTaskName, openTaskName} {
		if s.taskExists(name) {
			if err := s.run("schtasks.exe", "/Delete", "/TN", name, "/F"); err != nil {
				return fmt.Errorf("Zamanlanmış görev silinemedi. (%w)", err)
			}
		}
	}
	if err := s.stopProgram(); err != nil {
		return err
	}
	s.run("netsh.exe", firewallCleanup(s.exe())...)
	s.removeShortcuts()

	settings, err := removals(s.data, s.KeepsTeacher() && !purge)
	if err != nil {
		return err
	}
	for _, path := range settings {
		if err := os.RemoveAll(path); err != nil {
			return fmt.Errorf("Ayarlar silinemedi. (%w)", err)
		}
	}

	os.Chdir(s.root) // a current directory cannot be deleted
	if err := s.stepAside(); err != nil {
		return err
	}
	if err := os.RemoveAll(s.program); err != nil {
		return fmt.Errorf("Program klasörü silinemedi. (%w)", err)
	}
	if err := registry.DeleteKey(registry.LOCAL_MACHINE, uninstallKey); err != nil && !errors.Is(err, registry.ErrNotExist) {
		return err
	}
	return nil
}

// stepAside moves a running uninstaller out of the folder it deletes. Windows
// removes the file at the next start; the new name keeps that from hitting a
// program installed in between.
func (s *Setup) stepAside() error {
	self, err := os.Executable()
	if err != nil || !strings.EqualFold(self, s.remover()) {
		return err
	}
	to := filepath.Join(s.root, "Temp", fmt.Sprintf("sinif-kaldir-%d.exe", time.Now().UnixNano()))
	if err := os.Rename(self, to); err != nil {
		return fmt.Errorf("Kaldırma programı taşınamadı. (%w)", err)
	}
	p, err := windows.UTF16PtrFromString(to)
	if err != nil {
		return err
	}
	return windows.MoveFileEx(p, nil, windows.MOVEFILE_DELAY_UNTIL_REBOOT)
}

func (s *Setup) removeShortcuts() {
	for _, path := range []string{
		filepath.Join(s.desktop, "Sınıf.lnk"), filepath.Join(s.menu, "Sınıf.lnk"), s.pairShortcut(),
		filepath.Join(s.desktop, "Sinif.lnk"), // of the test setup before stage 5
	} {
		os.Remove(path)
	}
}

// replace writes a payload file beside the old one and swaps them, so there is
// never half a program. A closing program may hold its file for a moment.
func (s *Setup) replace(name string) error {
	next := filepath.Join(s.program, name+".yeni")
	defer os.Remove(next)
	if err := s.extract(name, next); err != nil {
		return err
	}
	var err error
	for end := time.Now().Add(10 * time.Second); time.Now().Before(end); time.Sleep(250 * time.Millisecond) {
		if err = os.Rename(next, filepath.Join(s.program, name)); err == nil {
			return nil
		}
		if stop := s.stopProgram(); stop != nil {
			return stop
		}
	}
	return err
}

func (s *Setup) extract(name, to string) error {
	data, err := fs.ReadFile(s.Payload, name)
	if err != nil {
		return err
	}
	return os.WriteFile(to, data, 0o755)
}

func webviewInstalled() bool {
	for _, base := range []string{`SOFTWARE\WOW6432Node\Microsoft\EdgeUpdate\Clients\`, `SOFTWARE\Microsoft\EdgeUpdate\Clients\`} {
		k, err := registry.OpenKey(registry.LOCAL_MACHINE, base+webviewID, registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		version, _, err := k.GetStringValue("pv")
		k.Close()
		if err == nil && version != "" && version != "0.0.0.0" {
			return true
		}
	}
	return false
}

// installWebView runs Microsoft's offline installer from our own folder, where
// nobody can put files beside it.
func (s *Setup) installWebView() error {
	s.log("WebView2 kuruluyor")
	file := filepath.Join(s.program, webviewName)
	defer os.Remove(file)
	if err := s.extract(webviewName, file); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
	defer cancel()
	err := exec.CommandContext(ctx, file, "/silent", "/install").Run()
	if !webviewInstalled() {
		return fmt.Errorf("WebView2 kurulamadı. (%w)", errors.Join(err, errors.New("kayıt bulunamadı")))
	}
	return nil
}

// register adds the entry in "Installed apps".
func (s *Setup) register() error {
	k, _, err := registry.CreateKey(registry.LOCAL_MACHINE, uninstallKey, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	for name, value := range map[string]string{
		"DisplayName": "Sınıf Yönetimi", "DisplayVersion": config.Version, "DisplayIcon": s.exe(), "InstallLocation": s.program,
		"Publisher": "Sınıf Yönetimi", "UninstallString": `"` + s.remover() + `" /UNINSTALL`, "QuietUninstallString": `"` + s.remover() + `" /UNINSTALL /S`,
	} {
		if err := k.SetStringValue(name, value); err != nil {
			return err
		}
	}
	return errors.Join(k.SetDWordValue("NoModify", 1), k.SetDWordValue("NoRepair", 1))
}

// taskExists looks where Windows keeps its tasks: telling "no such task" from
// other failures of schtasks would need its translated messages.
func (s *Setup) taskExists(name string) bool {
	_, err := os.Stat(filepath.Join(s.system, "Tasks", name))
	return err == nil
}

// run starts a Windows tool by its full path, without a console window.
func (s *Setup) run(tool string, args ...string) error {
	cmd := exec.Command(filepath.Join(s.system, tool), args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NO_WINDOW}
	out, err := cmd.CombinedOutput()
	if err != nil {
		s.log("%s %s: %v: %s", tool, strings.Join(args, " "), err, strings.Join(strings.Fields(fromConsole(out)), " "))
	}
	return err
}

// fromConsole decodes what command line tools print.
func fromConsole(b []byte) string {
	if len(b) == 0 {
		return ""
	}
	const oem = 1 // CP_OEMCP
	u := make([]uint16, len(b))
	n, err := windows.MultiByteToWideChar(oem, 0, &b[0], int32(len(b)), &u[0], int32(len(u)))
	if err != nil {
		return ""
	}
	return windows.UTF16ToString(u[:n])
}

// log helps with silent installs. It is missing while there is no folder yet.
func (s *Setup) log(format string, args ...any) {
	f, err := os.OpenFile(filepath.Join(s.program, logName), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	fmt.Fprintf(f, "%s "+format+"\r\n", append([]any{time.Now().Format(time.DateTime)}, args...)...)
}
