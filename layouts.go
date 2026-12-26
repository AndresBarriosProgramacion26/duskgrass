//go:build windows

package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"slices"
	"strings"
	"sync"
	"unsafe"

	"field/layout"
	"field/part"

	"golang.org/x/sys/windows"
)

/* Where the open windows lie, kept under a name and brought back, such as one for each kind of work. It moves windows that
   are open and starts nothing. It keeps the programs and the places, never a title. */

var _ = plugIn(piece{
	Part: part.Part{ID: "layouts", Name: "Window layouts", About: "Save where your windows are, and bring them back", Slot: part.Feature, Touches: &part.Touches{}},
	actions: func() []action {
		return []action{
			{id: "layout", private: true, words: "put the open windows back where a saved layout has them. Name is the layout's name", do: plain(useLayout)},
			{id: "layout-keep", private: true, words: "remember where the open windows are now, as a new layout. Name is what the owner calls it", do: plain(func(n string) error { return saveLayout(n, false) })},
			{id: "layout-save", private: true, do: plain(func(n string) error { return saveLayout(n, true) })}, // the page only: it may replace one
			{id: "layout-forget", private: true, do: plain(forgetLayout)},
		}
	},
	routes: func(_ *hub, handle func(string, http.HandlerFunc), hidden func(http.ResponseWriter) bool, give func(http.ResponseWriter, any, error)) {
		handle("GET /layouts", func(w http.ResponseWriter, r *http.Request) {
			if !hidden(w) {
				layouts.Lock()
				defer layouts.Unlock()
				l := []map[string]any{}
				for name, windows := range readLayouts() {
					l = append(l, map[string]any{"name": name, "windows": len(windows)})
				}
				slices.SortFunc(l, func(a, b map[string]any) int { return strings.Compare(a["name"].(string), b["name"].(string)) })
				give(w, map[string]any{"list": l}, nil)
			}
		})
	},
})

var layouts sync.Mutex

func readLayouts() map[string][]layout.Window {
	m := map[string][]layout.Window{}
	if b, err := os.ReadFile(data("layouts.json")); err == nil {
		json.Unmarshal(b, &m)
	}
	return m
}

func writeLayouts(m map[string][]layout.Window) error {
	b, err := json.Marshal(m)
	if err != nil {
		return err
	}
	return writeFile(data("layouts.json"), b)
}

// named finds a layout without minding capitals.
func named(m map[string][]layout.Window, name string) (string, bool) {
	for n := range m {
		if strings.EqualFold(n, name) {
			return n, true
		}
	}
	return "", false
}

type placement struct {
	length, flags, show uint32
	min, max            [2]int32
	normal              [4]int32
}

// arranged are the windows a layout is about: those on the taskbar, and where each lies now.
func arranged() (l []layout.Window, handles []windows.HWND) {
	for _, w := range topWindows() {
		if !onTaskbar(w) {
			continue
		}
		p := placement{length: uint32(unsafe.Sizeof(placement{}))}
		exe := exeOf(w)
		if ok, _ := call(user32.NewProc("GetWindowPlacement"), uintptr(w), uintptr(unsafe.Pointer(&p))); ok == 0 || exe == "" {
			continue
		}
		at := p.normal
		if p.show == 1 { // where it is seen, which for a snapped window is not where Windows would put it back
			call(user32.NewProc("GetWindowRect"), uintptr(w), uintptr(unsafe.Pointer(&at)))
		}
		l, handles = append(l, layout.Window{Exe: exe, Class: class(w), Show: p.show, Rect: at}), append(handles, w)
	}
	return l, handles
}

func saveLayout(name string, replace bool) error {
	if name = layout.Name(name); name == "" {
		return errors.New("Give the layout a short name")
	}
	now, _ := arranged()
	if len(now) == 0 {
		return errors.New("No window is open to remember")
	}
	layouts.Lock()
	defer layouts.Unlock()
	m := readLayouts()
	if was, ok := named(m, name); ok {
		if !replace {
			return errors.New("There is a layout with that name already. Save over it on the Window layouts page")
		}
		delete(m, was)
	}
	m[name] = now
	return writeLayouts(m)
}

func forgetLayout(name string) error {
	layouts.Lock()
	defer layouts.Unlock()
	m := readLayouts()
	was, ok := named(m, name)
	if !ok {
		return errUnknown
	}
	delete(m, was)
	return writeLayouts(m)
}

func useLayout(name string) error {
	layouts.Lock()
	m := readLayouts()
	layouts.Unlock()
	was, ok := named(m, layout.Name(name))
	if !ok {
		return errors.New("There is no layout with that name")
	}
	if playing() {
		return errors.New("Not while a game has the screen")
	}
	return placeWindows(m[was])
}

// placeWindows puts the open windows where saved has them.
func placeWindows(saved []layout.Window) error {
	now, handles := arranged()
	got := layout.Match(saved, now)
	if len(got) == 0 {
		return errors.New("None of its programs are open")
	}
	moved := 0
	for i, j := range got {
		s, w := saved[j], handles[i]
		// a place on a screen that is not there any more would lose the window
		if on, _ := call(user32.NewProc("MonitorFromRect"), uintptr(unsafe.Pointer(&s.Rect)), 0); on == 0 {
			continue
		}
		var done uintptr
		switch s.Show {
		case 2:
			call(user32.NewProc("ShowWindow"), uintptr(w), 7) // put away, without taking the focus
			done = 1
		case 3:
			p := placement{length: uint32(unsafe.Sizeof(placement{})), show: 3, normal: s.Rect}
			done, _ = call(user32.NewProc("SetWindowPlacement"), uintptr(w), uintptr(unsafe.Pointer(&p)))
		default:
			call(user32.NewProc("ShowWindow"), uintptr(w), 4) // back from full or away, without taking the focus
			done, _ = call(user32.NewProc("SetWindowPos"), uintptr(w), 0, uintptr(s.Rect[0]), uintptr(s.Rect[1]), uintptr(s.Rect[2]-s.Rect[0]), uintptr(s.Rect[3]-s.Rect[1]), 0x0014)
		}
		if done != 0 {
			moved++
		}
	}
	if moved == 0 {
		return errors.New("Windows did not let those windows be moved")
	}
	return nil
}
