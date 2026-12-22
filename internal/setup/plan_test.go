package setup

import (
	"encoding/binary"
	"encoding/xml"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"unicode/utf16"

	"derslik/internal/config"
)

func TestParseArgs(t *testing.T) {
	for _, c := range []struct {
		in   string
		want Args
	}{
		{"", Args{}},
		{"/S /ROLE=student", Args{Silent: true, Role: config.RoleStudent}},
		{"/s /role=Teacher", Args{Silent: true, Role: config.RoleTeacher}},
		{"/S /ROLE=student /IMAGE", Args{Silent: true, Role: config.RoleStudent, Image: true}},
		{"/UNINSTALL /S /PURGE", Args{Silent: true, Remove: true, Purge: true}},
		{`/S /RESULT=C:\x y\son.json`, Args{Silent: true, Result: `C:\x y\son.json`}},
	} {
		in := strings.Fields(c.in)
		if strings.Contains(c.in, "RESULT") {
			in = []string{"/S", strings.TrimPrefix(c.in, "/S ")}
		}
		if got, err := ParseArgs(in); err != nil || got != c.want {
			t.Errorf("%q: %+v, %v", c.in, got, err)
		}
	}
	for _, bad := range []string{"/ROLE", "/ROLE=admin", "/X", "/IMAGE", "/IMAGE /ROLE=teacher", "/PURGE", "/UNINSTALL /ROLE=student", "student", "/RESULT=C:\\x.json", "/S /RESULT=", "/S /RESULT=x.json", "/S /UNINSTALL /RESULT=C:\\x.json"} {
		if _, err := ParseArgs(strings.Fields(bad)); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}

func TestSilentErrorsStaySilent(t *testing.T) {
	if a, err := ParseArgs([]string{"/X", "/s"}); err == nil || !a.Silent {
		t.Fatalf("%+v, %v", a, err)
	}
}

func TestUpdateKeepsRole(t *testing.T) {
	student := Installed{Role: config.RoleStudent}
	for _, ok := range []Args{{}, {Silent: true}, {Role: config.RoleStudent}, {Remove: true}} {
		if err := ok.Check(student); err != nil {
			t.Errorf("%+v: %v", ok, err)
		}
	}
	if err := (Args{Role: config.RoleTeacher}).Check(student); !errors.Is(err, ErrRole) {
		t.Errorf("role changed: %v", err)
	}
	if (Args{Role: config.RoleStudent, Image: true}).Check(student) == nil {
		t.Error("identity would stay in the image")
	}
	if err := (Args{Role: config.RoleTeacher}).Check(Installed{}); err != nil {
		t.Error(err)
	}
}

func decodeTask(t *testing.T, raw []byte) string {
	t.Helper()
	if raw[0] != 0xFF || raw[1] != 0xFE || len(raw)%2 != 0 {
		t.Fatal("not UTF-16")
	}
	var units []uint16
	for i := 2; i < len(raw); i += 2 {
		units = append(units, binary.LittleEndian.Uint16(raw[i:]))
	}
	return strings.Replace(string(utf16.Decode(units)), "UTF-16", "UTF-8", 1)
}

func TestTaskXML(t *testing.T) {
	text := decodeTask(t, taskXML(`C:\Program Files\A & B\sinif.exe`))
	var task struct {
		Triggers struct {
			Logon struct {
				Repetition struct {
					Interval string
					Duration *string
				}
				UserId *string
			} `xml:"LogonTrigger"`
		}
		Principals struct {
			Principal struct{ GroupId, RunLevel string }
		}
		Settings struct {
			MultipleInstancesPolicy, ExecutionTimeLimit        string
			DisallowStartIfOnBatteries, StopIfGoingOnBatteries bool
		}
		Actions struct {
			Exec struct{ Command, Arguments string }
		}
	}
	if err := xml.Unmarshal([]byte(text), &task); err != nil {
		t.Fatal(err)
	}
	r, s, p, e := task.Triggers.Logon, task.Settings, task.Principals.Principal, task.Actions.Exec
	if r.Repetition.Interval != "PT1M" || r.Repetition.Duration != nil || r.UserId != nil ||
		s.MultipleInstancesPolicy != "IgnoreNew" || s.ExecutionTimeLimit != "PT0S" || s.DisallowStartIfOnBatteries || s.StopIfGoingOnBatteries ||
		p.GroupId != "S-1-5-32-545" || p.RunLevel != "LeastPrivilege" ||
		e.Command != `C:\Program Files\A & B\sinif.exe` || e.Arguments != "--background" {
		t.Fatalf("%+v", task)
	}
}

// The update task runs as SYSTEM: at start-up, every 15 minutes, and when the
// student program asks. Users may start it, not change it.
func TestUpdateTaskXML(t *testing.T) {
	text := decodeTask(t, updateTaskXML(`C:\Program Files\Sinif\sinif.exe`))
	var task struct {
		RegistrationInfo struct{ SecurityDescriptor string }
		Triggers         struct {
			Boot *struct{} `xml:"BootTrigger"`
			Time struct {
				Repetition struct{ Interval string }
			} `xml:"TimeTrigger"`
		}
		Principals struct {
			Principal struct{ UserId, RunLevel string }
		}
		Settings struct{ MultipleInstancesPolicy, ExecutionTimeLimit string }
		Actions  struct {
			Exec struct{ Command, Arguments string }
		}
	}
	if err := xml.Unmarshal([]byte(text), &task); err != nil {
		t.Fatal(err)
	}
	p, e := task.Principals.Principal, task.Actions.Exec
	if task.RegistrationInfo.SecurityDescriptor != taskSDDL || task.Triggers.Boot == nil || task.Triggers.Time.Repetition.Interval != "PT15M" ||
		p.UserId != "S-1-5-18" || p.RunLevel != "HighestAvailable" || task.Settings.MultipleInstancesPolicy != "IgnoreNew" ||
		task.Settings.ExecutionTimeLimit != "PT10M" || e.Command != `C:\Program Files\Sinif\sinif.exe` || e.Arguments != "--apply-update" {
		t.Fatalf("%+v", task)
	}
}

func TestFirewallStaysLocal(t *testing.T) {
	rules := firewallRules(`C:\x\sinif.exe`, 1, 2, 3)
	if len(rules) != 2 {
		t.Fatal(rules)
	}
	for _, r := range rules {
		if !slices.Contains(r, "remoteip=localsubnet") || !slices.Contains(r, `program=C:\x\sinif.exe`) || !slices.Contains(r, "dir=in") {
			t.Errorf("%q", r)
		}
	}
}

// Keeping the teacher keeps the vault and the device list, never what opens the
// identity without the password.
func TestRemovals(t *testing.T) {
	data := t.TempDir()
	teacher := filepath.Join(data, "teacher")
	if err := os.MkdirAll(teacher, 0o700); err != nil {
		t.Fatal(err)
	}
	gone := []string{config.RememberGeneration, "remembered.json", "remembered-S-1-5-21-1-2-3-1001.json"}
	for _, name := range append([]string{"identity.json", "devices.json"}, gone...) {
		if err := config.WriteJSON(filepath.Join(teacher, name), struct{}{}); err != nil {
			t.Fatal(err)
		}
	}
	all, err := removals(data, false)
	if err != nil || !slices.Equal(all, []string{data}) {
		t.Fatalf("purge: %v %v", all, err)
	}
	kept, err := removals(data, true)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(kept, filepath.Join(data, UpdateWorkDir)) {
		t.Errorf("the update folder stays: %v", kept)
	}
	for _, name := range gone {
		if !slices.Contains(kept, filepath.Join(teacher, name)) {
			t.Errorf("%s stays: %v", name, kept)
		}
	}
	for _, p := range kept {
		if p == data || p == teacher || strings.HasSuffix(p, "identity.json") || strings.HasSuffix(p, "devices.json") {
			t.Errorf("removes %s", p)
		}
	}
}

func TestParseArgsReopen(t *testing.T) {
	if got, err := ParseArgs([]string{"/S", "/AC"}); err != nil || !got.Reopen || !got.Silent {
		t.Fatalf("%+v %v", got, err)
	}
	for _, bad := range []string{"/AC", "/S /UNINSTALL /AC"} {
		if _, err := ParseArgs(strings.Fields(bad)); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}

// The task that opens the teacher program: at every logon, and when setup asks
// after an update. For the person logged on, with their own rights. Closing the
// program keeps it closed, and registering the task starts nothing.
func TestOpenTaskXML(t *testing.T) {
	text := decodeTask(t, openTaskXML(`C:\Program Files\A & B\sinif.exe`))
	var task struct {
		RegistrationInfo struct{ SecurityDescriptor string }
		Triggers         struct {
			LogonTrigger *struct {
				Enabled    string
				UserId     string
				Repetition *struct{}
			}
			RegistrationTrigger *struct{}
		}
		Principals struct {
			Principal struct{ GroupId, RunLevel string }
		}
		Actions struct {
			Exec struct{ Command, Arguments string }
		}
	}
	if err := xml.Unmarshal([]byte(text), &task); err != nil {
		t.Fatal(err)
	}
	logon := task.Triggers.LogonTrigger
	if logon == nil || logon.Enabled != "true" || logon.UserId != "" || logon.Repetition != nil || task.Triggers.RegistrationTrigger != nil {
		t.Fatalf("triggers: %s", text)
	}
	p, e := task.Principals.Principal, task.Actions.Exec
	if task.RegistrationInfo.SecurityDescriptor != taskSDDL || p.GroupId != "S-1-5-32-545" || p.RunLevel != "LeastPrivilege" ||
		e.Command != `C:\Program Files\A & B\sinif.exe` || e.Arguments != "" || strings.Contains(text, "--background") {
		t.Fatalf("%+v", task)
	}
}

func TestRemovalsKeepTeacherUpdate(t *testing.T) {
	data := t.TempDir()
	kept, err := removals(data, true)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{filepath.Join(data, "teacher", config.UpdateInboxDir), filepath.Join(data, config.UpdateResult)} {
		if !slices.Contains(kept, p) {
			t.Errorf("%s stays: %v", p, kept)
		}
	}
}
