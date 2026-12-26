//go:build windows

package main

import (
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// How long with nothing touched counts as having been away.
const awayAfter = 30 * time.Minute

var (
	lastInput = user32.NewProc("GetLastInputInfo")
	tickCount = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetTickCount")
)

// lastTouched is how long since the last key or pointer move. It reads a time, not what was pressed, and hooks nothing.
func lastTouched() (time.Duration, bool) {
	i := struct{ size, at uint32 }{size: 8}
	if r, _ := call(lastInput, uintptr(unsafe.Pointer(&i))); r == 0 {
		return 0, false
	}
	now, _ := call(tickCount)
	return time.Duration(uint32(now)-i.at) * time.Millisecond, true // both start again after 49 days, and the difference stays right
}

// absence notices when someone comes back after being away.
type absence struct{ seen, left time.Time }

// look takes the time and how long nothing was touched. It gives when they left, once, on the first look after their return.
func (a *absence) look(now time.Time, idle time.Duration) (time.Time, bool) {
	// a long gap between looks means the PC slept
	if !a.seen.IsZero() && now.Sub(a.seen) >= awayAfter && a.left.IsZero() {
		a.left = a.seen
	}
	a.seen = now
	if idle >= awayAfter && a.left.IsZero() {
		a.left = now.Add(-idle)
	}
	if a.left.IsZero() || idle >= time.Minute {
		return time.Time{}, false
	}
	left := a.left
	a.left = time.Time{}
	return left, true
}

// everyFewSeconds is the one slow look at what changes by itself: quiet time, what rings, and, when away is wanted,
// someone coming back to the PC.
func (h *hub) everyFewSeconds(away bool) {
	loadQuiet()
	quiet := h.tellQuiet(quietView{From: "?"})
	var a absence
	rung := time.Now()
	for range time.Tick(5 * time.Second) {
		lookPhase()
		quiet = h.tellQuiet(quiet)
		h.ring(&rung)
		if away {
			h.lookAway(&a)
		}
	}
}

func (h *hub) lookAway(a *absence) {
	idle, _ := lastTouched()
	// Round drops the monotonic clock, which stops while the PC sleeps.
	if left, back := a.look(time.Now().Round(0), idle); back {
		h.send("back", map[string]int64{"since": left.UnixMilli()})
	}
}
