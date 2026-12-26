//go:build windows

package main

import (
	"encoding/binary"
	"errors"
	"fmt"
	"hash/fnv"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unsafe"

	"field/procs"
	"field/yes"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

/* What starts together with Windows. Switching one off changes only Windows' own note about it, the same one that
   Task Manager and Settings change, so it can be switched on again and nothing of the program is touched. */

// Start is one program that wants to start with Windows.
type Start struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	On    bool   `json:"on"`
	All   bool   `json:"all"`            // for everyone on this PC, so Windows asks for permission before a change
	Keep  string `json:"keep,omitempty"` // why it can't be switched from here

	root  registry.Key
	key   string // where Windows keeps the switch
	value string
	store bool // a Store app, whose switch is a number
}

const (
	current  = `Software\Microsoft\Windows\CurrentVersion\`
	approved = current + `Explorer\StartupApproved\`
	storeApp = `Software\Classes\Local Settings\Software\Microsoft\Windows\CurrentVersion\AppModel\SystemAppData`
)

func starts() []Start {
	l := []Start{}
	add := func(s Start, exe string) {
		h := fnv.New64a()
		fmt.Fprintf(h, "%x|%s|%s", s.root, s.key, s.value)
		s.ID = fmt.Sprintf("#%x", h.Sum64())
		if exe != "" {
			exe, _ = registry.ExpandString(exe)
			if t := describe(exe); t != "" && len([]rune(t)) <= 44 {
				s.Title = t
			}
			if under(exe, filepath.Dir(here())) {
				s.Keep = "Part of Duskgrass. Its own settings switch it"
			}
		}
		if strings.Contains(strings.ToLower(s.value), "securityhealth") {
			s.Keep = "Windows' security shows its warnings with it"
		}
		l = append(l, s)
	}
	for _, d := range []struct {
		root registry.Key
		key  string
		note string
	}{{registry.CURRENT_USER, current + "Run", "Run"}, {registry.LOCAL_MACHINE, current + "Run", "Run"}, {registry.LOCAL_MACHINE, `Software\WOW6432Node\Microsoft\Windows\CurrentVersion\Run`, "Run32"}} {
		k, err := registry.OpenKey(d.root, d.key, registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		names, _ := k.ReadValueNames(-1)
		for _, n := range names {
			if c, _, err := k.GetStringValue(n); err == nil && n != "" && c != "" {
				add(Start{Title: n, On: isOn(d.root, d.note, n), All: d.root == registry.LOCAL_MACHINE, root: d.root, key: approved + d.note, value: n}, procs.ProgramOf(c))
			}
		}
		k.Close()
	}
	for _, d := range []struct {
		root registry.Key
		dir  string
	}{{registry.CURRENT_USER, os.Getenv("APPDATA")}, {registry.LOCAL_MACHINE, os.Getenv("ProgramData")}} {
		files, _ := os.ReadDir(filepath.Join(d.dir, `Microsoft\Windows\Start Menu\Programs\Startup`))
		for _, f := range files {
			if n := f.Name(); !strings.EqualFold(n, "desktop.ini") {
				add(Start{Title: strings.TrimSuffix(n, filepath.Ext(n)), On: isOn(d.root, "StartupFolder", n), All: d.root == registry.LOCAL_MACHINE, root: d.root, key: approved + "StartupFolder", value: n}, "")
			}
		}
	}
	for _, s := range storeStarts() {
		add(s, "")
	}
	slices.SortStableFunc(l, func(a, b Start) int { return strings.Compare(strings.ToLower(a.Title), strings.ToLower(b.Title)) })
	return l
}

func under(path, dir string) bool {
	return strings.HasPrefix(strings.ToLower(filepath.Clean(path)), strings.ToLower(filepath.Clean(dir))+`\`)
}

// isOn reads Windows' note: no note means on, and an odd first number means off.
func isOn(root registry.Key, note, name string) bool {
	k, err := registry.OpenKey(root, approved+note, registry.QUERY_VALUE)
	if err != nil {
		return true
	}
	defer k.Close()
	b, _, err := k.GetBinaryValue(name)
	return err != nil || len(b) == 0 || b[0]&1 == 0
}

func storeStarts() (l []Start) {
	apps := map[string]string{} // the family of a Store app, and its name
	for _, a := range installedApps() {
		if family, _, ok := strings.Cut(a.id, "!"); ok && apps[strings.ToLower(family)] == "" {
			apps[strings.ToLower(family)] = a.name
		}
	}
	all, err := registry.OpenKey(registry.CURRENT_USER, storeApp, registry.ENUMERATE_SUB_KEYS)
	if err != nil {
		return nil
	}
	defer all.Close()
	families, _ := all.ReadSubKeyNames(-1)
	for _, f := range families {
		title := apps[strings.ToLower(f)]
		if title == "" { // not something a person opens
			continue
		}
		k, err := registry.OpenKey(all, f, registry.ENUMERATE_SUB_KEYS)
		if err != nil {
			continue
		}
		tasks, _ := k.ReadSubKeyNames(-1)
		k.Close()
		for _, t := range tasks {
			key := storeApp + `\` + f + `\` + t
			v, err := registry.OpenKey(registry.CURRENT_USER, key, registry.QUERY_VALUE)
			if err != nil {
				continue
			}
			state, _, err := v.GetIntegerValue("State")
			v.Close()
			if err != nil || state > 4 {
				continue
			}
			s := Start{Title: title, On: state == 2 || state == 4, root: registry.CURRENT_USER, key: key, value: "State", store: true}
			if state > 2 {
				s.Keep = "A rule on this PC decides it"
			}
			l = append(l, s)
		}
	}
	return l
}

func findStart(name string) (*Start, error) {
	l, one := starts(), -1
	for i := range l {
		if l[i].ID == name || strings.EqualFold(l[i].Title, name) {
			return &l[i], nil
		}
		if len(name) > 2 && name[0] != '#' && strings.Contains(strings.ToLower(l[i].Title), strings.ToLower(name)) {
			if one >= 0 {
				return nil, errors.New("More than one of them has that in its name")
			}
			one = i
		}
	}
	if one < 0 {
		return nil, errors.New("Nothing with that name starts with Windows")
	}
	return &l[one], nil
}

// set switches it, and writes down how it was for the page of changes.
func (s *Start) set(on bool) error {
	was := s.On
	if err := s.take(on); err != nil {
		return err
	}
	if was != on {
		noteStart(s, was, on)
	}
	return nil
}

// take switches it and reads back whether Windows took it.
func (s *Start) take(on bool) error {
	if s.Keep != "" {
		return errors.New(s.Title + " stays as it is. " + s.Keep)
	}
	if s.On == on {
		return nil
	}
	if s.store {
		k, err := registry.OpenKey(s.root, s.key, registry.SET_VALUE)
		if err == nil {
			defer k.Close()
			err = k.SetDWordValue(s.value, map[bool]uint32{true: 2, false: 1}[on])
		}
		if err != nil {
			return errors.New("Windows did not let that be changed")
		}
		return nil
	}
	note := make([]byte, 12)
	if note[0] = 2; !on { // off since when, as Windows writes it
		note[0] = 3
		t := windows.NsecToFiletime(time.Now().UnixNano())
		binary.LittleEndian.PutUint32(note[4:], t.LowDateTime)
		binary.LittleEndian.PutUint32(note[8:], t.HighDateTime)
	}
	k, _, err := registry.CreateKey(s.root, s.key, registry.SET_VALUE)
	if err == nil {
		err = k.SetBinaryValue(s.value, note)
		k.Close()
	}
	if err != nil && s.All {
		if strings.ContainsAny(s.value, "\"\r\n\x00") {
			return errors.New("Its name can't be passed on safely, so it stays as it is")
		}
		err = asAdmin(filepath.Join(whoAmI().WinDir, `System32\reg.exe`), "add", `HKLM\`+s.key, "/v", s.value, "/t", "REG_BINARY", "/d", fmt.Sprintf("%x", note), "/f")
	}
	if err != nil {
		return err
	}
	if _, name, _ := strings.Cut(s.key, `StartupApproved\`); isOn(s.root, name, s.value) != on {
		return errors.New("Windows did not take the change")
	}
	return nil
}

// switchStart is the page's switch: the number of an entry, and on or off.
func switchStart(name string) error {
	id, to, _ := strings.Cut(name, "|")
	if !strings.HasPrefix(id, "#") || to != "on" && to != "off" {
		return errUnknown
	}
	s, err := findStart(id)
	if err != nil {
		return err
	}
	return s.set(to == "on")
}

func startPlan(on bool) func(*hub, string) (yes.Question, func() error, error) {
	return func(_ *hub, name string) (q yes.Question, run func() error, err error) {
		s, err := findStart(strings.TrimSpace(name))
		if err != nil {
			return q, nil, err
		}
		if s.Keep != "" {
			return q, nil, errors.New(s.Title + " stays as it is. " + s.Keep)
		}
		if s.On == on {
			return q, nil, errors.New(s.Title + map[bool]string{true: " starts with Windows already", false: " doesn't start with Windows"}[on])
		}
		q = yes.Question{Title: "Stop " + s.Title + " from starting with Windows?", Yes: "Stop it", Lines: []string{"It stays installed, and you can still open it"}}
		if on {
			q = yes.Question{Title: "Let " + s.Title + " start with Windows?", Yes: "Let it", Lines: []string{"It opens each time you sign in"}}
		}
		if s.All {
			q.Lines = append(q.Lines, "Windows asks for permission too, because it is for everyone on this PC")
		}
		return q, func() error { return s.set(on) }, nil
	}
}

/* ---------- with an administrator's rights ---------- */

// asAdmin runs one of Windows' own tools after Windows' own question about it, and waits until it is done.
func asAdmin(exe string, args ...string) error {
	for i, a := range args {
		args[i] = windows.EscapeArg(a)
	}
	p, err := shellRun("runas", exe, strings.Join(args, " "))
	if err != nil {
		return err
	}
	defer windows.CloseHandle(p)
	if s, _ := windows.WaitForSingleObject(p, 60000); s != windows.WAIT_OBJECT_0 {
		return errors.New("Windows is still working on it")
	}
	var code uint32
	if windows.GetExitCodeProcess(p, &code) != nil || code != 0 {
		return errors.New("Windows did not let that be changed")
	}
	return nil
}

// shellRun starts a program through the shell, which asks for permission when more rights are needed. The caller closes what it returns.
func shellRun(verb, exe, args string) (windows.Handle, error) {
	const waitForIt, noAsync, noMessage = 0x40, 0x100, 0x400
	i := struct {
		size, mask                 uint32
		wnd                        uintptr
		verb, file, params, dir    *uint16
		show                       int32
		inst, list, class, classes uintptr
		hot                        uint32
		icon                       uintptr
		process                    windows.Handle
	}{mask: waitForIt | noAsync | noMessage, verb: u16(verb), file: u16(exe), params: u16(args), dir: u16(filepath.Dir(exe)), show: windows.SW_SHOWNORMAL}
	i.size = uint32(unsafe.Sizeof(i))
	r, _, err := windows.NewLazySystemDLL("shell32.dll").NewProc("ShellExecuteExW").Call(ptr(&i))
	switch {
	case r == 0 && err == windows.ERROR_CANCELLED:
		return 0, errors.New("Windows did not get your permission, so nothing changed")
	case r == 0 || i.process == 0:
		return 0, errors.New(filepath.Base(exe) + " could not start")
	}
	return i.process, nil
}
