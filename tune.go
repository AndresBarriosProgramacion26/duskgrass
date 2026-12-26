//go:build windows

package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
	"unsafe"

	"field/inuse"
	"field/part"
	"field/tune"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

/* The everyday pages of Windows' Settings, inside Duskgrass: mouse, keyboard, looks, games and adverts (package tune), the
   time zone, and who may use the camera, the microphone and the location. All of it is the signed-in person's own, so
   nothing asks for an administrator. How a setting was before is written down first, and Changes to this PC puts it back. */

var _ = plugIn(piece{
	Part: part.Part{ID: "tune", Name: "Windows' own settings", About: "Mouse, keyboard, looks, time zone, and who may use the camera and microphone", Slot: part.Feature, Touches: &part.Touches{Run: []string{"tzutil.exe"}}},
	actions: func() []action {
		return []action{
			{id: "tune", words: "change how this PC's mouse, keyboard, windows or games behave. Name is one of these and what to set it to, such as mouse-speed 12 or dark on: " + tune.Names(), do: plain(tuneTo)},
			{id: "tune-back", private: true, do: plain(tuneBack)},
			{id: "time-zone", words: "set this PC's time zone, such as after travelling. Name is a city or country, or the zone", do: plain(setZone)},
			{id: "may-use", private: true, do: plain(setMayUse)}, // the page only: who may listen and look is the person's to say
		}
	},
	routes: func(_ *hub, handle func(string, http.HandlerFunc), hidden func(http.ResponseWriter) bool, give func(http.ResponseWriter, any, error)) {
		handle("GET /tune", func(w http.ResponseWriter, r *http.Request) { give(w, tunedNow(), nil) })
		handle("GET /zones", func(w http.ResponseWriter, r *http.Request) {
			l := tune.Search(zones(), r.URL.Query().Get("q"))
			give(w, l[:min(len(l), 6)], nil)
		})
		handle("GET /mayuse", func(w http.ResponseWriter, r *http.Request) {
			if !hidden(w) { // it names programs and when they were used
				give(w, mayUse(), nil)
			}
		})
	},
})

/* ---------- reading and writing ---------- */

// spi is how Windows is asked for a setting that it must also be told about, and told.
type spi struct {
	get, set uintptr
	inPlace  bool // the value goes where the size would, as Windows has it for some
}

var askedFor = map[string]spi{
	"mouse-speed": {0x70, 0x71, false},
	"mouse-lines": {0x68, 0x69, true},
	"key-delay":   {0x16, 0x17, true},
	"key-rate":    {0x0A, 0x0B, true},
}

// interrupters are Sticky, Filter and Toggle Keys: how to get and set each, and how large what Windows gives is.
var interrupters = [3]struct{ get, set, size uintptr }{{0x3A, 0x3B, 8}, {0x32, 0x33, 24}, {0x34, 0x35, 8}}

func readParam(what, n, p uintptr) bool {
	ok, found := call(user32.NewProc("SystemParametersInfoW"), what, n, p, 0)
	return found && ok != 0
}

func setParam(what, n, p uintptr) bool {
	const keep = 1 // also from the next sign-in on
	ok, found := call(user32.NewProc("SystemParametersInfoW"), what, n, p, keep)
	return found && ok != 0
}

func readReg(r tune.Reg) int {
	k, err := registry.OpenKey(registry.CURRENT_USER, r.Path, registry.QUERY_VALUE)
	if err != nil {
		return tune.Missing
	}
	defer k.Close()
	v, _, err := k.GetIntegerValue(r.Name)
	if err != nil {
		return tune.Missing
	}
	return int(v)
}

func writeReg(r tune.Reg, v int) bool {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, r.Path, registry.SET_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	if v == tune.Missing {
		err = k.DeleteValue(r.Name)
		return err == nil || errors.Is(err, registry.ErrNotExist)
	}
	return k.SetDWordValue(r.Name, uint32(v)) == nil
}

var snipping = tune.Reg{Path: `Control Panel\Keyboard`, Name: "PrintScreenKeyForSnippingEnabled"}

// rawOf reads the numbers behind a setting.
func rawOf(s *tune.Setting) ([]int, bool) {
	if len(s.Regs) > 0 {
		l := make([]int, len(s.Regs))
		for i, r := range s.Regs {
			l[i] = readReg(r)
		}
		return l, true
	}
	if a, ok := askedFor[s.ID]; ok {
		var v int32
		ok := readParam(a.get, 0, ptr(&v))
		return []int{int(v)}, ok
	}
	switch s.ID {
	case "mouse-acceleration":
		var v [3]int32
		ok := readParam(0x03, 0, ptr(&v))
		return []int{int(v[0]), int(v[1]), int(v[2])}, ok
	case "mouse-double":
		v, ok := call(user32.NewProc("GetDoubleClickTime"))
		return []int{int(v)}, ok
	case "mouse-left":
		v, ok := call(user32.NewProc("GetSystemMetrics"), 23)
		return []int{int(v)}, ok
	case "animations":
		v := [2]uint32{8}
		ok := readParam(0x48, 8, ptr(&v))
		return []int{int(min(v[1], 1))}, ok
	case "print-screen":
		ours := 0
		if exists(printScreenFile()) {
			ours = 1
		}
		return []int{readReg(snipping), ours}, true
	case "key-interrupt":
		l := []int{}
		for _, t := range interrupters {
			v := [6]uint32{uint32(t.size)}
			if !readParam(t.get, t.size, ptr(&v)) {
				return nil, false
			}
			l = append(l, int(v[1]))
		}
		return l, true
	}
	return nil, false
}

func writeRaw(s *tune.Setting, raw []int) bool {
	if len(s.Regs) > 0 {
		done := true
		for i, r := range s.Regs {
			done = writeReg(r, raw[i]) && done
		}
		return done
	}
	if a, ok := askedFor[s.ID]; ok {
		if a.inPlace {
			return setParam(a.set, uintptr(raw[0]), 0)
		}
		return setParam(a.set, 0, uintptr(raw[0]))
	}
	switch s.ID {
	case "mouse-acceleration":
		v := [3]int32{int32(raw[0]), int32(raw[1]), int32(raw[2])}
		return setParam(0x04, 0, ptr(&v))
	case "mouse-double":
		return setParam(0x20, uintptr(raw[0]), 0)
	case "mouse-left":
		return setParam(0x21, uintptr(raw[0]), 0)
	case "animations":
		v := [2]uint32{8, uint32(raw[0])}
		return setParam(0x49, 8, ptr(&v))
	case "print-screen": // the key itself changes hands in takeKeys
		if raw[1] == 1 {
			if writeFile(printScreenFile(), []byte("1")) != nil {
				return false
			}
		} else if err := os.Remove(printScreenFile()); err != nil && !os.IsNotExist(err) {
			return false
		}
		return writeReg(snipping, raw[0])
	case "key-interrupt":
		done := true
		for i, t := range interrupters {
			v := [6]uint32{uint32(t.size)}
			if !readParam(t.get, t.size, ptr(&v)) {
				return false
			}
			if v[1] != uint32(raw[i]) {
				v[1] = uint32(raw[i])
				done = setParam(t.set, t.size, ptr(&v)) && done
			}
		}
		return done
	}
	return false
}

// tellAll lets open programs know that a setting has changed, so they follow at once. One that hangs is not waited for.
func tellAll() {
	go func() {
		what := u16("ImmersiveColorSet") // the word they listen for when it is about colours; others read everything again
		var got uintptr
		call(user32.NewProc("SendMessageTimeoutW"), 0xFFFF, 0x1A, 0, uintptr(unsafe.Pointer(what)), 2, 200, ptr(&got))
	}()
}

/* ---------- changing one, and the way back ---------- */

var tuning sync.Mutex // one change at a time, and the note with it

func tuneFile() string { return data("tune.json") }

func tuneNote() tune.Note {
	n := tune.Note{}
	json.Unmarshal(small(tuneFile()), &n)
	return n
}

var errKept = errors.New("Windows did not let that be changed")

func putRaw(s *tune.Setting, raw []int) error {
	was, ok := rawOf(s)
	if !ok {
		return errors.New("Windows does not say how that is now, so nothing was changed")
	}
	if len(was) != len(raw) {
		return errKept
	}
	if apart != "" {
		return errTest
	}
	n := tuneNote()
	n.Keep(s.ID, was, raw)
	b, _ := json.Marshal(n)
	if writeFile(tuneFile(), b) != nil {
		return errors.New("How it was can't be written down, so nothing was changed")
	}
	done := writeRaw(s, raw)
	tellAll()
	if now, ok := rawOf(s); !done || !ok || !slices.Equal(now, raw) {
		return errKept
	}
	return nil
}

func tuneTo(name string) error {
	tuning.Lock()
	defer tuning.Unlock()
	s, v, err := tune.Read(name, func(s *tune.Setting) (int, bool) {
		raw, ok := rawOf(s)
		if !ok {
			return 0, false
		}
		return s.Value(raw), true
	})
	if err != nil {
		return err
	}
	raw, ok := rawOf(s)
	if !ok {
		return errors.New("Windows does not say how that is now, so nothing was changed")
	}
	if s.Value(raw) == v {
		return nil
	}
	return putRaw(s, s.Raw(v, raw))
}

// tuneWayBack keeps a setting as it was before the box changed it, so Undo there puts back that and nothing older.
func tuneWayBack(_ *hub, name string) func() func() error {
	s, _, err := tune.Read(name, func(s *tune.Setting) (int, bool) {
		raw, ok := rawOf(s)
		if !ok {
			return 0, false
		}
		return s.Value(raw), true
	})
	if err != nil {
		return nil
	}
	was, ok := rawOf(s)
	if !ok {
		return nil
	}
	return func() func() error {
		now, ok := rawOf(s)
		if !ok || s.Value(now) == s.Value(was) {
			return nil
		}
		left := s.Value(now)
		return func() error {
			tuning.Lock()
			defer tuning.Unlock()
			if cur, ok := rawOf(s); ok && s.Value(cur) != left {
				return errMoved
			}
			return putRaw(s, was)
		}
	}
}

func tuneBack(id string) error {
	tuning.Lock()
	defer tuning.Unlock()
	s, was := tune.Find(id), tuneNote()[id]
	if s == nil || was == nil {
		return errors.New("That is as it was")
	}
	return putRaw(s, was)
}

/* ---------- the time zone ---------- */

const zonesAt = `SOFTWARE\Microsoft\Windows NT\CurrentVersion\Time Zones`

func zones() (l []tune.Zone) {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, zonesAt, registry.ENUMERATE_SUB_KEYS)
	if err != nil {
		return nil
	}
	defer k.Close()
	ids, _ := k.ReadSubKeyNames(-1)
	for _, id := range ids {
		if name := regStr(registry.LOCAL_MACHINE, zonesAt+`\`+id, "Display"); name != "" {
			l = append(l, tune.Zone{ID: id, Name: name})
		}
	}
	return l
}

func zoneNow() tune.Zone {
	id := regStr(registry.LOCAL_MACHINE, `SYSTEM\CurrentControlSet\Control\TimeZoneInformation`, "TimeZoneKeyName")
	id, _, _ = strings.Cut(id, "\x00")
	z := tune.Zone{ID: id, Name: regStr(registry.LOCAL_MACHINE, zonesAt+`\`+id, "Display")}
	if id == "" || z.Name == "" {
		z.Name = id
	}
	return z
}

func setZone(name string) error {
	all := zones()
	i := slices.IndexFunc(all, func(z tune.Zone) bool { return strings.EqualFold(z.ID, strings.TrimSpace(name)) })
	if i < 0 {
		found := tune.Search(all, name)
		switch len(found) {
		case 0:
			return errors.New("Windows has no time zone with that name. Try the nearest large city")
		case 1:
			i = slices.Index(all, found[0])
		default:
			return errors.New("Several time zones fit that. Choose one under Everyday settings, in Settings")
		}
	}
	if all[i].ID == zoneNow().ID {
		return nil
	}
	if apart != "" {
		return errTest
	}
	c := exec.Command(filepath.Join(whoAmI().WinDir, `System32\tzutil.exe`), "/s", all[i].ID)
	c.SysProcAttr = &windows.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
	if c.Run() != nil || zoneNow().ID != all[i].ID {
		return errors.New("Windows did not let the time zone be changed")
	}
	readClockAgain()
	return nil
}

/* ---------- what the page shows ---------- */

type tuned struct {
	tune.Setting
	Now   int    `json:"now"`
	Words string `json:"words"`         // the value, when it is none of the choices
	Was   string `json:"was,omitempty"` // how it was before Duskgrass changed it
}

func tunedNow() map[string]any {
	tuning.Lock()
	defer tuning.Unlock()
	note, l := tuneNote(), []tuned{}
	for i := range tune.All {
		s := &tune.All[i]
		raw, ok := rawOf(s)
		if !ok {
			continue // this Windows does not have it
		}
		t := tuned{Setting: *s, Now: s.Value(raw)}
		t.Words = s.Words(t.Now)
		if was := note[s.ID]; len(was) == len(raw) && !slices.Equal(was, raw) {
			t.Was = s.Words(s.Value(was))
		}
		l = append(l, t)
	}
	return map[string]any{"list": l, "zone": zoneNow()}
}

/* ---------- who may use what ---------- */

const consent = `Software\Microsoft\Windows\CurrentVersion\CapabilityAccessManager\ConsentStore\`

var senses = []struct{ id, name string }{{"webcam", "Camera"}, {"microphone", "Microphone"}, {"location", "Location"}}

type mayApp struct {
	Key  string    `json:"key"`
	Name string    `json:"name"`
	On   bool      `json:"on"`
	Last time.Time `json:"last,omitzero"`
}

type sense struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Whole    bool     `json:"whole"` // switched off for everybody on this PC, which only Windows can change
	On       bool     `json:"on"`
	Apps     []mayApp `json:"apps"`     // from the Store, each with its own switch
	Others   bool     `json:"others"`   // all other programs, which Windows has one switch for
	Programs []mayApp `json:"programs"` // those that have used it
}

func mayHave(k registry.Key, path string) bool { return regStr(k, path, "Value") != "Deny" }

func mayUse() []sense {
	l := []sense{}
	for _, s := range senses {
		at := consent + s.id
		v := sense{ID: s.id, Name: s.name, Whole: !mayHave(registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\Windows\CurrentVersion\CapabilityAccessManager\ConsentStore\`+s.id),
			On: mayHave(registry.CURRENT_USER, at), Others: mayHave(registry.CURRENT_USER, at+`\NonPackaged`), Apps: []mayApp{}, Programs: []mayApp{}}
		for _, key := range keysUnder(at) {
			if key != "NonPackaged" {
				v.Apps = append(v.Apps, mayApp{key, inuse.Name(key), mayHave(registry.CURRENT_USER, at+`\`+key), lastUse(at + `\` + key)})
			}
		}
		for _, key := range keysUnder(at + `\NonPackaged`) {
			if last := lastUse(at + `\NonPackaged\` + key); !last.IsZero() {
				v.Programs = append(v.Programs, mayApp{key, inuse.Name(key), v.Others, last})
			}
		}
		newest := func(a, b mayApp) int { return b.Last.Compare(a.Last) }
		slices.SortStableFunc(v.Apps, newest)
		slices.SortStableFunc(v.Programs, newest)
		l = append(l, v)
	}
	return l
}

func keysUnder(path string) []string {
	k, err := registry.OpenKey(registry.CURRENT_USER, path, registry.ENUMERATE_SUB_KEYS)
	if err != nil {
		return nil
	}
	defer k.Close()
	l, _ := k.ReadSubKeyNames(-1)
	return l
}

func lastUse(path string) time.Time {
	k, err := registry.OpenKey(registry.CURRENT_USER, path, registry.QUERY_VALUE)
	if err != nil {
		return time.Time{}
	}
	defer k.Close()
	v, _, _ := k.GetIntegerValue("LastUsedTimeStart")
	if v == 0 {
		return time.Time{}
	}
	return time.UnixMilli(int64(v)/10000 - 11644473600000)
}

// setMayUse takes webcam|on, webcam|others|off, or webcam|app|<its key>|off.
func setMayUse(name string) error {
	p := strings.Split(name, "|")
	if len(p) < 2 || !slices.ContainsFunc(senses, func(s struct{ id, name string }) bool { return s.id == p[0] }) {
		return errUnknown
	}
	to, path := p[len(p)-1], consent+p[0]
	switch {
	case len(p) == 2:
	case len(p) == 3 && p[1] == "others":
		path += `\NonPackaged`
	case len(p) == 4 && p[1] == "app" && p[2] != "NonPackaged" && slices.Contains(keysUnder(path), p[2]):
		path += `\` + p[2]
	default:
		return errUnknown
	}
	value, ok := map[string]string{"on": "Allow", "off": "Deny"}[to]
	if !ok {
		return errUnknown
	}
	if apart != "" {
		return errTest
	}
	k, _, err := registry.CreateKey(registry.CURRENT_USER, path, registry.SET_VALUE)
	if err != nil {
		return errKept
	}
	defer k.Close()
	if k.SetStringValue("Value", value) != nil {
		return errKept
	}
	return nil
}

// readClockAgain makes times shown from here on follow the zone just chosen. Go reads the zone once, at the start, so
// without this they stay in the old one until Duskgrass is started again. The clock's own changes within the new zone,
// for summer time, follow at the next start.
func readClockAgain() {
	var z windows.Timezoneinformation
	state, err := windows.GetTimeZoneInformation(&z)
	if err != nil {
		return
	}
	bias := z.Bias + z.StandardBias
	if state == windows.TIME_ZONE_ID_DAYLIGHT {
		bias = z.Bias + z.DaylightBias
	}
	time.Local = time.FixedZone("Local", int(-bias)*60)
}
