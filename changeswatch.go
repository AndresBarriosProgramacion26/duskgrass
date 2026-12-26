//go:build windows

package main

// What changed on this PC without being asked for: settings, what starts with Windows, programs, drivers, Windows itself,
// the default printer and sound devices, and the addresses used to look up names. Duskgrass looks every few minutes, shows
// what differs on the Go back page, says who made it where that is known, and puts it back where that can truly be done.

import (
	"errors"
	"fmt"
	"hash/fnv"
	"net"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"time"
	"unsafe"

	"field/changes"
	"field/pcmap"
	"field/yes"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const (
	lookEvery  = 10 * time.Minute
	byYou      = "You, through Duskgrass"
	automatic  = "automatic"
	netClass   = `SYSTEM\CurrentControlSet\Control\Network\{4D36E972-E325-11CE-BFC1-08002BE10318}\`
	printerKey = `Software\Microsoft\Windows NT\CurrentVersion\Windows`
)

// standing reads how the PC is set up now: everything, or only the kinds named.
func standing(only ...string) []changes.Item {
	want := func(k string) bool { return len(only) == 0 || slices.Contains(only, k) }
	var out []changes.Item
	if len(only) == 0 || slices.ContainsFunc(only, func(k string) bool {
		return slices.Contains([]string{"Setting", "Device", "Starts with Windows", "Driver", "Graphics driver"}, k)
	}) {
		out = pcmap.Standing(only...)
	}
	if want("Default printer") {
		if d := regStr(registry.CURRENT_USER, printerKey, "Device"); d != "" {
			name, _, _ := strings.Cut(d, ",")
			out = append(out, changes.Item{Kind: "Default printer", Key: "printer", Name: "Default printer", Value: name, Back: name, Open: "ms-settings:printers"})
		}
	}
	for flow, kind := range []string{"Default speakers", "Default microphone"} {
		if !want(kind) {
			continue
		}
		for _, o := range soundEnds(uintptr(flow)) {
			if o.On {
				out = append(out, changes.Item{Kind: kind, Key: kind, Name: kind, Value: o.Name, Back: o.ID, Open: "ms-settings:sound"})
			}
		}
	}
	if want("DNS") {
		out = append(out, lookups()...)
	}
	if want("Program") || want("Store app") {
		store := len(installedApps()) > 0 // when Windows does not list them, none of them is called gone
		for _, p := range installedHere() {
			kind, value := "Program", p.Version
			if p.list == "store" {
				if !store {
					continue
				}
				kind = "Store app"
			}
			if value == "" {
				value = "installed"
			}
			out = append(out, changes.Item{Kind: kind, Key: fmt.Sprintf("%x|%s|%s", p.root, p.list, p.key), Name: p.Name, Value: value})
		}
	}
	if want("Windows") {
		const cv = `SOFTWARE\Microsoft\Windows NT\CurrentVersion`
		if build := regStr(registry.LOCAL_MACHINE, cv, "CurrentBuildNumber"); build != "" {
			if k, err := registry.OpenKey(registry.LOCAL_MACHINE, cv, registry.QUERY_VALUE); err == nil {
				if ubr, _, err := k.GetIntegerValue("UBR"); err == nil {
					build += fmt.Sprintf(".%d", ubr)
				}
				k.Close()
			}
			out = append(out, changes.Item{Kind: "Windows", Key: "build", Name: "Windows", Value: strings.TrimSpace(regStr(registry.LOCAL_MACHINE, cv, "DisplayVersion") + " build " + build), Open: "ms-settings:windowsupdate-history"})
		}
	}
	return out
}

// lookups is, for each network connection, the addresses that were set by hand or by a program to look up names with.
func lookups() (out []changes.Item) {
	all, err := registry.OpenKey(registry.LOCAL_MACHINE, netClass[:len(netClass)-1], registry.ENUMERATE_SUB_KEYS)
	if err != nil {
		return nil
	}
	defer all.Close()
	ids, _ := all.ReadSubKeyNames(-1)
	for _, id := range ids {
		name := regStr(registry.LOCAL_MACHINE, netClass+id+`\Connection`, "Name")
		if name == "" {
			continue
		}
		var set []string
		for _, stack := range []string{"Tcpip", "Tcpip6"} {
			set = append(set, addressesIn(regStr(registry.LOCAL_MACHINE, `SYSTEM\CurrentControlSet\Services\`+stack+`\Parameters\Interfaces\`+id, "NameServer"))...)
		}
		value := strings.Join(set, ", ")
		if value == "" {
			value = automatic
		}
		out = append(out, changes.Item{Kind: "DNS", Key: id, Name: "Name lookups (DNS) of " + name, Value: value, Back: value, Open: "ms-settings:network"})
	}
	return out
}

// addressesIn takes only what reads as an address, so that nothing else from the registry reaches a script.
func addressesIn(s string) (out []string) {
	for _, f := range strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == ' ' }) {
		if ip := net.ParseIP(f); ip != nil {
			out = append(out, ip.String())
		}
	}
	return out
}

/* ---------- looking ---------- */

// changesAreNoted says whether the person has the record of changes switched on. Nothing is looked at until it is set.
var changesAreNoted = func() bool { return false }

// watchChanges looks every few minutes, so that "when" means something. Not while a game is up.
func (h *hub) watchChanges() {
	for { // the look at the start is main's
		time.Sleep(lookEvery)
		if !playing() {
			h.lookForChanges()
		}
	}
}

// crediting counts what Duskgrass is changing now. Nobody else looks meanwhile, or the change would be noted with no name.
var crediting atomic.Int32

// duskgrassDid runs something Duskgrass was told to do, and puts the person's name to what it changed, of the kinds given.
// With a name given, only a change of something so called is theirs.
func duskgrassDid(name string, kinds []string, run func() error) error {
	if !changesAreNoted() {
		return run()
	}
	look := func() { changes.Look(changesPath(), time.Now(), standing(kinds...)) }
	look() // what had changed before is not put down to this
	crediting.Add(1)
	defer crediting.Add(-1)
	err := run()
	since := time.Now()
	look()
	changes.Credit(changesPath(), since, kinds, name, byYou)
	return err
}

// changedBy are the actions that change something Duskgrass also watches, and which kinds.
var changedBy = map[string][]string{
	"output": {"Default speakers"}, "mic-use": {"Default microphone"},
	"startup": {"Starts with Windows"}, "startup-on": {"Starts with Windows"}, "startup-off": {"Starts with Windows"},
	"lighter-off": {"Setting", "Starts with Windows"}, "lighter-back": {"Setting", "Starts with Windows"},
	"mode": {"Setting", "Default speakers", "Default microphone"}, "power": {"Setting"},
	"tune": {"Setting"}, "time-zone": {"Setting"}, "protect": {"Setting"}, "protect-back": {"Setting"}, "net-safe": {"DNS"}, "net-safe-back": {"DNS"},
}

// credited makes an action of those say that the person did it.
func credited(a action) action {
	kinds, ok := changedBy[a.id]
	if !ok {
		return a
	}
	if do := a.do; do != nil {
		a.do = func(h *hub, name string) error {
			return duskgrassDid("", kinds, func() error { return do(h, name) })
		}
	}
	if plan := a.plan; plan != nil {
		a.plan = func(h *hub, name string) (yes.Question, func() error, error) {
			q, run, err := plan(h, name)
			if err != nil {
				return q, run, err
			}
			return q, func() error { return duskgrassDid("", kinds, run) }, nil
		}
	}
	return a
}

/* ---------- showing and putting back ---------- */

type changeShown struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	What string `json:"what"`
	When string `json:"when"`
	Who  string `json:"who"`
	Back string `json:"back,omitempty"` // the words on the button, when it can be put back
	Why  string `json:"why,omitempty"`  // why it can't
	// Routine is what a PC switches all day. The page leaves it out until asked.
	Routine bool `json:"routine,omitempty"`
}

// routine says whether a change is of the everyday kind. Plugging in and out is not listed at all.
func routine(c changes.Change) bool {
	switch c.Kind {
	case "Default speakers", "Default microphone":
		return true
	case "Setting":
		return c.Key == "Performance/power-plan" || strings.HasSuffix(c.Name, "Refresh rate") && c.Name != "Variable refresh rate"
	case "Program", "Store app":
		n := strings.ToLower(c.Name)
		return strings.Contains(n, "security intelligence update") || strings.Contains(n, "definition update")
	}
	return false
}

func changeID(c changes.Change) string {
	h := fnv.New64a()
	fmt.Fprintf(h, "%d|%s|%s", c.Seen.UnixNano(), c.Kind, c.Key)
	return fmt.Sprintf("#%x", h.Sum64())
}

// wayToPutBack says what the button reads, or why there is none.
func wayToPutBack(c changes.Change) (button, why string) {
	const unknown = "It was noted before Duskgrass kept how it was"
	if c.Key == "" {
		return "", unknown
	}
	gone, fresh := c.To == "", c.From == ""
	switch c.Kind {
	case "Setting":
		switch {
		case gone:
			return "", "Windows no longer has this setting"
		case fresh:
			return "", "It is new: there is no earlier value"
		case !pcmap.CanPutBack(c.Key):
			return "", "It needs an administrator or a restart, so change it in Windows Settings"
		case c.Back == "":
			return "", unknown
		}
		return "Put it back", ""
	case "Starts with Windows":
		switch {
		case gone:
			return "", "The program took its entry away. Only the program can add it again"
		case fresh && c.To == "on":
			return "Stop it starting", ""
		case fresh:
			return "", "It is new and already switched off"
		}
		return "Put it back", ""
	case "Default printer", "Default speakers", "Default microphone":
		if fresh || gone || c.Back == "" {
			return "", "There was none before"
		}
		return "Put it back", ""
	case "DNS":
		if fresh || gone || c.Back == "" {
			return "", "That connection came or went, so there is nothing to set"
		}
		return "Put it back", ""
	case "Program", "Store app":
		switch {
		case fresh:
			return "Remove it", ""
		case gone:
			return "", "A removed program can only be installed again"
		}
		return "", "Duskgrass did not make this update, so it kept no copy to go back to"
	case "Windows":
		return "", noWindowsBack
	case "Driver", "Graphics driver":
		return "", "Windows keeps the old driver: Device Manager, Roll back driver, where the driver has it"
	case "Device":
		return "", "Check that it is plugged in and switched on"
	}
	return "", "Duskgrass can't put this back"
}

// worthShowing leaves out what only says that something was plugged in or out.
func worthShowing(c changes.Change) bool {
	switch c.Kind {
	case "Device":
		return c.From == "" || c.To == "" || c.To == "has a problem" || c.To == "switched off" || c.From == "switched off"
	case "DNS":
		return c.From != "" && c.To != "" || c.To != "" && c.To != automatic || c.From != "" && c.From != automatic
	}
	return true
}

func whenWords(since, seen time.Time) string {
	since, seen = since.Local(), seen.Local()
	if y, m, d := since.Date(); seen.Sub(since) < 24*time.Hour {
		if y2, m2, d2 := seen.Date(); y == y2 && m == m2 && d == d2 {
			return seen.Format("2 Jan") + ", between " + since.Format("15:04") + " and " + seen.Format("15:04")
		}
	}
	return "Between " + since.Format("2 Jan 15:04") + " and " + seen.Format("2 Jan 15:04")
}

func shownChanges(list []changes.Change) []changeShown {
	out := []changeShown{}
	later := map[string]bool{}
	for _, c := range renamed(list) { // newest first
		same := c.Kind + "\x00" + c.Key
		again := later[same]
		later[same] = true
		if !worthShowing(c) || len(out) == 60 {
			continue
		}
		s := changeShown{ID: changeID(c), Name: c.Name, When: whenWords(c.Since, c.Seen), Who: c.By, Routine: routine(c)}
		if c.Kind == "Starts with Windows" {
			s.Name += " starting with Windows"
		}
		switch {
		case c.From == "":
			s.What = "New: " + c.To
		case c.To == "":
			s.What = "Gone. It was " + c.From
		default:
			s.What = c.From + " → " + c.To
		}
		if s.Who == "" {
			s.Who = "Windows does not record who"
			if c.Kind == "Windows" {
				s.Who = "Windows Update"
			}
		}
		if again && c.Key != "" {
			s.Why = "It changed again later. Use the newer line"
		} else {
			s.Back, s.Why = wayToPutBack(c)
		}
		out = append(out, s)
	}
	return out
}

// renamed joins the two lines an update leaves when the program is listed under a new number afterwards: one gone and one
// new, of the same name, at the same look.
func renamed(list []changes.Change) []changes.Change {
	type at struct {
		kind, name string
		seen       time.Time
	}
	gone := map[at]string{}
	for _, c := range list {
		if (c.Kind == "Program" || c.Kind == "Store app") && c.To == "" {
			gone[at{c.Kind, c.Name, c.Seen}] = c.From
		}
	}
	joined := map[at]bool{}
	out := make([]changes.Change, 0, len(list))
	for _, c := range list {
		if was, ok := gone[at{c.Kind, c.Name, c.Seen}]; ok && c.From == "" {
			c.From, joined[at{c.Kind, c.Name, c.Seen}] = was, true
		}
		out = append(out, c)
	}
	return slices.DeleteFunc(out, func(c changes.Change) bool {
		return c.To == "" && joined[at{c.Kind, c.Name, c.Seen}] || c.From != "" && c.From == c.To
	})
}

var errChangedSince = errors.New("It has changed again since, so nothing was touched")

// startNamed finds the entry that Standing calls by this name. Two can have one name, and then it is not guessed at.
func startNamed(key string) (*Start, error) {
	key, _, _ = strings.Cut(key, "\x00")
	l, found := starts(), []int{}
	for i := range l {
		if v := l[i].value; v == key || l[i].key == approved+"StartupFolder" && strings.TrimSuffix(v, filepath.Ext(v)) == key {
			found = append(found, i)
		}
	}
	switch len(found) {
	case 0:
		return nil, errChangedSince
	case 1:
		return &l[found[0]], nil
	}
	return nil, errors.New("Two programs start under that name. Switch the right one under What is running")
}

func changeBackPlan(h *hub, id string) (q yes.Question, run func() error, err error) {
	list := changes.List(changesPath())
	i := slices.IndexFunc(list, func(c changes.Change) bool { return changeID(c) == id })
	if i < 0 {
		return q, nil, errors.New("That change is no longer listed")
	}
	c := list[i]
	if button, why := wayToPutBack(c); button == "" {
		return q, nil, errors.New(why)
	}
	now := standing(c.Kind)
	j := slices.IndexFunc(now, func(it changes.Item) bool { return it.Kind == c.Kind && it.Key == c.Key })
	if j < 0 || now[j].Value != c.To { // the line may be old: look at how the PC is now
		return q, nil, errChangedSince
	}
	if c.Kind == "Program" || c.Kind == "Store app" {
		return removePlan(h, c.Name)
	}
	q = yes.Question{Title: "Put " + c.Name + " back to " + c.From + "?", Yes: "Put it back", Done: c.Name + " is back to " + c.From, Lines: []string{"It is " + c.To + " now"}}
	var put func() error
	switch c.Kind {
	case "Setting":
		if strings.HasPrefix(c.Key, "Taskbar/") || strings.HasPrefix(c.Key, "Start/") || strings.HasPrefix(c.Key, "Files/") {
			q.Lines = append(q.Lines, "The taskbar, Start and File Explorer may show it only after you next sign in")
		}
		if c.Key == "Privacy/microphone-access" || c.Key == "Privacy/camera-access" {
			q.Lines = append(q.Lines, "This changes what programs may use")
		}
		put = func() error { return pcmap.PutBack(c.Key, c.Back) }
	case "Starts with Windows":
		s, err := startNamed(c.Key)
		if err != nil {
			return q, nil, err
		}
		on := c.From == "on"
		if c.From == "" {
			q = yes.Question{Title: "Stop " + s.Title + " from starting with Windows?", Yes: "Stop it", Lines: []string{"It is new there. It stays installed"}}
		}
		if s.All {
			q.Lines = append(q.Lines, "Windows asks for permission, because it is for everyone on this PC")
		}
		put = func() error { return s.set(on) }
	case "Default printer":
		if !legacyPrinter() {
			q.Lines = append(q.Lines, "Windows is set to choose the default printer itself, so it may change it again")
		}
		put = func() error {
			if r, _, _ := windows.NewLazySystemDLL("winspool.drv").NewProc("SetDefaultPrinterW").Call(uintptr(unsafe.Pointer(u16(c.Back)))); r == 0 {
				return errors.New("Windows did not change it. The printer may have been removed")
			}
			return nil
		}
	case "Default speakers", "Default microphone":
		flow := uintptr(0)
		if c.Kind == "Default microphone" {
			flow = 1
		}
		if !slices.ContainsFunc(soundEnds(flow), func(o Output) bool { return o.ID == c.Back }) {
			return q, nil, errors.New(c.From + " is not connected now")
		}
		put = func() error { return useSoundEnd(c.Back) }
	case "DNS":
		script, err := lookupScript(c.Key, c.Back)
		if err != nil {
			return q, nil, err
		}
		q.Lines = append(q.Lines, "Windows asks for administrator", "Names may not be found for a moment")
		put = func() error {
			code, err := elevated(script)
			if err != nil {
				return err
			}
			if code != 0 {
				return errors.New("Windows did not let that be changed")
			}
			return nil
		}
	}
	return q, func() error {
		err := duskgrassDid("", []string{c.Kind}, put)
		if err == nil {
			noteCheck("undo")
		}
		return err
	}, nil
}

// legacyPrinter says that the person chooses the default printer, not Windows.
func legacyPrinter() bool {
	v, ok := regNumber(registry.CURRENT_USER, printerKey, "LegacyDefaultPrinterMode")
	return ok && v == 1
}

func regNumber(root registry.Key, path, name string) (uint64, bool) {
	k, err := registry.OpenKey(root, path, registry.QUERY_VALUE)
	if err != nil {
		return 0, false
	}
	defer k.Close()
	v, _, err := k.GetIntegerValue(name)
	return v, err == nil
}

// lookupScript sets a connection's name lookups back, by its number. Only addresses go into it.
func lookupScript(id, back string) (string, error) {
	if _, err := windows.GUIDFromString(id); err != nil {
		return "", errChangedSince
	}
	how := "-ResetServerAddresses"
	if back != automatic {
		set := addressesIn(back)
		if len(set) == 0 {
			return "", errChangedSince
		}
		how = "-ServerAddresses '" + strings.Join(set, "','") + "'"
	}
	return "$ErrorActionPreference='Stop'\nGet-NetAdapter -IncludeHidden | Where-Object { $_.InterfaceGuid -eq '" + id + "' } | Set-DnsClientServerAddress " + how, nil
}

func (h *hub) changeRoutes(mux *http.ServeMux, hidden func(http.ResponseWriter) bool, give func(http.ResponseWriter, any, error)) {
	mux.HandleFunc("GET /changes", func(w http.ResponseWriter, r *http.Request) {
		if hidden(w) {
			return
		}
		if !h.keeps("changed") {
			give(w, map[string]any{"on": false, "list": []changeShown{}}, nil)
			return
		}
		if r.URL.Query().Get("look") != "" && !playing() {
			h.lookForChanges()
		}
		give(w, map[string]any{"on": true, "list": shownChanges(changes.List(changesPath()))}, nil)
	})
}
