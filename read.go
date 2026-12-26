//go:build windows

package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"

	"field/browse"
)

/* ---------- what changes rarely ---------- */

type State struct {
	Name    string          `json:"name"`
	Boot    int64           `json:"boot"`
	Hide    bool            `json:"hide"`
	Trial   bool            `json:"trial"` // in a window of its own, so it needs a way to close
	Day     json.RawMessage `json:"day"`
	Brief   bool            `json:"brief"` // the whole brief can be read
	Modes   []Mode          `json:"modes"`
	Apps    []string        `json:"apps"`
	Games   []Game          `json:"games"`
	Drive   *Drive          `json:"drive"`
	Network *Counts         `json:"network"` // counts only; the names are sent when the network is opened
	Privacy *Privacy        `json:"privacy"`
	Notes   bool            `json:"notes"`
	Warmup  bool            `json:"warmup"`
	Capture bool            `json:"capture"`
	Devices bool            `json:"devices"`
	Options Options         `json:"options"`
	First   bool            `json:"first,omitempty"` // nothing has ever been chosen here
	Web     bool            `json:"web"`
	Places  []browse.Place  `json:"places,omitempty"` // the browser's tabs, favourites and history, for the box
	Sound   *Sound          `json:"sound"`
	Areas   []areaName      `json:"areas"`
	Talk    []string        `json:"talk"`            // the dictation tools that can listen now
	Taken   []string        `json:"taken,omitempty"` // keys another program or Windows holds, so Duskgrass could not take them
}
type Mode struct {
	Name  string `json:"name"`
	On    bool   `json:"on"`
	About string `json:"about"`
}
type Game struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Size   uint64 `json:"size"`
	Played int64  `json:"played,omitempty"` // when Steam last started it, in seconds
}
type Drive struct {
	Letter string `json:"letter"`
	Label  string `json:"label"`
	Free   uint64 `json:"free"`
	Size   uint64 `json:"size"`
	cloud  bool
}

func exists(p string) bool { _, err := os.Stat(p); return err == nil }

// small reads a short text file, without the mark some editors put at its start.
func small(path string) []byte {
	if i, err := os.Stat(path); err != nil || i.Size() > 1<<20 {
		return nil
	}
	b, _ := os.ReadFile(path)
	return bytes.TrimPrefix(b, []byte("\ufeff"))
}

// here is this program's folder; the other parts of the setup live beside it.
func here() string {
	exe, err := os.Executable()
	if err != nil {
		return "."
	}
	return filepath.Dir(exe)
}
func beside(parts ...string) string {
	return filepath.Join(append([]string{filepath.Dir(here())}, parts...)...)
}
func data(name string) string { return filepath.Join(here(), "data", name) }

type settings struct {
	Hide      bool     `json:"hide"`
	Bar       bool     `json:"bar"`            // Duskgrass's bar in place of the Windows taskbar; off until the person turns it on
	Pins      []string `json:"pins,omitempty"` // programs that stay on the bar, open or not
	StartKey  bool     `json:"startKey"`       // the Windows key opens Duskgrass; off until the person turns it on
	Tray      bool     `json:"tray"`           // the small icons of other programs on the bar
	Plain     bool     `json:"plain"`          // no small surprises on the field
	NoOffers  bool     `json:"noOffers"`       // no help offered without being asked
	NoYear    bool     `json:"noYear"`         // the days are not written down
	NoUpdates bool     `json:"noUpdates"`      // no looking for a newer release
	NoLearn   bool     `json:"noLearn"`        // nothing is learned from how the person uses it
	// the other records in keptRecords, each on unless switched off
	NoSlowed   bool `json:"noSlowed"`
	NoChanged  bool `json:"noChanged"`
	NoHistory  bool `json:"noHistory"`
	Versions   bool `json:"versions"` // earlier versions of files are kept; off until the person turns it on
	NoVersions bool `json:"noVersions"`
	NoMisses   bool `json:"noMisses"`
	NoWaiting  bool `json:"noWaiting"`
	NoStudy    bool `json:"noStudy"`
	NoHealth   bool `json:"noHealth"` // timings and errors are not written down
	NoSpent    bool `json:"noSpent"`
	Details    bool `json:"details"` // missing details are looked up on a few sites; off until the person turns it on
	// opt-in: off until the person says yes
	ShareUsage bool `json:"shareUsage"`
	NoLibrary  bool `json:"noLibrary"` // what is opened from the Library is not written down
	NoTests    bool `json:"noTests"`   // a corrected request is not offered to be kept as a test
}

// readSettings hides the details when the file is damaged: showing them by mistake is worse.
func readSettings() settings {
	b, err := os.ReadFile(data("settings.json"))
	if os.IsNotExist(err) {
		return settings{}
	}
	var s settings
	if err != nil || json.Unmarshal(b, &s) != nil {
		return settings{Hide: true}
	}
	return s
}

// firstDay is true where no choice has ever been saved. A test copy never counts as new.
func firstDay() bool {
	_, err := os.Stat(data("settings.json"))
	return apart == "" && os.IsNotExist(err)
}
func (s settings) save() error {
	if apart != "" { // a test leaves the person's choices alone
		return nil
	}
	b, _ := json.Marshal(s)
	return writeFile(data("settings.json"), b)
}

// writeFile replaces a file whole, so a crash never leaves half of one.
func writeFile(path string, b []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	if err := os.WriteFile(path+".new", b, 0o600); err != nil {
		return err
	}
	return os.Rename(path+".new", path)
}

// briefs gives the files of one kind that the morning brief has saved in the person's Drive, oldest first. Its folder
// still has the old name until the brief writes under the new one, so both are looked in.
func briefs(cloud *Drive, pattern string) (m []string) {
	for _, dir := range []string{"Duskgrass", "Field"} {
		found, _ := filepath.Glob(cloud.Letter + `:\My Drive\` + dir + `\` + pattern)
		m = append(m, found...)
	}
	slices.SortStableFunc(m, func(a, b string) int { return strings.Compare(filepath.Base(a), filepath.Base(b)) }) // the date is in the name
	return m
}

// day is the newest of the day's files: the ones the morning brief saves in the person's own Drive, and the one kept here.
func day(cloud *Drive) json.RawMessage {
	files := []string{data("day.json")}
	if cloud != nil {
		if m := briefs(cloud, "day-????-??-??.json"); len(m) > 0 {
			files = append(files, m[len(m)-1]) // sorted by name, so by date
		}
	}
	var best json.RawMessage
	var when time.Time
	for _, f := range files {
		b := small(f)
		var d struct{ Written time.Time }
		if json.Unmarshal(b, &d) == nil && d.Written.After(when) {
			best, when = b, d.Written
		}
	}
	return best
}

// briefFile is the newest whole morning brief, written beside the day's files as text; empty when there is none.
func briefFile(cloud *Drive) string {
	if cloud == nil {
		return ""
	}
	m := briefs(cloud, "brief-????-??-??.md")
	if len(m) == 0 {
		return ""
	}
	return m[len(m)-1]
}

// briefDay is the day in its name.
func briefDay(path string) string {
	return strings.TrimSuffix(strings.TrimPrefix(filepath.Base(path), "brief-"), ".md")
}

// Network is the list of accounts and how they link, kept on this PC by data\digital-map.json.
type Network struct {
	Updated  string `json:"updated"`
	Accounts []struct {
		ID      string  `json:"id"`
		Name    string  `json:"name"`
		Group   string  `json:"group"`
		Purpose string  `json:"purpose"`
		Status  string  `json:"status"`
		Note    string  `json:"note"`
		Checked *string `json:"last_checked"`
		URL     *string `json:"settings_url"`
	} `json:"accounts"`
	Links []struct {
		From string `json:"from"`
		To   string `json:"to"`
		Why  string `json:"why"`
	} `json:"links"`
}
type Counts struct {
	Accounts int `json:"accounts"`
	Links    int `json:"links"`
	Needs    int `json:"needs"`
}

func network() *Network {
	n := &Network{}
	if json.Unmarshal(small(data("digital-map.json")), n) != nil || len(n.Accounts) == 0 {
		return nil
	}
	return n
}
func (n *Network) counts() *Counts {
	if n == nil {
		return nil
	}
	c := &Counts{Accounts: len(n.Accounts), Links: len(n.Links)}
	for _, a := range n.Accounts {
		if a.Status == "needs_you" {
			c.Needs++
		}
	}
	return c
}
func (n *Network) settings() (urls []string) {
	if n != nil {
		for _, a := range n.Accounts {
			if a.URL != nil {
				urls = append(urls, *a.URL)
			}
		}
	}
	return
}

// ini reads modes.ini: section, then name, then value. The order of the sections is kept.
func ini() (order []string, all map[string]map[string]string) {
	all = map[string]map[string]string{}
	var now map[string]string
	for _, l := range strings.Split(string(small(beside("modes", "modes.ini"))), "\n") {
		l = strings.TrimSpace(l)
		if strings.HasPrefix(l, "[") && strings.HasSuffix(l, "]") {
			n := l[1 : len(l)-1]
			now = map[string]string{}
			all[n] = now
			order = append(order, n)
		} else if k, v, ok := strings.Cut(l, "="); ok && now != nil && !strings.HasPrefix(l, ";") {
			now[strings.TrimSpace(k)] = strings.TrimSpace(v)
		}
	}
	return
}

// Modes for one game belong with that game, and the wind-down starts by itself.
var notInRow = map[string]bool{"Settings": true, "Apps": true, "Siege": true, "CS2": true, "PathOfExile": true, "WindDown": true}

func modes() []Mode {
	out := []Mode{}
	if !exists(beside("modes", "ModeSwitch.exe")) {
		return out
	}
	_, now, _ := strings.Cut(strings.TrimSpace(string(small(beside("modes", "state.txt")))), " ")
	order, all := ini()
	for _, n := range order {
		if notInRow[n] {
			continue
		}
		about := []string{}
		for _, a := range strings.Split(all[n]["apps"], "|") {
			if a, _, ok := strings.Cut(a, ":"); ok {
				about = append(about, strings.TrimSpace(a))
			}
		}
		if e := all[n]["eq"]; e != "" {
			about = append(about, e+" sound")
		}
		out = append(out, Mode{n, strings.EqualFold(n, now), strings.Join(about, ", ")})
	}
	return out
}

func appCommands() (names []string, cmd map[string]string) {
	_, all := ini()
	cmd = all["Apps"]
	names = []string{}
	for _, l := range strings.Split(string(small(beside("modes", "modes.ini"))), "\n") { // in the file's order
		if k, _, ok := strings.Cut(l, "="); ok && cmd[strings.TrimSpace(k)] != "" {
			names = append(names, strings.TrimSpace(k))
		}
	}
	return
}

var vdfRe = regexp.MustCompile(`"([^"]+)"\s+"([^"]*)"`)

func vdf(path string) map[string][]string {
	m := map[string][]string{}
	for _, x := range vdfRe.FindAllStringSubmatch(string(small(path)), -1) {
		m[x[1]] = append(m[x[1]], strings.ReplaceAll(x[2], `\\`, `\`))
	}
	return m
}
func first(v []string) string {
	if len(v) == 0 {
		return ""
	}
	return v[0]
}

var digits = regexp.MustCompile(`^[0-9]{1,10}$`)

func games() []Game {
	out := []Game{}
	steam := regStr(registry.CURRENT_USER, `Software\Valve\Steam`, "SteamPath")
	if steam == "" {
		return out
	}
	for _, lib := range vdf(filepath.Join(filepath.Clean(steam), `steamapps\libraryfolders.vdf`))["path"] {
		files, _ := filepath.Glob(filepath.Join(lib, `steamapps\appmanifest_*.acf`))
		for _, f := range files {
			m := vdf(f)
			n, id := first(m["name"]), first(m["appid"])
			size, _ := strconv.ParseUint(first(m["SizeOnDisk"]), 10, 64)
			if n != "" && digits.MatchString(id) && !strings.Contains(n, "Redistributable") {
				played, _ := strconv.ParseInt(first(m["LastPlayed"]), 10, 64)
				out = append(out, Game{id, n, size, played})
			}
		}
	}
	return out
}

// drives lists what holds files. One that does not answer within two seconds is left out this time.
func drives() []Drive {
	mask, _ := windows.GetLogicalDrives()
	got := make([]chan *Drive, 0, 8)
	for i := 0; i < 26; i++ {
		if mask>>i&1 == 0 {
			continue
		}
		ch := make(chan *Drive, 1)
		got = append(got, ch)
		go func(l string) { ch <- readDrive(l) }(string(rune('A' + i)))
	}
	out := []Drive{}
	late := time.After(2 * time.Second)
	for _, ch := range got {
		select {
		case d := <-ch:
			if d != nil {
				out = append(out, *d)
			}
		case <-late:
			return ownSpace(out)
		}
	}
	return ownSpace(out)
}

// ownSpace drops Google Drive's space when it is really the size of the disk it keeps its copies on, which is what it reports when it gives no storage limit.
func ownSpace(ds []Drive) []Drive {
	c := cloudDrive(ds)
	for _, d := range ds {
		if c != nil && !d.cloud && d.Size == c.Size {
			c.Free, c.Size = 0, 0
			break
		}
	}
	return ds
}
func readDrive(l string) *Drive {
	root := u16(l + `:\`)
	if windows.GetDriveType(root) == windows.DRIVE_CDROM { // a disc is full by nature, and an empty drive is no disk
		return nil
	}
	d := &Drive{Letter: l}
	label := make([]uint16, 261)
	if windows.GetVolumeInformation(root, &label[0], 261, nil, nil, nil, nil, 0) != nil {
		return nil
	}
	d.Label = windows.UTF16ToString(label)
	var avail uint64
	if windows.GetDiskFreeSpaceEx(root, &avail, &d.Size, &d.Free) != nil || d.Size == 0 {
		return nil
	}
	dev := make([]uint16, 512)
	windows.QueryDosDevice(u16(l+":"), &dev[0], 512)
	if !strings.HasPrefix(windows.UTF16ToString(dev), `\Device\HarddiskVolume`) {
		d.cloud = exists(l + `:\My Drive`)
	}
	return d
}

func notesFolder(d *Drive) string {
	if d == nil {
		return ""
	}
	return profile().Root(d.Letter + `:\My Drive`)
}

/* ---------- what moves, read only while someone looks ---------- */

type PC struct {
	CPU    float64 `json:"cpu"`
	Used   uint64  `json:"used"`
	Total  uint64  `json:"total"`
	GPU    *GPU    `json:"gpu"`
	Drives []Drive `json:"drives"`
}
type GPU struct {
	Load  uint32 `json:"load"`
	Temp  uint32 `json:"temp"`
	Used  uint64 `json:"used"`
	Total uint64 `json:"total"`
}

type cpuMeter struct{ idle, all uint64 }

// read gives how busy the processor was since the last call; the first call only starts the count.
func (c *cpuMeter) read() float64 {
	var i, k, u windows.Filetime
	call(kernel32.NewProc("GetSystemTimes"), uintptr(unsafe.Pointer(&i)), uintptr(unsafe.Pointer(&k)), uintptr(unsafe.Pointer(&u)))
	n := func(f windows.Filetime) uint64 { return uint64(f.HighDateTime)<<32 | uint64(f.LowDateTime) }
	idle, all := n(i), n(k)+n(u) // kernel time includes idle time
	di, da := idle-c.idle, all-c.all
	had := c.all != 0
	c.idle, c.all = idle, all
	if !had || da == 0 || di > da {
		return 0
	}
	return 100 * float64(da-di) / float64(da)
}

func memory() (used, total uint64) {
	b := make([]byte, 64)
	b[0] = 64
	call(kernel32.NewProc("GlobalMemoryStatusEx"), uintptr(unsafe.Pointer(&b[0])))
	total = at[uint64](b, 8)
	return total - at[uint64](b, 16), total
}

type nvml struct {
	dev uintptr
	ok  bool
}

func nv(name string, a ...uintptr) bool {
	r, ok := call(nvmlDLL.NewProc(name), a...)
	return ok && r == 0
}
func newNVML() *nvml {
	g := &nvml{}
	g.ok = nvmlDLL.Load() == nil && nv("nvmlInit_v2") && nv("nvmlDeviceGetHandleByIndex_v2", 0, uintptr(unsafe.Pointer(&g.dev)))
	return g
}

// close gives back the 20 MB that NVIDIA's library takes.
func (g *nvml) close() {
	nv("nvmlShutdown")
	if nvmlDLL.Load() == nil {
		windows.FreeLibrary(windows.Handle(nvmlDLL.Handle()))
	}
	nvmlDLL = windows.NewLazySystemDLL("nvml.dll")
}
func (g *nvml) read() *GPU {
	var u [2]uint32
	var m [3]uint64
	o := &GPU{}
	if !g.ok || !nv("nvmlDeviceGetUtilizationRates", g.dev, uintptr(unsafe.Pointer(&u[0]))) || !nv("nvmlDeviceGetMemoryInfo", g.dev, uintptr(unsafe.Pointer(&m[0]))) || !nv("nvmlDeviceGetTemperature", g.dev, 0, uintptr(unsafe.Pointer(&o.Temp))) {
		return nil
	}
	o.Load, o.Total, o.Used = u[0], m[0], m[2]
	return o
}

func regStr(k registry.Key, path, name string) string {
	h, err := registry.OpenKey(k, path, registry.QUERY_VALUE)
	if err != nil {
		return ""
	}
	defer h.Close()
	s, _, _ := h.GetStringValue(name)
	return strings.TrimSpace(s)
}
