package binds

import (
	"errors"
	"strconv"
	"strings"
)

const (
	modAlt, modCtrl, modShift, modWin = 1, 2, 4, 8

	vkF13, vkF24                         = 0x7C, 0x87
	vkShift, vkCtrl, vkAlt, vkWin        = 0x10, 0x11, 0x12, 0x5B
	vkNothing                     uint16 = 0xE8 // no key has this number; it keeps a lone Alt from opening a menu
)

type chord struct{ with, key uint16 }

// Stroke is one key going down or up.
type Stroke struct {
	Key uint16
	Up  bool
}

var mods = map[string]uint16{"alt": modAlt, "ctrl": modCtrl, "shift": modShift, "win": modWin}
var names = map[string]uint16{"tab": 0x09, "enter": 0x0D, "esc": 0x1B, "space": 0x20, "pageup": 0x21, "pagedown": 0x22, "end": 0x23, "home": 0x24,
	"left": 0x25, "up": 0x26, "right": 0x27, "down": 0x28, "insert": 0x2D, "delete": 0x2E, "backspace": 0x08,
	";": 0xBA, "=": 0xBB, ",": 0xBC, "-": 0xBD, ".": 0xBE, "/": 0xBF, "`": 0xC0, "[": 0xDB, "\\": 0xDC, "]": 0xDD, "'": 0xDE}

func parse(s string) (c chord, err error) {
	parts := strings.Split(strings.ToLower(s), "+")
	for i, p := range parts {
		p = strings.TrimSpace(p)
		if m := mods[p]; m != 0 && i < len(parts)-1 {
			c.with |= m
			continue
		}
		if i < len(parts)-1 {
			return c, errors.New(s + " is not a key")
		}
		if len(p) == 1 && (p[0] >= 'a' && p[0] <= 'z' || p[0] >= '0' && p[0] <= '9') {
			c.key = uint16(strings.ToUpper(p)[0])
		} else if n, e := strconv.Atoi(strings.TrimPrefix(p, "f")); e == nil && p[0] == 'f' && n >= 1 && n <= 24 {
			c.key = uint16(0x6F + n)
		} else {
			c.key = names[p]
		}
	}
	if c.key == 0 {
		err = errors.New(s + " is not a key")
	}
	return
}

/*
strokes turns chords into key movements. The keys still held for the shortcut itself are let go first and pressed again

	at the end, so holding Alt and pressing D three times works three times.
*/
func strokes(send []chord, held []uint16) (out []Stroke) {
	tap := func(k uint16) { out = append(out, Stroke{k, false}, Stroke{k, true}) }
	if len(held) > 0 {
		tap(vkNothing)
	}
	for _, k := range held {
		out = append(out, Stroke{k, true})
	}
	order := []struct{ bit, key uint16 }{{modCtrl, vkCtrl}, {modAlt, vkAlt}, {modShift, vkShift}, {modWin, vkWin}}
	for _, c := range send {
		for _, m := range order {
			if c.with&m.bit != 0 {
				out = append(out, Stroke{m.key, false})
			}
		}
		tap(c.key)
		for i := len(order) - 1; i >= 0; i-- {
			if c.with&order[i].bit != 0 {
				out = append(out, Stroke{order[i].key, true})
			}
		}
	}
	for _, k := range held {
		out = append(out, Stroke{k, false})
	}
	if len(held) > 0 {
		tap(vkNothing)
	}
	return
}
