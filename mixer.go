//go:build windows

package main

import (
	"cmp"
	"errors"
	"math"
	"net/http"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

/* How loud each program is, and the microphone, in place of Windows' volume mixer and recording settings. */

var errNoMic = errors.New("No microphone is connected")

// Voice is one program that plays sound, or could.
type Voice struct {
	Name  string `json:"name"`
	Level int    `json:"level"`
	Mute  bool   `json:"mute"`
	Plays bool   `json:"plays"` // right now
}

// Mixer is what the page shows.
type Mixer struct {
	Voices []Voice  `json:"voices"`
	Mic    *Sound   `json:"mic"` // nil without a microphone
	Mics   []Output `json:"mics"`
	Wrong  string   `json:"wrong,omitempty"` // why the programs could not be read
}

// voices gives f the volume of every program that has one, with its name. A program can have several.
func voices(f func(name string, plays bool, volume *object)) error {
	manager, _ := windows.GUIDFromString("{77AA99A0-1BD6-484F-8BC7-2C654C9A9B6F}")
	control, _ := windows.GUIDFromString("{BFB7FF88-7239-4FC9-8FA2-07C950BE9C6D}")
	simple, _ := windows.GUIDFromString("{87CE5498-68D6-44E5-9215-6DA47EF883D8}")
	err := errSound
	com(func(all *object) {
		var device, man, list *object
		if !all.call(4, 0, 1, ptr(&device)) || device == nil {
			err = errors.New("Nothing is plugged in to play sound")
			return
		}
		defer device.call(2)
		if !device.call(3, uintptr(unsafe.Pointer(&manager)), 23, 0, ptr(&man)) || man == nil {
			return
		}
		defer man.call(2)
		if !man.call(5, ptr(&list)) || list == nil {
			return
		}
		defer list.call(2)
		var n int32
		if !list.call(3, uintptr(unsafe.Pointer(&n))) {
			return
		}
		err = nil
		for i := range n {
			var one, c, v *object
			if !list.call(4, uintptr(i), ptr(&one)) || one == nil {
				continue
			}
			one.call(0, uintptr(unsafe.Pointer(&control)), ptr(&c))
			one.call(0, uintptr(unsafe.Pointer(&simple)), ptr(&v))
			if c != nil && v != nil {
				var state, pid uint32
				c.call(3, uintptr(unsafe.Pointer(&state)))
				c.call(14, uintptr(unsafe.Pointer(&pid)))
				if name := voiceName(pid); state < 2 && name != "" { // 2 is over
					f(name, state == 1, v)
				}
			}
			for _, o := range []*object{v, c, one} {
				if o != nil {
					o.call(2)
				}
			}
		}
	})
	return err
}

func voiceName(pid uint32) string {
	if pid == 0 {
		return "Windows sounds"
	}
	path := pathOf(pid)
	if path == "" { // it has ended
		return ""
	}
	if t := describe(path); t != "" && len([]rune(t)) <= 44 {
		return t
	}
	return strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
}

func mixer() (Mixer, error) {
	m := Mixer{Voices: []Voice{}, Mics: soundEnds(1)}
	err := voices(func(name string, plays bool, v *object) {
		var level float32
		var mute int32
		if !v.call(4, uintptr(unsafe.Pointer(&level))) || !v.call(6, uintptr(unsafe.Pointer(&mute))) {
			return
		}
		n := int(math.Round(float64(level) * 100))
		if i := slices.IndexFunc(m.Voices, func(x Voice) bool { return x.Name == name }); i >= 0 {
			x := &m.Voices[i]
			x.Level, x.Mute, x.Plays = max(x.Level, n), x.Mute && mute != 0, x.Plays || plays
			return
		}
		m.Voices = append(m.Voices, Voice{name, n, mute != 0, plays})
	})
	slices.SortStableFunc(m.Voices, func(a, b Voice) int { return cmp.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)) })
	var level float32
	var mute int32
	if withMic(func(v *object) bool {
		return v.call(9, uintptr(unsafe.Pointer(&level))) && v.call(15, uintptr(unsafe.Pointer(&mute)))
	}) == nil {
		m.Mic = &Sound{int(math.Round(float64(level) * 100)), mute != 0}
	}
	if err != nil && len(m.Mics) > 0 { // a PC without anything to play sound can still have a microphone
		m.Wrong, err = err.Error(), nil
	}
	return m, err
}

// setProgramVolume takes a program's name and a number, off or on after it.
func setProgramVolume(name string) error {
	i := strings.LastIndexAny(strings.TrimSpace(name), " |")
	if i < 1 {
		return errUnknown
	}
	who, to := strings.ToLower(strings.TrimSpace(name[:i])), strings.Trim(name[i+1:], " %")
	level, err := strconv.Atoi(to)
	if to != "off" && to != "on" && (err != nil || level < 0 || level > 100) {
		return errUnknown
	}
	names := []string{}
	if err := voices(func(n string, _ bool, _ *object) {
		if n = strings.ToLower(n); !slices.Contains(names, n) && strings.Contains(n, who) {
			names = append(names, n)
		}
	}); err != nil {
		return err
	}
	switch {
	case slices.Contains(names, who):
	case len(names) == 1:
		who = names[0]
	case len(names) > 1:
		return errors.New("More than one program has that in its name")
	default:
		return errors.New("That program plays no sound now")
	}
	done := false
	err = voices(func(n string, _ bool, v *object) {
		if strings.ToLower(n) != who {
			return
		}
		ok := true
		if to == "off" || to == "on" {
			ok = v.call(5, map[string]uintptr{"off": 1, "on": 0}[to], 0)
		} else {
			ok = v.call(3, uintptr(math.Float32bits(float32(level)/100)), 0) && v.call(5, 0, 0)
		}
		done = done || ok
	})
	if err == nil && !done {
		err = errSound
	}
	return err
}

func withMic(f func(*object) bool) (err error) {
	if !com(func(all *object) { err = volumeOf(all, 1, f) }) {
		return errSound
	}
	return err
}

func setMic(to string) error {
	switch to = strings.ToLower(strings.Trim(to, " %")); to {
	case "off", "on":
		return withMic(func(v *object) bool { return v.call(14, map[string]uintptr{"off": 1, "on": 0}[to], 0) })
	}
	n, err := strconv.Atoi(to)
	if err != nil || n < 0 || n > 100 {
		return errUnknown
	}
	return withMic(func(v *object) bool { return v.call(7, uintptr(math.Float32bits(float32(n)/100)), 0) })
}

func useMic(id string) error {
	if !slices.ContainsFunc(soundEnds(1), func(o Output) bool { return o.ID == id }) {
		return errors.New("That microphone is not connected any more")
	}
	return useSoundEnd(id)
}

func mixerRoutes(mux *http.ServeMux, hidden func(http.ResponseWriter) bool, give func(http.ResponseWriter, any, error)) {
	mux.HandleFunc("GET /mixer", func(w http.ResponseWriter, r *http.Request) {
		if !hidden(w) {
			m, err := mixer()
			give(w, m, err)
		}
	})
}
