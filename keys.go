//go:build windows

package main

import (
	"errors"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"unsafe"

	"field/procs"

	"golang.org/x/sys/windows"
)

/* The keys that work in every program. Windows gives each key to one program only, so a key that PowerToys still holds
   is asked for again now and then, and becomes Duskgrass's as soon as PowerToys is gone. */

type hotkey struct {
	name      string
	with, key uintptr
	run       func() error // nil: bring Duskgrass over; "ask" does so with the cursor in the box
	ask       bool
	mine      bool
	when      func() bool // nil: always
}

const (
	modAlt, modCtrl, modShift, modWin = 1, 2, 4, 8
	noRepeat                          = 0x4000
	modeKeys                          = modAlt | modCtrl | modShift
)

func mode(name string) func() error {
	return func() error { return run(beside("modes", "ModeSwitch.exe"), name) }
}
func tile(x, y, w, h float64) func() error { return func() error { return arrange(x, y, w, h) } }

// takenKeys are those another program holds, or Windows itself: the page says so beside them, where nothing else would.
var takenKeys atomic.Value

func keysTaken() []string {
	l, _ := takenKeys.Load().([]string)
	return l
}

var keys = []*hotkey{
	{name: "Win + `", with: modWin, key: 0xC0},
	{name: "Alt + Space", with: modAlt, key: 0x20, ask: true},
	{name: "Ctrl + Alt + F", with: modCtrl | modAlt, key: 'F'},
	{name: "Game mode", with: modeKeys, key: '1', run: mode("Game")},
	{name: "Work mode", with: modeKeys, key: '2', run: mode("Work")},
	{name: "AI mode", with: modeKeys, key: '3', run: mode("AI")},
	{name: "Learn mode", with: modeKeys, key: '4', run: mode("Learn")},
	{name: "Relax mode", with: modeKeys, key: '5', run: mode("Relax")},
	{name: "Siege warm-up", with: modeKeys, key: '6', run: func() error {
		if exists(beside("modes", "dry-run.flag")) {
			return nil
		}
		return run(beside("modes", "ModeExtras.exe"), "warmup")
	}},
	{name: "Dimmer", with: modeKeys, key: '9', run: mode("dimmer")},
	{name: "Brighter", with: modeKeys, key: '0', run: mode("brighter")},
	// the front window into one part of the screen; the parts are those of the Work layout
	{name: "Large, left", with: modeKeys, key: 0x25, run: tile(0, 0, .6, 1)},
	{name: "Right", with: modeKeys, key: 0x27, run: tile(.6, 0, .4, 1)},
	{name: "Upper right", with: modeKeys, key: 0x26, run: tile(.6, 0, .4, .5)},
	{name: "Lower right", with: modeKeys, key: 0x28, run: tile(.6, .5, .4, .5)},
	{name: "Win + Ctrl + T", with: modWin | modCtrl, key: 'T', run: keepOnTop},
	{name: "Win + Shift + C", with: modWin | modShift, key: 'C', run: pickColour},
	{name: "Win + Alt + A", with: modWin | modAlt, key: 'A', run: grabKey(false)},
	{name: "Win + Alt + X", with: modWin | modAlt, key: 'X', run: grabKey(true)},
	{name: "Print Screen", key: 0x2C, run: grabKey(false), when: printScreenOurs},
	{name: "Ctrl + Alt + D", with: modCtrl | modAlt, key: 'D', run: dictateKey},
}

// takeKeys asks for every key Duskgrass does not have yet. While PowerToys still turns the mode keys into modes itself,
// Duskgrass leaves those alone, or each press would count twice. A PC without the modes helper keeps those keys free.
func takeKeys(w windows.HWND) {
	for i, k := range keys {
		if k.mine && k.when != nil && !k.when() {
			call(user32.NewProc("UnregisterHotKey"), uintptr(w), uintptr(i+1))
			k.mine = false
		}
	}
	if !slices.ContainsFunc(keys, func(k *hotkey) bool { return !k.mine && (k.when == nil || k.when()) }) {
		return
	}
	leave := running("PowerToys.KeyboardManagerEngine.exe") || !exists(beside("modes", "ModeSwitch.exe"))
	for i, k := range keys {
		if k.mine || k.when != nil && !k.when() || leave && k.with == modeKeys && k.key >= '0' && k.key <= '9' {
			continue
		}
		ok, _ := call(user32.NewProc("RegisterHotKey"), uintptr(w), uintptr(i+1), k.with|noRepeat, k.key)
		k.mine = ok != 0
	}
	others := []string{}
	for _, k := range keys {
		if !k.mine && (k.when == nil || k.when()) && !(leave && k.with == modeKeys && k.key >= '0' && k.key <= '9') {
			others = append(others, k.name)
		}
	}
	takenKeys.Store(others)
	for _, k := range keys {
		if k.mine && k.run == nil {
			keyName.Store(k.name)
			break
		}
	}
}

func running(exe string) bool {
	found, _ := anyProcess(func(name string) bool { return strings.EqualFold(name, exe) })
	return found
}

/* The key hook asks twice a second whether an anti-cheat runs. Windows' own list, read into a buffer that is kept, costs
   about a fifth of a Toolhelp snapshot (see BenchmarkLooks). */

var looked struct {
	sync.Mutex
	procs.Snapshot
}

// processList is every running program's name, number and start time, without its windows or graphics use.
func processList() []procs.Proc {
	looked.Lock()
	defer looked.Unlock()
	return looked.Read()
}

// anyProcess says whether a running program's name passes, and whether the list could be read at all.
func anyProcess(is func(name string) bool) (found, read bool) {
	l := processList()
	for _, p := range l {
		if is(p.Name) {
			return true, true
		}
	}
	return false, len(l) > 0
}

// arrange puts the front window into a part of the screen, given in shares of the space beside the taskbar.
func arrange(x, y, w, h float64) error {
	f := windows.GetForegroundWindow()
	if !onTaskbar(f) || playing() {
		return nil
	}
	const gap = 8
	var a, outer, seen struct{ l, t, r, b int32 }
	call(user32.NewProc("SystemParametersInfoW"), 0x30, 0, uintptr(unsafe.Pointer(&a)), 0)
	call(user32.NewProc("ShowWindow"), uintptr(f), swRestore)
	// Windows counts an invisible edge around each window; the part should fit what can be seen
	call(user32.NewProc("GetWindowRect"), uintptr(f), uintptr(unsafe.Pointer(&outer)))
	seen = outer
	call(dwm.NewProc("DwmGetWindowAttribute"), uintptr(f), 9, uintptr(unsafe.Pointer(&seen)), 16)
	fw, fh := float64(a.r-a.l-gap), float64(a.b-a.t-gap)
	l, t := a.l+gap+int32(x*fw), a.t+gap+int32(y*fh)
	pw, ph := int32(w*fw)-gap, int32(h*fh)-gap
	call(user32.NewProc("SetWindowPos"), uintptr(f), 0, uintptr(l-(seen.l-outer.l)), uintptr(t-(seen.t-outer.t)),
		uintptr(pw+(seen.l-outer.l)+(outer.r-seen.r)), uintptr(ph+(seen.t-outer.t)+(outer.b-seen.b)), 0x0014)
	return nil
}

// keepOnTop holds the front window above the others, or lets it go if it is held already. A high sound says held, a low
// one let go. A game is left alone.
func keepOnTop() error {
	f := windows.GetForegroundWindow()
	if !onTaskbar(f) || playing() {
		return nil
	}
	const topmost, keepPlaceStill = 0x8, 0x0013 // the same place and size, and the focus stays
	where, sound, words := ^uintptr(0), uintptr(0x40), "This window is held above the others"
	if long(f, gwlExStyle)&topmost != 0 {
		where, sound, words = ^uintptr(1), 0x10, "This window is let go"
	}
	if ok, _ := call(user32.NewProc("SetWindowPos"), uintptr(f), where, 0, 0, 0, 0, keepPlaceStill); ok == 0 {
		return errors.New("Windows did not let that window be held on top")
	}
	chime(sound, words)
	return nil
}
