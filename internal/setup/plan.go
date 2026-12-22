// Package setup installs, updates and removes the program on Windows.
// Decisions are here; setup_windows.go carries them out.
package setup

import (
	"encoding/binary"
	"encoding/xml"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf16"

	"derslik/internal/config"
)

// Args is the command line of SinifKurulum.exe.
type Args struct {
	Silent bool        // /S
	Role   config.Role // /ROLE=student or /ROLE=teacher
	Image  bool        // /IMAGE: for a disk image, so without an identity
	Remove bool        // /UNINSTALL
	Purge  bool        // /PURGE: also delete the teacher's identity and devices
	Result string      // /RESULT=<path>: write how it went there; the update task asks for it
	Reopen bool        // /AC: open the teacher program again afterwards; the update task asks for it
}

func ParseArgs(args []string) (Args, error) {
	var a Args
	// Known before anything can be wrong: a silent install must not show errors.
	a.Silent = slices.ContainsFunc(args, func(s string) bool { return strings.EqualFold(s, "/S") })
	for _, arg := range args {
		name, value, _ := strings.Cut(arg, "=")
		switch strings.ToUpper(name) {
		case "/S":
		case "/ROLE":
			a.Role = config.Role(strings.ToLower(value))
			if !a.Role.Valid() {
				return a, errors.New("/ROLE=student veya /ROLE=teacher yazın.")
			}
		case "/IMAGE":
			a.Image = true
		case "/UNINSTALL":
			a.Remove = true
		case "/PURGE":
			a.Purge = true
		case "/AC":
			a.Reopen = true
		case "/RESULT":
			if !windowsAbs(value) {
				return a, errors.New("/RESULT tam bir dosya yolu ister.")
			}
			a.Result = value
		default:
			return a, fmt.Errorf("Bilinmeyen seçenek: %s", arg)
		}
	}
	switch {
	case a.Remove && (a.Role != "" || a.Image):
		return a, errors.New("/UNINSTALL, /ROLE ve /IMAGE ile birlikte kullanılamaz.")
	case a.Purge && !a.Remove:
		return a, errors.New("/PURGE yalnızca /UNINSTALL ile kullanılır.")
	case a.Image && a.Role != config.RoleStudent:
		return a, errors.New("/IMAGE yalnızca /ROLE=student ile kullanılır.")
	case a.Result != "" && (!a.Silent || a.Remove):
		return a, errors.New("/RESULT yalnızca sessiz kurulumda kullanılır.")
	case a.Reopen && (!a.Silent || a.Remove):
		return a, errors.New("/AC yalnızca sessiz kurulumda kullanılır.")
	}
	return a, nil
}

// windowsAbs reports whether p is a full path such as C:\x.json.
func windowsAbs(p string) bool {
	return len(p) > 3 && (p[0]|0x20 >= 'a' && p[0]|0x20 <= 'z') && p[1] == ':' && p[2] == '\\'
}

// Installed is what is on this computer already. The zero value means nothing.
type Installed struct {
	Role    config.Role
	Version string // may be empty
}

// ErrRole is returned when an update would change the role.
var ErrRole = errors.New("rol değiştirilemez")

// Check refuses what an installed copy does not allow.
func (a Args) Check(now Installed) error {
	switch {
	case a.Remove || now.Role == "":
		return nil
	case a.Role != "" && a.Role != now.Role:
		return fmt.Errorf("Bu bilgisayar %s olarak kurulu. Rolü değiştirmek için önce programı kaldırın. (%w)", RoleName(now.Role), ErrRole)
	case a.Image:
		return errors.New("/IMAGE yalnızca ilk kurulumda kullanılır. Önce programı kaldırın.")
	}
	return nil
}

func RoleName(r config.Role) string {
	if r == config.RoleTeacher {
		return "öğretmen bilgisayarı"
	}
	return "öğrenci bilgisayarı"
}

// taskSDDL lets users see and start the task, and only administrators change it.
const taskSDDL = "O:BAG:SYD:P(A;;FA;;;SY)(A;;FA;;;BA)(A;;FRFX;;;BU)"

// taskXML describes the student's scheduled task: for every user, from logon
// on, checked each minute, never twice, without a time limit, on battery too.
// The second trigger starts it for whoever is logged on during setup.
func taskXML(exe string) []byte {
	var path strings.Builder
	xml.EscapeText(&path, []byte(exe))
	text := `<?xml version="1.0" encoding="UTF-16"?>
<Task version="1.2" xmlns="http://schemas.microsoft.com/windows/2004/02/mit/task">
  <RegistrationInfo>
    <Description>Sınıf yönetiminin öğrenci programını açık tutar.</Description>
    <SecurityDescriptor>` + taskSDDL + `</SecurityDescriptor>
  </RegistrationInfo>
  <Triggers>
    <LogonTrigger>
      <Repetition>
        <Interval>PT1M</Interval>
        <StopAtDurationEnd>false</StopAtDurationEnd>
      </Repetition>
      <Enabled>true</Enabled>
    </LogonTrigger>
    <RegistrationTrigger>
      <Enabled>true</Enabled>
    </RegistrationTrigger>
  </Triggers>
  <Principals>
    <Principal id="Users">
      <GroupId>S-1-5-32-545</GroupId>
      <RunLevel>LeastPrivilege</RunLevel>
    </Principal>
  </Principals>
  <Settings>
    <MultipleInstancesPolicy>IgnoreNew</MultipleInstancesPolicy>
    <DisallowStartIfOnBatteries>false</DisallowStartIfOnBatteries>
    <StopIfGoingOnBatteries>false</StopIfGoingOnBatteries>
    <AllowHardTerminate>true</AllowHardTerminate>
    <StartWhenAvailable>false</StartWhenAvailable>
    <RunOnlyIfNetworkAvailable>false</RunOnlyIfNetworkAvailable>
    <IdleSettings>
      <StopOnIdleEnd>false</StopOnIdleEnd>
      <RestartOnIdle>false</RestartOnIdle>
    </IdleSettings>
    <AllowStartOnDemand>true</AllowStartOnDemand>
    <Enabled>true</Enabled>
    <Hidden>false</Hidden>
    <RunOnlyIfIdle>false</RunOnlyIfIdle>
    <WakeToRun>false</WakeToRun>
    <ExecutionTimeLimit>PT0S</ExecutionTimeLimit>
    <Priority>5</Priority>
  </Settings>
  <Actions Context="Users">
    <Exec>
      <Command>` + path.String() + `</Command>
      <Arguments>--background</Arguments>
    </Exec>
  </Actions>
</Task>
`
	return taskFile(text)
}

// taskFile is UTF-16 with a byte order mark, as schtasks writes it.
func taskFile(text string) []byte {
	out := []byte{0xFF, 0xFE}
	for _, u := range utf16.Encode([]rune(strings.ReplaceAll(text, "\n", "\r\n"))) {
		out = binary.LittleEndian.AppendUint16(out, u)
	}
	return out
}

// UpdateWorkDir, below the data folder, is where the update task checks and
// runs an update. Only administrators may write it.
const UpdateWorkDir = "guncelleme"

// updateTaskName runs updateTaskXML.
const updateTaskName = "SinifGuncelle"

// openTaskName runs openTaskXML.
const openTaskName = "SinifAc"

// openTaskXML describes the task that opens the teacher program: at every
// logon, and again after the update task installed a new version, when setup
// starts it. It runs for the people logged on, with their own rights, so that
// no window opens as SYSTEM. Unlike the student's task it does not repeat: a
// teacher who closes the program keeps it closed.
func openTaskXML(exe string) []byte {
	var path strings.Builder
	xml.EscapeText(&path, []byte(exe))
	return taskFile(`<?xml version="1.0" encoding="UTF-16"?>
<Task version="1.2" xmlns="http://schemas.microsoft.com/windows/2004/02/mit/task">
  <RegistrationInfo>
    <Description>Sınıf yönetiminin öğretmen programını oturum açılınca ve güncellemeden sonra açar.</Description>
    <SecurityDescriptor>` + taskSDDL + `</SecurityDescriptor>
  </RegistrationInfo>
  <Triggers>
    <LogonTrigger>
      <Enabled>true</Enabled>
    </LogonTrigger>
  </Triggers>
  <Principals>
    <Principal id="Users">
      <GroupId>S-1-5-32-545</GroupId>
      <RunLevel>LeastPrivilege</RunLevel>
    </Principal>
  </Principals>
  <Settings>
    <MultipleInstancesPolicy>IgnoreNew</MultipleInstancesPolicy>
    <DisallowStartIfOnBatteries>false</DisallowStartIfOnBatteries>
    <StopIfGoingOnBatteries>false</StopIfGoingOnBatteries>
    <AllowHardTerminate>true</AllowHardTerminate>
    <StartWhenAvailable>false</StartWhenAvailable>
    <RunOnlyIfNetworkAvailable>false</RunOnlyIfNetworkAvailable>
    <IdleSettings>
      <StopOnIdleEnd>false</StopOnIdleEnd>
      <RestartOnIdle>false</RestartOnIdle>
    </IdleSettings>
    <AllowStartOnDemand>true</AllowStartOnDemand>
    <Enabled>true</Enabled>
    <Hidden>false</Hidden>
    <RunOnlyIfIdle>false</RunOnlyIfIdle>
    <WakeToRun>false</WakeToRun>
    <ExecutionTimeLimit>PT0S</ExecutionTimeLimit>
    <Priority>5</Priority>
  </Settings>
  <Actions Context="Users">
    <Exec>
      <Command>` + path.String() + `</Command>
    </Exec>
  </Actions>
</Task>
`)
}

// updateTaskXML describes the task that installs an update the student
// program took from its teacher, or the teacher program from GitHub. It runs as SYSTEM, at start-up and every 15
// minutes in case nobody started it, and when the student program asks. It
// does nothing without a staged update.
func updateTaskXML(exe string) []byte {
	var path strings.Builder
	xml.EscapeText(&path, []byte(exe))
	return taskFile(`<?xml version="1.0" encoding="UTF-16"?>
<Task version="1.2" xmlns="http://schemas.microsoft.com/windows/2004/02/mit/task">
  <RegistrationInfo>
    <Description>Sınıf yönetiminin öğretmenden gelen, imzası doğrulanmış güncellemesini kurar.</Description>
    <SecurityDescriptor>` + taskSDDL + `</SecurityDescriptor>
  </RegistrationInfo>
  <Triggers>
    <BootTrigger>
      <Enabled>true</Enabled>
    </BootTrigger>
    <TimeTrigger>
      <StartBoundary>2026-01-01T00:00:00</StartBoundary>
      <Repetition>
        <Interval>PT15M</Interval>
        <StopAtDurationEnd>false</StopAtDurationEnd>
      </Repetition>
      <Enabled>true</Enabled>
    </TimeTrigger>
  </Triggers>
  <Principals>
    <Principal id="System">
      <UserId>S-1-5-18</UserId>
      <RunLevel>HighestAvailable</RunLevel>
    </Principal>
  </Principals>
  <Settings>
    <MultipleInstancesPolicy>IgnoreNew</MultipleInstancesPolicy>
    <DisallowStartIfOnBatteries>false</DisallowStartIfOnBatteries>
    <StopIfGoingOnBatteries>false</StopIfGoingOnBatteries>
    <AllowHardTerminate>true</AllowHardTerminate>
    <StartWhenAvailable>true</StartWhenAvailable>
    <RunOnlyIfNetworkAvailable>false</RunOnlyIfNetworkAvailable>
    <IdleSettings>
      <StopOnIdleEnd>false</StopOnIdleEnd>
      <RestartOnIdle>false</RestartOnIdle>
    </IdleSettings>
    <AllowStartOnDemand>true</AllowStartOnDemand>
    <Enabled>true</Enabled>
    <Hidden>false</Hidden>
    <RunOnlyIfIdle>false</RunOnlyIfIdle>
    <WakeToRun>false</WakeToRun>
    <ExecutionTimeLimit>PT10M</ExecutionTimeLimit>
    <Priority>7</Priority>
  </Settings>
  <Actions Context="System">
    <Exec>
      <Command>` + path.String() + `</Command>
      <Arguments>--apply-update</Arguments>
    </Exec>
  </Actions>
</Task>
`)
}

// firewallRules are netsh argument lists: only this program, only these ports,
// only computers of the same subnet.
func firewallRules(exe string, udp, session, pairing int) [][]string {
	rule := func(name, protocol, ports string) []string {
		return []string{"advfirewall", "firewall", "add", "rule", "name=" + name, "dir=in", "action=allow", "enable=yes", "profile=any",
			"program=" + exe, "protocol=" + protocol, "localport=" + ports, "remoteip=localsubnet"}
	}
	return [][]string{
		rule("Sinif keşif", "UDP", fmt.Sprint(udp)),
		rule("Sinif bağlantı", "TCP", fmt.Sprintf("%d,%d", session, pairing)),
	}
}

// firewallCleanup removes every rule for the program. That includes the
// blocking ones Windows adds when somebody cancels its firewall question;
// those would win over ours.
func firewallCleanup(exe string) []string {
	return []string{"advfirewall", "firewall", "delete", "rule", "name=all", "program=" + exe}
}

// removals is what Uninstall deletes from the data folder. A teacher's files
// stay when keepTeacher is set, as they cannot be made again without a backup;
// what opens them without the password does not: the generation that the
// remembered copies are bound to, and the copies of older versions.
func removals(data string, keepTeacher bool) ([]string, error) {
	if !keepTeacher {
		return []string{data}, nil
	}
	teacher := filepath.Join(data, string(config.RoleTeacher))
	legacy, err := filepath.Glob(filepath.Join(teacher, config.LegacyRemembered))
	if err != nil {
		return nil, err
	}
	return append([]string{filepath.Join(data, "role.json"), filepath.Join(data, string(config.RoleStudent)), filepath.Join(data, UpdateWorkDir),
		filepath.Join(data, config.UpdateResult), filepath.Join(teacher, config.UpdateInboxDir),
		filepath.Join(teacher, config.RememberGeneration)}, legacy...), nil
}
