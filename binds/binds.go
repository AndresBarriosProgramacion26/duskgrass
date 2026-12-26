// Package binds gives each program its own shortcuts, by the program that is in front. It asks Windows for just the
// keys of that program and hands them back when another one comes up, so it never sees any other key. It holds nothing
// over a game, over anything full screen, over a program without a set, or while a protected game is open at all.
package binds

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

//go:embed sets.json
var builtIn []byte

// Key is one shortcut: what is pressed, and what the program gets instead.
type Key struct {
	Press string `json:"press"`
	Send  string `json:"send"` // one or more chords with a space between them, such as "Ctrl+K Ctrl+S"
	Does  string `json:"does"`
	Taken bool   `json:"taken,omitempty"` // another program has it, seen the last time it was asked for
	press chord
	send  []chord
}

// Set is the shortcuts of one kind of program.
type Set struct {
	Name string   `json:"name"`
	Apps []string `json:"apps"` // file names, such as notepad.exe
	Keys []*Key   `json:"keys"`
}

type file struct {
	On      bool     `json:"on"`
	Sets    []*Set   `json:"sets"`    // a set with the name of a built-in one takes its place
	Protect []string `json:"protect"` // more programs that turn everything off while they run
}

// System is what Windows does for this package; the tests use a pretend one.
type System interface {
	Take(id int, with, key uint16) bool
	Free(id int)
	Send([]Stroke)
	Held() []uint16                             // the Alt, Ctrl, Shift and Windows keys that are down
	Running(guarded func(exe string) bool) bool // whether any running program is one; names are given in lower case
}

// FirstID is above the numbers Duskgrass gives its own keys.
const FirstID = 0x200

type Binds struct {
	mu      sync.Mutex
	path    string
	sys     System
	on      bool
	sets    []*Set
	protect map[string]bool
	guard   func(exe string) bool // Duskgrass's own list of games with an anti-cheat
	now     *Set
	last    *Set // the set in use most recently, for the page
	held    map[int]*Key
	bad     string
}

// Games whose anti-cheat watches the PC, and the anti-cheats themselves.
var protected = []string{"rainbowsix.exe", "rainbowsix_be.exe", "rainbowsix_vulkan.exe", "rainbowsix_eac.exe", "beservice.exe", "beservice_x64.exe", "cs2.exe",
	"easyanticheat.exe", "easyanticheat_eos.exe", "vgc.exe", "faceitservice.exe"}

// Open reads the built-in sets and the person's own from path. A damaged file turns everything off.
func Open(path string, sys System, guard func(exe string) bool) *Binds {
	b := &Binds{path: path, sys: sys, held: map[int]*Key{}, protect: map[string]bool{}, guard: guard}
	var base, own file
	if err := json.Unmarshal(builtIn, &base); err != nil {
		panic(err)
	}
	if t, err := os.ReadFile(path); err == nil {
		if err = json.Unmarshal(t, &own); err != nil {
			own = file{}
			b.bad = "The list of keys could not be read, so they are off"
		}
	} else if !os.IsNotExist(err) {
		b.bad = "The list of keys could not be read, so they are off"
	}
	for _, s := range own.Sets {
		at := len(base.Sets)
		for i, o := range base.Sets {
			if strings.EqualFold(o.Name, s.Name) {
				at = i
			}
		}
		if at == len(base.Sets) {
			base.Sets = append(base.Sets, s)
		} else {
			base.Sets[at] = s
		}
	}
	for _, p := range append(protected, own.Protect...) {
		b.protect[strings.ToLower(p)] = true
	}
	for _, s := range base.Sets {
		if err := s.read(); err != nil {
			b.bad = err.Error()
			continue
		}
		b.sets = append(b.sets, s)
	}
	b.on = own.On
	return b
}

func (s *Set) read() error {
	seen := map[chord]bool{}
	for _, k := range s.Keys {
		var err error
		if k.press, err = parse(k.Press); err == nil && k.press.with&^modShift == 0 && (k.press.key < vkF13 || k.press.key > vkF24) {
			err = errors.New(k.Press + " alone would stop that key from typing")
		}
		if err == nil && (k.press.with&^modShift == modCtrl|modAlt) { // AltGr types letters with these on some keyboards
			err = errors.New(k.Press + " may be needed for typing")
		}
		if err == nil && seen[k.press] {
			err = errors.New(k.Press + " is there twice")
		}
		seen[k.press] = true
		for _, c := range strings.Fields(k.Send) {
			var to chord
			if err == nil {
				to, err = parse(c)
			}
			k.send = append(k.send, to)
		}
		if err == nil && len(k.send) == 0 {
			err = errors.New(k.Press + " does nothing")
		}
		if err != nil {
			return fmt.Errorf("%s: %w", s.Name, err)
		}
	}
	return nil
}

func (b *Binds) setFor(exe string) *Set {
	exe = strings.ToLower(filepath.Base(strings.ReplaceAll(exe, `\`, "/")))
	for i := len(b.sets) - 1; i >= 0; i-- { // the person's own come last and count first
		for _, a := range b.sets[i].Apps {
			if strings.ToLower(a) == exe {
				return b.sets[i]
			}
		}
	}
	return nil
}

// Front is told which program came to the front, and whether one has the whole screen for itself. It must be called on
// the thread of the window that gets the keys, like Close: Windows takes a key back only from there.
func (b *Binds) Front(exe string, full bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.front(exe, full)
}

func (b *Binds) front(exe string, full bool) {
	var s *Set
	if b.on && !full {
		s = b.setFor(exe)
	}
	if s != nil && b.sys.Running(b.guarded) {
		s = nil
	}
	if s == b.now {
		return
	}
	b.free()
	b.now = s
	if s == nil {
		return
	}
	b.last = s
	for i, k := range s.Keys {
		if k.Taken = !b.sys.Take(FirstID+i, k.press.with, k.press.key); !k.Taken {
			b.held[FirstID+i] = k
		}
	}
}

func (b *Binds) guarded(exe string) bool {
	return b.protect[exe] || b.guard != nil && b.guard(exe)
}

func (b *Binds) free() {
	for id := range b.held {
		b.sys.Free(id)
		delete(b.held, id)
	}
	b.now = nil
}

// For gives the set of keys kept for a program, on or off: its name and copies of its keys.
func (b *Binds) For(exe string) (name string, keys []Key) {
	b.mu.Lock()
	defer b.mu.Unlock()
	s := b.setFor(exe)
	if s == nil {
		return "", nil
	}
	for _, k := range s.Keys {
		keys = append(keys, *k)
	}
	return s.Name, keys
}

// Type presses one or more chords, such as "Ctrl+K Ctrl+S", in the program that has the keyboard. Keys the person still
// holds are let go for it and pressed again.
func (b *Binds) Type(chords string) error {
	var l []chord
	for _, c := range strings.Fields(chords) {
		to, err := parse(c)
		if err != nil {
			return err
		}
		l = append(l, to)
	}
	if len(l) == 0 {
		return errors.New("There is no key to press")
	}
	b.sys.Send(strokes(l, b.sys.Held()))
	return nil
}

// Press answers a key that Windows reports; false when it is not one of these.
func (b *Binds) Press(id int) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	k := b.held[id]
	if k == nil {
		return false
	}
	if !b.on {
		return true
	}
	b.sys.Send(strokes(k.send, b.sys.Held()))
	return true
}

// SetOn turns it on or off and keeps that. Call Front afterwards: that takes the keys, or hands them back.
func (b *Binds) SetOn(on bool) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if on && b.bad != "" {
		return errors.New(b.bad)
	}
	t, err := os.ReadFile(b.path)
	all := map[string]json.RawMessage{}
	if err == nil {
		err = json.Unmarshal(t, &all)
	}
	if err != nil && !os.IsNotExist(err) {
		b.on = false
		return errors.New("The list of keys could not be read")
	}
	all["on"], _ = json.Marshal(on)
	if t, err = json.MarshalIndent(all, "", "  "); err == nil {
		if err = os.MkdirAll(filepath.Dir(b.path), 0o700); err == nil {
			if err = os.WriteFile(b.path+".new", t, 0o600); err == nil {
				err = os.Rename(b.path+".new", b.path)
			}
		}
	}
	if !on { // off counts at once, saved or not
		b.on = false
	}
	if err != nil {
		return errors.New("That could not be saved")
	}
	b.on = on
	return nil
}

// Close hands every key back.
func (b *Binds) Close() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.free()
}

// View is what the page shows.
type View struct {
	On   bool   `json:"on"`
	Bad  string `json:"bad,omitempty"`
	Last string `json:"last,omitempty"` // the set in use most recently; Duskgrass itself is in front while its page is read
	Sets []Set  `json:"sets"`
}

func (b *Binds) View() View {
	b.mu.Lock()
	defer b.mu.Unlock()
	v := View{On: b.on, Bad: b.bad}
	if b.last != nil {
		v.Last = b.last.Name
	}
	for _, s := range b.sets { // copies, because Taken changes on the window's thread
		c := Set{Name: s.Name, Apps: s.Apps}
		for _, k := range s.Keys {
			n := *k
			c.Keys = append(c.Keys, &n)
		}
		v.Sets = append(v.Sets, c)
	}
	return v
}
