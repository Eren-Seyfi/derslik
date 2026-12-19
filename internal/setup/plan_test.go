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
	} {
		if got, err := ParseArgs(strings.Fields(c.in)); err != nil || got != c.want {
			t.Errorf("%q: %+v, %v", c.in, got, err)
		}
	}
	for _, bad := range []string{"/ROLE", "/ROLE=admin", "/X", "/IMAGE", "/IMAGE /ROLE=teacher", "/PURGE", "/UNINSTALL /ROLE=student", "student"} {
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

func TestTaskXML(t *testing.T) {
	raw := taskXML(`C:\Program Files\A & B\sinif.exe`)
	if raw[0] != 0xFF || raw[1] != 0xFE || len(raw)%2 != 0 {
		t.Fatal("not UTF-16")
	}
	var units []uint16
	for i := 2; i < len(raw); i += 2 {
		units = append(units, binary.LittleEndian.Uint16(raw[i:]))
	}
	text := string(utf16.Decode(units))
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
	if err := xml.Unmarshal([]byte(strings.Replace(text, "UTF-16", "UTF-8", 1)), &task); err != nil {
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

// Keeping the teacher keeps the vault and the device list, never the copies
// that open the identity without the password.
func TestRemovals(t *testing.T) {
	data := t.TempDir()
	teacher := filepath.Join(data, "teacher")
	if err := os.MkdirAll(teacher, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"identity.json", "devices.json", config.RememberedFile("S-1-5-21-1-2-3-1001"),
		config.RememberedFile("S-1-5-21-1-2-3-1002"), "remembered.json"} {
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
	for _, name := range []string{"remembered.json", config.RememberedFile("S-1-5-21-1-2-3-1001"), config.RememberedFile("S-1-5-21-1-2-3-1002")} {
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
