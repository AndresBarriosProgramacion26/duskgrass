//go:build windows

package main

import (
	"os"
	"runtime"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

/* The Windows key and Win+X. Waiting for the Start menu to open and then closing it showed it for seconds and sometimes
   left it up, so Duskgrass takes the key before Windows acts on it. Only the Windows key, and X while it is held, are
   looked at; nothing about any key is kept.

   This takes a keyboard hook, which an anti-cheat may not like. So while a game or an anti-cheat runs there is none: it is
   removed, not only ignoring keys, and put back when they are gone. It is also gone while the Start menu is to stay. Over
   a program that runs as administrator Windows does not tell, and there, and without the hook, see front. */

const (
	wmStartKey = 0x8009
	wmPowerKey = 0x800A
	keyMark    = 0x44757367 // on what Duskgrass presses itself
)

// release lets the Windows key go with a key that means nothing pressed first. Windows opens Start only when its key was
// pressed and let go alone. All three go in one call, so nothing can come between them. It answers false when Windows
// took none of it, and the real release must then pass.
func release(win uint16) bool {
	type input struct {
		kind      uint32
		_         uint32
		key, scan uint16
		flags     uint32
		time      uint32
		extra     uintptr
		_         [8]byte
	}
	const up, extended, blank = 2, 1, 0xE8
	in := [3]input{{kind: 1, key: blank, extra: keyMark}, {kind: 1, key: blank, flags: up, extra: keyMark}, {kind: 1, key: win, flags: up | extended, extra: keyMark}}
	n, _ := call(user32.NewProc("SendInput"), 3, uintptr(unsafe.Pointer(&in)), unsafe.Sizeof(in[0]))
	return n == 3
}

func down(key uintptr) bool {
	r, _ := call(user32.NewProc("GetAsyncKeyState"), key)
	return r&0x8000 != 0
}

type winKey struct {
	held, alone, ours, ateX, used bool
	at                            uint32 // when it last went down, a held key repeats within a second
}

// key takes one key going down or up; true means no program gets it.
func (k *winKey) key(vk, at uint32, pressed bool, post func(uintptr)) bool {
	const lwin, rwin = 0x5B, 0x5C
	if vk == lwin || vk == rwin {
		if pressed {
			if !k.held || at-k.at > 1100 { // its release can go unseen, as with Win+L
				f := windows.GetForegroundWindow()
				k.held, k.alone = true, !down(0x10) && !down(0x11) && !down(0x12)
				k.ours = !fullScreen(f) // a game without an anti-cheat that fills the screen keeps the key
				k.used = false
			}
			k.at = at
		} else if k.held {
			k.held = false
			if k.ours && (k.alone || k.used) { // used: Windows never saw the X, so to it the key was alone
				if k.alone {
					post(wmStartKey)
				}
				return release(uint16(vk))
			}
		}
		return false
	}
	if vk == 'X' && !pressed && k.ateX {
		k.ateX = false
		return true
	}
	if k.held && pressed {
		k.alone = false
		if vk == 'X' && k.ours && (down(lwin) || down(rwin)) && !down(0x10) && !down(0x11) && !down(0x12) {
			if !k.ateX {
				post(wmPowerKey)
			}
			k.ateX, k.used = true, true
			return true
		}
	}
	return false
}

// gaming says whether the hook must be out. What can't be found out counts as a game.
func gaming() bool {
	if playing() {
		return true
	}
	// Steam names the game it is starting before the game's own program runs
	if k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Valve\Steam`, registry.QUERY_VALUE); err == nil {
		id, _, err := k.GetIntegerValue("RunningAppID")
		k.Close()
		if err == nil && id != 0 {
			return true
		}
	}
	found, read := anyProcess(guarded)
	return found || !read
}

// watchWinKey listens on a thread of its own, which is never busy for long: Windows drops a slow listener. Twice a second
// it looks whether the hook should be in or out.
func watchWinKey() {
	runtime.LockOSThread()
	var k winKey
	next := user32.NewProc("CallNextHookEx")
	listen := windows.NewCallback(func(code int32, wp, lp uintptr) uintptr {
		if code == 0 {
			e := *(**struct {
				vk, scan, flags, time uint32
				extra                 uintptr
			})(unsafe.Pointer(&lp))
			if e.extra != keyMark && k.key(e.vk, e.time, wp == 0x100 || wp == 0x104, ask) {
				return 1
			}
		}
		r, _, _ := next.Call(0, uintptr(code), wp, lp)
		return r
	})
	var inst windows.Handle
	windows.GetModuleHandleEx(0, nil, &inst)
	var hook uintptr
	set := func() {
		switch out := keepStart.Load() || gaming(); {
		case out && hook != 0:
			call(user32.NewProc("UnhookWindowsHookEx"), hook)
			hook, k = 0, winKey{}
		case !out && hook == 0:
			hook, _ = call(user32.NewProc("SetWindowsHookExW"), 13, listen, uintptr(inst), 0)
		default:
			return
		}
		state := "out"
		if hook != 0 {
			state = "in"
		}
		os.WriteFile(data("winkey"+apart+".txt"), []byte(state), 0o600) // for a test to read
	}
	os.WriteFile(data("winkey"+apart+".txt"), []byte("out"), 0o600)
	set()
	call(user32.NewProc("SetTimer"), 0, 0, 500, 0)
	var m message
	for {
		if r, _ := call(user32.NewProc("GetMessageW"), uintptr(unsafe.Pointer(&m)), 0, 0, 0); int32(r) <= 0 {
			return
		}
		set() // its own timer is the only thing posted to this thread
	}
}
