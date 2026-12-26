//go:build windows

package main

import (
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"field/awake"
)

/* Holding the PC awake: by the person's choice, and by itself while Duskgrass is working, so that a long job is not cut
   off by the PC going to sleep. Pressing Sleep still puts it to sleep. */

var wake struct {
	sync.Mutex
	awake.Plan
	working bool
}

var holdChanged = make(chan struct{}, 1)

type awakeView struct {
	On      bool  `json:"on"`
	Until   int64 `json:"until"` // 0 until it is turned off
	Screen  bool  `json:"screen"`
	Working bool  `json:"working"` // held awake by work that is going
}

func awakeNow() awakeView {
	wake.Lock()
	defer wake.Unlock()
	v := awakeView{On: wake.Held(time.Now()), Screen: wake.Screen, Working: wake.working}
	if v.On && wake.Until != awake.Always {
		v.Until = wake.Until
	}
	return v
}

func setAwake(words string) error {
	wake.Lock()
	err := wake.Take(words, time.Now())
	wake.Unlock()
	if err == nil {
		select {
		case holdChanged <- struct{}{}:
		default:
		}
	}
	return err
}

// holdOn is what the box and an AI may ask. The screen is left to go dark, so a PC that locks then still does.
func holdOn(words string) error {
	if strings.HasPrefix(strings.ToLower(strings.TrimSpace(words)), "screen") {
		return errUnknown
	}
	return setAwake(words)
}

// holdScreen is the page's own switch for the screen.
func holdScreen(to string) error {
	if to != "on" && to != "off" {
		return errUnknown
	}
	return setAwake("screen " + to)
}

func working() bool {
	if jobRuns() {
		return true
	}
	for _, j := range claudeJobs().List() {
		if j.State == "going" {
			return true
		}
	}
	return false
}

// jobRuns and wanted let go of their locks by defer, so that holdAwake can be started again after a break.
func jobRuns() bool {
	jobs.Lock()
	defer jobs.Unlock()
	return slices.ContainsFunc(jobs.list, func(j *job) bool { return j.State == "runs" })
}

func wanted(busy bool) (system, screen bool) {
	wake.Lock()
	defer wake.Unlock()
	wake.working = busy
	return wake.Want(time.Now(), busy)
}

// holdAwake tells Windows what is wanted. Windows keeps it for the thread that said it, so one thread says it all.
func holdAwake() {
	if apart != "" { // a test leaves the PC's sleeping alone
		return
	}
	runtime.LockOSThread()
	const continuous, system, screen = 0x80000000, 0x1, 0x2
	set := kernel32.NewProc("SetThreadExecutionState")
	said := uintptr(0) // so the first look always tells Windows, also after being started again
	tick := time.NewTicker(10 * time.Second)
	for {
		s, d := wanted(working())
		want := uintptr(continuous)
		if s {
			want |= system
		}
		if d {
			want |= screen
		}
		if want != said {
			call(set, want)
			said = want
		}
		select {
		case <-holdChanged:
		case <-tick.C:
		}
	}
}
