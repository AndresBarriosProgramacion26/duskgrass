//go:build windows

package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"runtime"
	"strings"
	"sync"
	"time"
	"unsafe"

	"field/phase"
	"field/quiet"

	"golang.org/x/sys/windows"
)

/* Quiet times. Duskgrass switches the same bell as Windows' own Do not disturb, so a notification still arrives and waits in
   Duskgrass's list; it only makes no sound and shows no banner. Windows has no documented way to do this. The numbers below are
   those that other open programs use (HalZheng/WinDndToggle, bitdisaster/windows-focus-assist). */

const (
	loudBell  = "Microsoft.QuietHoursProfile.Unrestricted"
	quietBell = "Microsoft.QuietHoursProfile.PriorityOnly"
)

var errBell = errors.New("Windows does not let Duskgrass quiet the notifications")

// inCOM runs f where Windows' objects can be used.
func inCOM(f func()) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if windows.CoInitializeEx(0, windows.COINIT_MULTITHREADED) == nil {
		defer windows.CoUninitialize()
	}
	f()
}

func withBell(f func(*object)) (ok bool) {
	inCOM(func() {
		maker, kind := guid("{F53321FA-34F8-4B7F-B9A3-361877CB94CF}"), guid("{6BFF4732-81EC-4FFB-AE67-B6C1BC29631F}")
		var o *object
		const itsOwnProgram = 4
		r, found := call(windows.NewLazySystemDLL("ole32.dll").NewProc("CoCreateInstance"), ptr(maker), 0, itsOwnProgram, ptr(kind), uintptr(unsafe.Pointer(&o)))
		if !found || int32(r) < 0 || o == nil {
			return
		}
		defer o.call(2)
		ok = true
		f(o)
	})
	return ok
}

// bell is how Windows treats notifications now; empty when it doesn't say. The tests put their own in its place.
var bell, ring = readBell, putBell

func readBell() (now string) {
	withBell(func(o *object) {
		var p *uint16
		if o.call(3, uintptr(unsafe.Pointer(&p))) && p != nil {
			now = windows.UTF16PtrToString(p)
			windows.CoTaskMemFree(unsafe.Pointer(p))
		}
	})
	return now
}

func setBell(to string) error {
	if apart != "" {
		return nil
	}
	if !ring(to) || bell() != to {
		return errBell
	}
	return nil
}

func putBell(to string) (done bool) {
	withBell(func(o *object) { done = o.call(4, uintptr(unsafe.Pointer(u16(to)))) })
	return done
}

var calm struct {
	sync.Mutex
	quiet.Plan
	bell     string // as it was at the last look
	read     time.Time
	declined bool // the person turned the bell back on during this call or focus time
}

// quietView is what the page and the bar show.
type quietView struct {
	Can   bool   `json:"can"`
	On    bool   `json:"on"`
	Until int64  `json:"until"` // 0 when it lasts until it is turned off
	Daily bool   `json:"daily"`
	For   string `json:"for,omitempty"` // quiet because of this: "your call" or "focus time"
	Holds bool   `json:"holds"`         // the waiting during calls and focus times is switched on
	From  string `json:"from"`
	To    string `json:"to"`
}

func quietNow() quietView { // with calm locked
	on, until := calm.Now(time.Now())
	v := quietView{Can: calm.bell != "", On: on || apart == "" && calm.bell != "" && calm.bell != loudBell, Daily: calm.Daily, From: calm.From, To: calm.To}
	if on && !until.IsZero() {
		v.Until = until.UnixMilli()
	}
	pc.Lock()
	v.Holds = !pc.off
	pc.Unlock()
	if p := phaseQuiet(); p != "" && !on && !calm.declined {
		v.On, v.For = true, p
	}
	return v
}

func saveQuiet() {
	if apart != "" { // a test leaves the person's choices alone
		return
	}
	b, _ := json.Marshal(calm.Plan)
	writeFile(data("quiet.json"), b)
}

// phaseQuiet names the call or focus time that wants the banners quiet, or "". Windows sees to a full screen itself, and
// while its own protection has something to say nothing is quieted.
func phaseQuiet() string {
	p := phaseNow()
	if p != phase.Call && p != phase.Focus || securityWaiting.Load() {
		return ""
	}
	return p.During()
}

// keepQuiet makes Windows follow the plan. What Windows had before comes back at the end, unless the person changed it meanwhile.
func keepQuiet() error { // with calm locked
	planned, _ := calm.Now(time.Now())
	if phaseQuiet() == "" {
		calm.declined = false
	}
	want := planned || phaseQuiet() != "" && !calm.declined && apart == "" // a test copy leaves the bell alone
	if !want && !calm.On && time.Since(calm.read) < time.Minute {          // nothing to do, so Windows is left alone
		return nil
	}
	if calm.bell, calm.read = bell(), time.Now(); calm.bell == "" {
		if want {
			return errBell
		}
		return nil
	}
	switch {
	case want && !calm.On:
		calm.On, calm.Was = true, calm.bell
		saveQuiet() // first, so that a crash can't leave the bell off for good
		if calm.bell == loudBell {
			if err := setBell(quietBell); err != nil {
				calm.On = false
				saveQuiet()
				return err
			}
			if apart == "" {
				calm.bell = quietBell
			}
		}
	case want && apart == "" && calm.bell == loudBell: // the person turned it off in Windows
		if planned { // a quiet time of the person's own ends too
			calm.Take("off", time.Now())
		}
		calm.declined = true
		calm.On = false
		saveQuiet()
	case !want && calm.On:
		return endQuiet()
	}
	return nil
}

func endQuiet() error { // with calm locked
	if !calm.On {
		return nil
	}
	if calm.Was == loudBell && bell() == quietBell {
		if err := setBell(loudBell); err != nil {
			return err
		}
	}
	calm.On, calm.Was = false, ""
	if apart == "" {
		calm.bell = bell()
	}
	saveQuiet()
	return nil
}

func loadQuiet() {
	calm.Lock()
	defer calm.Unlock()
	calm.From, calm.To = "22:00", "07:00"
	if b, err := os.ReadFile(data("quiet.json")); err == nil && apart == "" {
		json.Unmarshal(b, &calm.Plan)
	}
}

// tellQuiet keeps quiet time and sends it to the page when it is not what was last sent.
func (h *hub) tellQuiet(last quietView) quietView {
	calm.Lock()
	keepQuiet()
	v := quietNow()
	calm.Unlock()
	if v != last {
		h.send("quiet", v)
	}
	return v
}

func setQuiet(h *hub, words string) error {
	calm.Lock()
	defer calm.Unlock()
	was := calm.Plan
	calm.read = time.Time{} // look at once
	if w := strings.ToLower(strings.TrimSpace(words)); w == "wait on" || w == "wait off" {
		if err := setWaiting(w == "wait on"); err != nil {
			return errors.New("That choice could not be kept")
		}
		err := keepQuiet()
		h.send("quiet", quietNow())
		lookAtNotices()
		return err
	} else if w == "off" {
		calm.declined = true
	}
	if err := calm.Take(words, time.Now()); err != nil {
		return err
	}
	saveQuiet()
	err := keepQuiet()
	if on, _ := calm.Now(time.Now()); err == nil && !on && strings.EqualFold(strings.TrimSpace(words), "off") && calm.bell != loudBell { // it was on before Duskgrass had anything to do with it
		if err = setBell(loudBell); err == nil && apart == "" {
			calm.bell = loudBell
		}
	}
	if err != nil {
		on := calm.On
		calm.Plan, calm.On = was, on
		saveQuiet()
		return err
	}
	h.send("quiet", quietNow())
	return nil
}

// leaveQuiet puts the bell back when Duskgrass ends. The plan stays, and Duskgrass takes it up again when it starts.
func leaveQuiet() {
	calm.Lock()
	defer calm.Unlock()
	endQuiet()
}

func quietRoutes(mux *http.ServeMux, give func(http.ResponseWriter, any, error)) {
	mux.HandleFunc("GET /quiet", func(w http.ResponseWriter, r *http.Request) {
		calm.Lock()
		v := quietNow()
		calm.Unlock()
		give(w, v, nil)
	})
}
