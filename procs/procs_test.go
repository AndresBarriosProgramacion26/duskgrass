package procs

import (
	"testing"
	"time"
)

var me = Me{PID: 10, Session: 1, WinDir: `C:\Windows`}

func title(p string) string {
	return map[string]string{`C:\Apps\ed.exe`: "Example Editor", `C:\Apps\ed2.exe`: "Example Editor Two"}[p]
}

func some() []Proc {
	return []Proc{
		{PID: 10, Name: "Duskgrass.exe", Path: `C:\Duskgrass\Duskgrass.exe`, Session: 1, Start: 5, Mem: 10},
		{PID: 11, Parent: 10, Name: "msedgewebview2.exe", Path: `C:\Edge\msedgewebview2.exe`, Session: 1, Start: 6, Mem: 100},
		{PID: 12, Parent: 11, Name: "msedgewebview2.exe", Path: `C:\Edge\msedgewebview2.exe`, Session: 1, Start: 7, Mem: 100},
		{PID: 20, Parent: 10, Name: "ed.exe", Path: `C:\Apps\ed.exe`, Session: 1, Start: 8, Mem: 50, Windows: 1, CPU: 1e7},
		{PID: 21, Parent: 20, Name: "ed.exe", Path: `C:\Apps\ED.exe`, Session: 1, Start: 9, Mem: 50, CPU: 1e7, Stuck: true},
		{PID: 22, Parent: 20, Name: "msedgewebview2.exe", Path: `C:\Edge\msedgewebview2.exe`, Session: 1, Start: 3, Mem: 7}, // began before its parent: the number was used again
		{PID: 30, Name: "explorer.exe", Path: `C:\Windows\explorer.exe`, Session: 1, Windows: 2},
		{PID: 31, Name: "notepad.exe", Path: `C:\Windows\notepad.exe`, Session: 1, Windows: 1},
		{PID: 32, Name: "svchost.exe", Path: `C:\Windows\System32\svchost.exe`},
		{PID: 33, Name: "Registry"},
		{PID: 40, Name: "BEService_x64.exe", Path: `C:\Games\BEService_x64.exe`, Session: 1},
		{PID: 41, Name: "driver.exe", Path: `C:\Drv\driver.exe`},
		{PID: 42, Name: "ed2.exe", Path: `C:\Apps\ed2.exe`, Session: 1},
		{PID: 43, Name: "tool.exe", Path: `C:\WindowsTools\tool.exe`, Session: 1},
	}
}

func TestGroup(t *testing.T) {
	now := some()
	before := some()
	before[3].CPU, before[4].CPU = 0, 0
	before[4].Start = 1 // another process that had this number
	l := Group(now, before, time.Second, 4, me, title)
	is := func(name, kind, keep string) *Program {
		t.Helper()
		p, err := Find(l, name)
		if err != nil {
			t.Fatal(name, err)
		}
		if p.Kind != kind || p.Keep != keep {
			t.Errorf("%s: %s %q", name, p.Kind, p.Keep)
		}
		return p
	}
	if f := is("Duskgrass", "background", "This is Duskgrass itself"); len(f.Procs) != 3 || f.Mem != 210 {
		t.Error("the web view belongs to Duskgrass", f)
	}
	if e := is("Example Editor", "window", ""); len(e.Procs) != 2 || e.CPU != 25 || !e.Stuck || e.Mem != 100 {
		t.Errorf("%+v", e)
	}
	is("msedgewebview2", "background", "")
	is("explorer", "windows", "Windows needs it")
	is("notepad", "window", "")
	is("svchost", "windows", "Windows needs it")
	is("Registry", "windows", "Windows needs it")
	is("BEService_x64.exe", "background", "It guards a game against cheating")
	is("driver", "background", "It runs for the whole PC, not for you")
	is("tool", "background", "")
}

func TestFind(t *testing.T) {
	l := Group(some(), nil, 0, 4, me, title)
	for want, err := range map[string]error{"": ErrGone, "ed": nil, "xample": ErrMany, "two": nil, "#0": ErrGone, "zz": ErrGone, "regis": ErrGone} {
		if _, e := Find(l, want); e != err {
			t.Errorf("%q: %v", want, e)
		}
	}
	if p, _ := Find(l, l[2].ID); p != &l[2] {
		t.Error("by number")
	}
}

func TestProgramOf(t *testing.T) {
	for c, want := range map[string]string{`"C:\A b\x.exe" --key=secret`: `C:\A b\x.exe`, `C:\A b\x.EXE /s`: `C:\A b\x.EXE`, `C:\x.exe`: `C:\x.exe`, `C:\x.exefoo`: "", `cmd thing`: "", ``: "", `"C:\x`: `C:\x`} {
		if g := ProgramOf(c); g != want {
			t.Errorf("%q: %q", c, g)
		}
	}
}
