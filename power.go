//go:build windows

package main

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"field/yes"

	"golang.org/x/sys/windows"
)

/* Locking, sleeping and ending the day, when the PC rests by itself, and the picture on each screen. */

var errTest = errors.New("Not in a test")

func lockPC(string) error {
	if apart != "" {
		return errTest
	}
	if r, _ := call(user32.NewProc("LockWorkStation")); r == 0 {
		return errors.New("Windows did not lock")
	}
	return nil
}

var powrprof = windows.NewLazySystemDLL("powrprof.dll")

func sleepPC(string) error {
	if apart != "" {
		return errTest
	}
	go func() { // it only comes back once the PC wakes up
		time.Sleep(300 * time.Millisecond)
		call(powrprof.NewProc("SetSuspendState"), 0, 0, 0)
	}()
	return nil
}

// leavePlan restarts, shuts down or signs out. Programs are asked to close, never forced, so one with unsaved work can stop it.
func leavePlan(flag, title, button string) func(*hub, string) (yes.Question, func() error, error) {
	return func(h *hub, _ string) (yes.Question, func() error, error) {
		q := yes.Question{Title: title, Yes: button, Lines: []string{"Every program is asked to close first. One with unsaved work can still stop it"}}
		open := []string{}
		for _, w := range openWindows() {
			if w.App != "" && !slices.Contains(open, w.App) {
				open = append(open, w.App)
			}
		}
		if n := len(open); n > 5 {
			open = append(open[:4], fmt.Sprint(n-4)+" more")
		}
		if len(open) > 0 {
			q.Lines = append([]string{"Open now: " + strings.Join(open, ", ")}, q.Lines...)
		}
		jobs.Lock()
		if slices.ContainsFunc(jobs.list, func(j *job) bool { return j.State == "runs" }) {
			q.Lines = append(q.Lines, "Duskgrass is still working on something, and that would stop")
		}
		jobs.Unlock()
		return q, func() error {
			if apart != "" {
				return errTest
			}
			args := []string{flag}
			if flag != "/l" {
				args = append(args, "/t", "0")
			}
			h.send("leaving", map[string]string{"what": map[string]string{"/r": "restart", "/s": "shut-down", "/l": "sign-out"}[flag]})
			time.Sleep(1500 * time.Millisecond) // long enough to be seen before Windows takes the screen
			c := exec.Command(filepath.Join(whoAmI().WinDir, `System32\shutdown.exe`), args...)
			c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW} // no black box between Good night and Windows' own screen
			if c.Start() != nil {
				return errors.New("shutdown.exe could not start")
			}
			go c.Wait()
			return nil
		}, nil
	}
}

/* ---------- when it rests by itself ---------- */

func guid(s string) *windows.GUID { g, _ := windows.GUIDFromString(s); return &g }

var rests = map[string][2]*windows.GUID{ // the group and the setting, as Windows numbers them
	"screen": {guid("{7516b95f-f776-4464-8c53-06167f40cc99}"), guid("{3c0bc021-c8a8-4e07-a973-6b14cbcb2b7e}")},
	"sleep":  {guid("{238c9fa8-0aad-41ed-83f4-97be242c8f20}"), guid("{29f6c1db-86da-48c5-9fdb-f2b67b1f44da}")},
}

var restMinutes = []int{0, 5, 10, 15, 30, 60, 120, 180}

type powerPlan struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	On   bool   `json:"on"`
}

// Power is what the page shows.
type Power struct {
	Plans   []powerPlan    `json:"plans"`
	Rest    map[string]int `json:"rest"` // minutes until the screen goes off and until the PC sleeps; 0 is never
	Screens []Screen       `json:"screens"`
	Awake   awakeView      `json:"awake"`
}

func activePlan() (g windows.GUID, ok bool) {
	var p *windows.GUID
	if r, found := call(powrprof.NewProc("PowerGetActiveScheme"), 0, uintptr(unsafe.Pointer(&p))); !found || r != 0 || p == nil {
		return g, false
	}
	g = *p
	windows.LocalFree(windows.Handle(unsafe.Pointer(p)))
	return g, true
}

func power() Power {
	p := Power{Plans: []powerPlan{}, Rest: map[string]int{}, Screens: screens()}
	now, ok := activePlan()
	if !ok {
		return p
	}
	for i := range uintptr(30) {
		var g windows.GUID
		size := uint32(16)
		if r, ok := call(powrprof.NewProc("PowerEnumerate"), 0, 0, 0, 16, i, ptr(&g), ptr(&size)); !ok || r != 0 {
			break
		}
		b := make([]uint16, 256)
		size = 512
		if r, ok := call(powrprof.NewProc("PowerReadFriendlyName"), 0, ptr(&g), 0, 0, uintptr(unsafe.Pointer(&b[0])), ptr(&size)); ok && r == 0 {
			p.Plans = append(p.Plans, powerPlan{g.String(), windows.UTF16ToString(b), g == now})
		}
	}
	for name, s := range rests {
		var v uint32
		if r, ok := call(powrprof.NewProc("PowerReadACValueIndex"), 0, ptr(&now), ptr(s[0]), ptr(s[1]), ptr(&v)); ok && r == 0 {
			p.Rest[name] = int(v+59) / 60
		}
	}
	return p
}

// setPower takes plan|number of a plan, or screen|minutes, or sleep|minutes.
func setPower(name string) error {
	what, to, _ := strings.Cut(name, "|")
	now, ok := activePlan()
	if !ok {
		return errors.New("Windows did not answer about its power settings")
	}
	if what == "plan" {
		if !slices.ContainsFunc(power().Plans, func(p powerPlan) bool { return p.ID == to }) {
			return errUnknown
		}
		now = *guid(to)
	} else {
		s, known := rests[what]
		n, err := strconv.Atoi(to)
		if !known || err != nil || !slices.Contains(restMinutes, n) {
			return errUnknown
		}
		if apart != "" {
			return errTest
		}
		if r, ok := call(powrprof.NewProc("PowerWriteACValueIndex"), 0, ptr(&now), ptr(s[0]), ptr(s[1]), uintptr(n*60)); !ok || r != 0 {
			return errors.New("Windows did not let that be changed")
		}
	}
	if apart != "" {
		return errTest
	}
	if r, ok := call(powrprof.NewProc("PowerSetActiveScheme"), 0, ptr(&now)); !ok || r != 0 { // this also makes a changed time count
		return errors.New("Windows did not let that be changed")
	}
	return nil
}

/* ---------- the picture on each screen ---------- */

// Screen is one screen with the sizes and speeds it can show.
type Screen struct {
	ID    int       `json:"id"`
	Main  bool      `json:"main"`
	Now   Picture   `json:"now"`
	Best  Picture   `json:"best"`
	Modes []Picture `json:"modes"`
	path  [32]uint16
}

// Picture is one size of the picture and how often it is drawn in a second.
type Picture struct {
	W  uint32 `json:"w"`
	H  uint32 `json:"h"`
	Hz uint32 `json:"hz"`
}

func (m Picture) String() string { return fmt.Sprintf("%d × %d at %d Hz", m.W, m.H, m.Hz) }

type devMode struct {
	name                      [32]uint16
	spec, driver, size, extra uint16
	fields                    uint32
	x, y                      int32
	turn, fixed               uint32
	_                         [5]uint16
	form                      [32]uint16
	inch                      uint16
	bits, w, h, flags, hz     uint32
	_                         [8]uint32
}

func readMode(path *[32]uint16, n uint32) (m devMode, ok bool) {
	m.size = uint16(unsafe.Sizeof(m))
	r, found := call(user32.NewProc("EnumDisplaySettingsExW"), ptr(path), uintptr(n), ptr(&m), 0)
	return m, found && r != 0
}

const modeNow = 0xFFFFFFFF

func screens() []Screen {
	l := []Screen{}
	for i := range uintptr(16) {
		d := struct {
			size  uint32
			path  [32]uint16
			name  [128]uint16
			state uint32
			_     [256]uint16
		}{}
		d.size = uint32(unsafe.Sizeof(d))
		if r, ok := call(user32.NewProc("EnumDisplayDevicesW"), 0, i, ptr(&d), 0); !ok || r == 0 {
			break
		}
		if d.state&1 == 0 { // nothing is shown there
			continue
		}
		now, ok := readMode(&d.path, modeNow)
		if !ok {
			continue
		}
		s := Screen{ID: int(i) + 1, Main: d.state&4 != 0, Now: Picture{now.w, now.h, now.hz}, Modes: []Picture{}, path: d.path}
		for n := range uint32(4000) {
			m, ok := readMode(&d.path, n)
			if !ok {
				break
			}
			if x := (Picture{m.w, m.h, m.hz}); m.bits == now.bits && m.w >= 1024 && m.hz > 1 && !slices.Contains(s.Modes, x) {
				s.Modes = append(s.Modes, x)
			}
		}
		slices.SortFunc(s.Modes, func(a, b Picture) int {
			return cmp.Or(cmp.Compare(b.W*b.H, a.W*a.H), cmp.Compare(b.W, a.W), cmp.Compare(b.Hz, a.Hz))
		})
		s.Best = s.Now
		if len(s.Modes) > 0 {
			s.Best = s.Modes[0]
		}
		l = append(l, s)
	}
	return l
}

func (m *devMode) use(path *[32]uint16, flags uintptr) bool {
	r, ok := call(user32.NewProc("ChangeDisplaySettingsExW"), ptr(path), ptr(m), 0, flags, 0)
	return ok && r == 0
}

var changing sync.Mutex

// setScreen shows the new picture and keeps it only after a yes, so a screen that stays black comes back by itself.
func setScreen(name string) error {
	var id int
	var to Picture
	if n, err := fmt.Sscanf(name, "%d|%dx%d@%d", &id, &to.W, &to.H, &to.Hz); n != 4 || err != nil {
		return errUnknown
	}
	l := screens()
	i := slices.IndexFunc(l, func(s Screen) bool { return s.ID == id })
	if i < 0 || !slices.Contains(l[i].Modes, to) {
		return errUnknown
	}
	if apart != "" {
		return errTest
	}
	if !changing.TryLock() {
		return errors.New("Answer the question about the picture first")
	}
	path := l[i].path
	was, ok := readMode(&path, modeNow)
	next := was
	next.w, next.h, next.hz, next.fields = to.W, to.H, to.Hz, 0x80000|0x100000|0x400000
	const test, keep = 2, 1
	if !ok || !next.use(&path, test) || !next.use(&path, 0) {
		changing.Unlock()
		return errors.New("The screen can't show that")
	}
	go func() {
		defer changing.Unlock()
		ctx, stop := context.WithTimeout(context.Background(), 15*time.Second)
		defer stop()
		ok, _ := questions.Wait(ctx, yes.Question{Title: "Keep this picture?", Yes: "Keep it", Lines: []string{to.String(), "Without a yes it goes back by itself after 15 seconds"}})
		if !ok || !next.use(&path, keep) {
			was.use(&path, 0)
		}
	}()
	return nil
}

func powerRoutes(mux *http.ServeMux, give func(http.ResponseWriter, any, error)) {
	mux.HandleFunc("GET /power", func(w http.ResponseWriter, r *http.Request) {
		p := power()
		p.Awake = awakeNow()
		give(w, p, nil)
	})
}
