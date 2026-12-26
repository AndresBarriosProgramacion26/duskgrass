//go:build windows

package main

import (
	"encoding/csv"
	"encoding/json"
	"errors"
	"maps"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
	"unsafe"

	"field/lighter"
	"field/procs"
	"field/yes"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

/* Switching off the parts of Windows whose job Duskgrass does (package lighter). Duskgrass itself never has more rights than
   the person: for the switches of the whole PC it starts itself once more, with one question from Windows, and that one only
   carries out what is on the list and ends. How everything was is written down first. */

const winRules = `SOFTWARE\Policies\Microsoft\`

func lighterFile() string { return data("lighter" + apart + ".json") }

// wasMu is held while a part is switched, so that two clicks can't write over each other's notes.
var wasMu sync.Mutex

func readWas() (map[string]lighter.Was, error) {
	m := map[string]lighter.Was{}
	b, err := os.ReadFile(lighterFile())
	if os.IsNotExist(err) {
		return m, nil
	}
	if err != nil || json.Unmarshal(b, &m) != nil {
		return nil, errors.New("The note of how this PC was can't be read, so nothing is switched")
	}
	for id, w := range m { // a part that somebody has switched on again since is no longer ours
		if lighter.Find(id) == nil || len(lighter.Still(w.Changes, switchNow)) == 0 {
			delete(m, id)
		}
	}
	return m, nil
}

func saveWas(m map[string]lighter.Was) error {
	b, _ := json.MarshalIndent(m, "", " ")
	if writeFile(lighterFile(), b) != nil {
		return errors.New("The note of how this PC was can't be saved, so nothing is switched")
	}
	return nil
}

// switchNow reads one of Windows' switches. Which jobs are on can't always be read without an administrator's rights, so
// those count as on, and the one with the rights leaves out what was off.
func switchNow(s lighter.Switch) (int, bool) {
	switch s.Kind {
	case lighter.Job:
		return 1, true
	case lighter.Service:
		k, err := registry.OpenKey(registry.LOCAL_MACHINE, `SYSTEM\CurrentControlSet\Services\`+s.Name, registry.QUERY_VALUE)
		if err != nil {
			return 0, false
		}
		defer k.Close()
		v, _, err := k.GetIntegerValue("Start")
		if late, _, e := k.GetIntegerValue("DelayedAutostart"); v == lighter.Automatic && e == nil && late == 1 {
			v = lighter.Late
		}
		return int(v), err == nil && v >= lighter.Automatic
	case lighter.Rule:
		folder, name, _ := strings.Cut(s.Name, "|")
		k, err := registry.OpenKey(registry.LOCAL_MACHINE, winRules+folder, registry.QUERY_VALUE)
		if err != nil {
			return lighter.Missing, true
		}
		defer k.Close()
		v, _, err := k.GetIntegerValue(name)
		if err != nil || v > 1 {
			return lighter.Missing, true
		}
		return int(v), true
	}
	return 0, false
}

/* ---------- with an administrator's rights ---------- */

// lighten carries out changes and answers with the exit code. It is all that a Duskgrass with more rights ever does.
func lighten(word string) uint32 {
	l, err := lighter.Unpack(word)
	if err != nil {
		return lighter.Answer(nil, true)
	}
	made, bad := make([]bool, len(l)), false
	var jobs []string
	for i, c := range l {
		if was, ok := switchNow(c.Switch); c.Kind != lighter.Job && (!ok || was == c.To) {
			continue
		}
		switch c.Kind {
		case lighter.Service:
			err = setService(c.Name, c.To)
			made[i] = err == nil
		case lighter.Rule:
			err = setRule(c.Name, c.To)
			made[i] = err == nil
		case lighter.Job:
			if jobs == nil {
				jobs = jobNames()
			}
			made[i], err = setJob(jobs, c.Name, c.To == 1)
		}
		bad = bad || err != nil
	}
	return lighter.Answer(made, bad)
}

func setService(name string, to int) error {
	m, err := windows.OpenSCManager(nil, nil, windows.SC_MANAGER_CONNECT)
	if err != nil {
		return err
	}
	defer windows.CloseServiceHandle(m)
	s, err := windows.OpenService(m, u16(name), windows.SERVICE_CHANGE_CONFIG|windows.SERVICE_START|windows.SERVICE_STOP)
	if err != nil {
		return err
	}
	defer windows.CloseServiceHandle(s)
	const same = windows.SERVICE_NO_CHANGE
	late := windows.SERVICE_DELAYED_AUTO_START_INFO{}
	start := uint32(to)
	if to == lighter.Late {
		start, late.IsDelayedAutoStartUp = lighter.Automatic, 1
	}
	if err := windows.ChangeServiceConfig(s, same, start, same, nil, nil, nil, nil, nil, nil, nil); err != nil {
		return err
	}
	if is, _ := switchNow(lighter.Switch{Kind: lighter.Service, Name: name}); start == lighter.Automatic && is != to {
		if err := windows.ChangeServiceConfig2(s, windows.SERVICE_CONFIG_DELAYED_AUTO_START_INFO, (*byte)(unsafe.Pointer(&late))); err != nil {
			return err
		}
	}
	// from the next start of Windows on it is so in any case, so a service that won't start or stop now is no failure
	if start == lighter.Disabled {
		var st windows.SERVICE_STATUS
		windows.ControlService(s, windows.SERVICE_CONTROL_STOP, &st)
	} else if start == lighter.Automatic {
		windows.StartService(s, 0, nil)
	}
	return nil
}

func setRule(name string, to int) error {
	folder, value, _ := strings.Cut(name, "|")
	if to == lighter.Missing {
		k, err := registry.OpenKey(registry.LOCAL_MACHINE, winRules+folder, registry.SET_VALUE)
		if err != nil {
			return err
		}
		defer k.Close()
		if err = k.DeleteValue(value); err == registry.ErrNotExist {
			err = nil
		}
		return err
	}
	k, _, err := registry.CreateKey(registry.LOCAL_MACHINE, winRules+folder, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	return k.SetDWordValue(value, uint32(to))
}

func schtasks(args ...string) ([]byte, error) {
	c := exec.Command(filepath.Join(whoAmI().WinDir, `System32\schtasks.exe`), args...)
	c.SysProcAttr = &windows.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
	stop := time.AfterFunc(30*time.Second, func() { c.Process.Kill() })
	defer stop.Stop()
	return c.Output()
}

func jobNames() []string {
	b, _ := schtasks("/Query", "/FO", "CSV", "/NH")
	r := csv.NewReader(strings.NewReader(string(b)))
	r.FieldsPerRecord, r.LazyQuotes = -1, true
	rows, _ := r.ReadAll()
	l := []string{}
	for _, row := range rows {
		if len(row) > 0 && !slices.Contains(l, row[0]) { // a job with two starts is listed twice
			l = append(l, row[0])
		}
	}
	return l
}

// jobIsOn reads it from the job's own description: what schtasks says in words depends on the language of Windows.
func jobIsOn(name string) (bool, error) {
	b, err := schtasks("/Query", "/XML", "/TN", name)
	if err != nil {
		return false, err
	}
	_, set, _ := strings.Cut(strings.ReplaceAll(string(b), "\x00", ""), "<Settings>")
	set, _, _ = strings.Cut(set, "</Settings>")
	return !strings.Contains(set, "<Enabled>false</Enabled>"), nil
}

// setJob switches every job the name stands for, and says whether one had to be.
func setJob(all []string, name string, on bool) (made bool, err error) {
	for _, j := range all {
		if !lighter.Matches(name, j) {
			continue
		}
		is, e := jobIsOn(j)
		if e == nil && is != on {
			if _, e = schtasks("/Change", "/TN", j, map[bool]string{true: "/ENABLE", false: "/DISABLE"}[on]); e == nil {
				made = true
			}
		}
		err = errors.Join(err, e)
	}
	return made, err
}

// asOwner has the changes made with an administrator's rights, and gives those that were. known is false when that can't be said.
func asOwner(l []lighter.Change) (made []lighter.Change, known bool, err error) {
	p, err := shellRun("runas", ownExe(), "--lighten="+lighter.Pack(l))
	if err != nil {
		return nil, true, err
	}
	defer windows.CloseHandle(p)
	if s, _ := windows.WaitForSingleObject(p, 180000); s != windows.WAIT_OBJECT_0 {
		return nil, false, errors.New("Windows is still working on it")
	}
	var code uint32
	if err := windows.GetExitCodeProcess(p, &code); err != nil {
		return nil, false, err
	}
	made, ok, known := lighter.Made(l, code)
	if !ok {
		err = errors.New("Windows did not let all of that be changed")
	}
	return made, known, err
}

/* ---------- the choices ---------- */

// lighterPart is one choice as the page shows it.
type lighterPart struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	Instead string `json:"instead"`
	State   string `json:"state"`           // on, off (by Duskgrass, so it can go back) or none: off already
	Mem     uint64 `json:"mem,omitempty"`   // what it takes now, or took before it was switched off
	Later   bool   `json:"later,omitempty"` // it still runs until the next sign-in
}

// costOf is the memory that a part's programs hold now. Edge with a window open is in use, not waiting.
func costOf(p *lighter.Part) (mem uint64) {
	for _, g := range runNow.read() {
		if g.Open == 0 && slices.ContainsFunc(g.Procs, func(x procs.Proc) bool {
			return slices.Contains(p.Programs, strings.TrimSuffix(strings.ToLower(x.Name), ".exe"))
		}) {
			mem += g.Mem
		}
	}
	return mem
}

func lighterParts() ([]lighterPart, error) {
	was, err := readWas()
	if err != nil {
		return nil, err
	}
	l := []lighterPart{}
	for i := range lighter.Parts {
		p := &lighter.Parts[i]
		v := lighterPart{ID: p.ID, Title: p.Title, Instead: p.Instead, State: "on", Mem: costOf(p)}
		if w, ours := was[p.ID]; ours {
			v.State, v.Later, v.Mem = "off", p.Again && v.Mem > 0, w.Mem
		} else if len(p.Off(switchNow)) == 0 {
			v.State = "none"
		}
		l = append(l, v)
	}
	return l, nil
}

// lighterPlan asks before a part is switched off, or before it is put back.
func lighterPlan(off bool) func(*hub, string) (yes.Question, func() error, error) {
	return func(_ *hub, name string) (q yes.Question, run func() error, err error) {
		p := lighter.Find(strings.TrimSpace(name))
		if p == nil {
			return q, nil, errUnknown
		}
		was, err := readWas()
		if err != nil {
			return q, nil, err
		}
		_, ours := was[p.ID]
		switch {
		case off && ours, off && len(p.Off(switchNow)) == 0:
			return q, nil, errOffAlready
		case !off && !ours:
			return q, nil, errNotByUs
		case off:
			q = yes.Question{Title: "Switch off " + p.Title + "?", Yes: "Switch it off", Lines: append([]string{p.Instead}, p.Lose...), Done: "It is off. Nothing was removed, and you can bring it back here"}
		default:
			q = yes.Question{Title: "Bring back " + p.Title + "?", Yes: "Bring it back", Lines: []string{"It goes back to how it was before Duskgrass changed it. What somebody else has changed since stays"}, Done: "It is back as it was"}
		}
		if p.Again {
			q.Lines = append(q.Lines, "It counts from the next time you sign in")
		}
		q.Lines = append(q.Lines, "It is for everyone who uses this PC, so Windows asks for permission once")
		return q, func() error {
			if apart != "" {
				return errors.New("A test copy leaves Windows as it is")
			}
			if off {
				return switchOff(p)
			}
			return switchBack(p.ID)
		}, nil
	}
}

var (
	errOffAlready = errors.New("That is off already on this PC")
	errNotByUs    = errors.New("Duskgrass did not switch that off, so there is nothing to bring back")
)

func switchOff(p *lighter.Part) error {
	wasMu.Lock()
	defer wasMu.Unlock()
	was, err := readWas()
	if err != nil {
		return err
	}
	l, before := p.Off(switchNow), map[lighter.Switch]int{}
	if _, ours := was[p.ID]; ours || len(l) == 0 {
		return errOffAlready
	}
	for _, c := range l {
		before[c.Switch], _ = switchNow(c.Switch)
	}
	note := func(made []lighter.Change) lighter.Was {
		return lighter.Was{Changes: lighter.Back(made, func(s lighter.Switch) int { return before[s] }), Mem: costOf(p), At: time.Now().Unix()}
	}
	// noted before anything changes, so that a stop half-way still has its way back
	was[p.ID] = note(l)
	if err := saveWas(was); err != nil {
		return err
	}
	made, known, err := asOwner(l)
	if !known {
		return err
	}
	if len(made) == 0 {
		delete(was, p.ID)
		if err == nil {
			err = errOffAlready
		}
	} else {
		w := was[p.ID]
		w.Changes = note(made).Changes
		was[p.ID] = w
	}
	if e := saveWas(was); err == nil {
		err = e
	}
	return err
}

// switchBack puts parts back as they were, all of them with one question from Windows. A part that did not go back keeps its
// note, so it can be tried again.
func switchBack(ids ...string) error {
	wasMu.Lock()
	defer wasMu.Unlock()
	was, err := readWas()
	if err != nil {
		return err
	}
	l := []lighter.Change{}
	for _, id := range ids {
		w, ours := was[id]
		if !ours {
			return errNotByUs
		}
		l = append(l, lighter.Still(w.Changes, switchNow)...)
	}
	if _, _, err := asOwner(l); err != nil {
		return err
	}
	for _, id := range ids {
		delete(was, id)
	}
	return saveWas(was)
}

// allBack is for removing Duskgrass: every part of Windows that it switched off is put back first.
func allBack() error {
	was, err := readWas()
	if err != nil || len(was) == 0 {
		return err
	}
	return switchBack(slices.Collect(maps.Keys(was))...)
}

func lighterRoutes(mux *http.ServeMux, give func(http.ResponseWriter, any, error)) {
	mux.HandleFunc("GET /lighter", func(w http.ResponseWriter, r *http.Request) {
		l, err := lighterParts()
		give(w, l, err)
	})
}
