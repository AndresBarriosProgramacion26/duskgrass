//go:build windows

package main

import (
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	"field/phase"

	"golang.org/x/sys/windows/registry"
)

/* What the person is in the middle of (package phase), and what waits for it. During a game, a call or a focus time,
   notices are not counted on the bar, offers and finished jobs make no sound, and installs wait in the queue. In a call or a
   focus time Windows' banners are quieted too; Windows does that itself for a full screen.

   The game and the AI share the PC by Duskgrass making its own work wait: the model is unloaded for a game, pictures wait
   for a game and for a job of the AI on this PC, and installs wait for both. No other program's priority or memory is
   touched, so nothing comes near a game or its anti-cheat. */

var pc struct {
	sync.Mutex
	phase.Tracker
	off    bool // the person switched the waiting off
	loaded bool
}

func holdOffPath() string { return data("nowait" + apart) } // there when the waiting is switched off

// lookPhase takes one reading. Only everyFewSeconds calls it.
func lookPhase() {
	seen := phase.Seen{Game: playing(), Mic: micInUse(), Focus: focusing()}
	pc.Lock()
	defer pc.Unlock()
	if !pc.loaded {
		pc.loaded, pc.off = true, exists(holdOffPath())
	}
	pc.Look(seen, time.Now())
}

// phaseNow is the phase whose notices and updates wait, or Working when nothing does.
func phaseNow() phase.Phase {
	pc.Lock()
	defer pc.Unlock()
	if pc.off {
		return phase.Working
	}
	return pc.Now()
}

func holding() bool { return phaseNow().Holds() }

// cameDuring is the stretch that just ended, while what came during it is still pointed out.
func cameDuring() (from time.Time, during string, ok bool) {
	pc.Lock()
	defer pc.Unlock()
	if pc.off {
		return from, "", false
	}
	return pc.Ended(time.Now())
}

func setWaiting(on bool) error {
	var err error
	if on {
		if err = os.Remove(holdOffPath()); os.IsNotExist(err) {
			err = nil
		}
	} else {
		err = writeFile(holdOffPath(), []byte("off"))
	}
	if err != nil {
		return err
	}
	pc.Lock()
	pc.off, pc.loaded = !on, true
	pc.Unlock()
	return nil
}

// waitsFor says why something that installs must wait, or "".
func waitsFor() string {
	switch phaseNow() {
	case phase.Call:
		return "Waiting until your call ends"
	case phase.Focus:
		return "Waiting until your focus time ends"
	}
	if localJob() {
		return "Waiting until the AI on this PC is done"
	}
	return "" // a game holds the queue by itself
}

// localJob says whether the AI on this PC has a bigger job going.
func localJob() bool {
	for _, j := range claudeJobs().List() {
		if j.State == "going" && j.Agent != "" {
			return true
		}
	}
	return false
}

// focusing says whether a time set for an area or a mode is running.
func focusing() bool {
	s := flows().Now()
	return s != nil && s.Kind != "game" && time.Now().Before(s.Until)
}

const micUse = `Software\Microsoft\Windows\CurrentVersion\CapabilityAccessManager\ConsentStore\microphone`

// micInUse asks Windows' own record of who has the microphone. A program that has it now has a start and no stop.
// Duskgrass's own listening does not count.
func micInUse() bool {
	own, _ := os.Executable()
	own = strings.ReplaceAll(own, `\`, "#")
	var using func(path string, depth int) bool
	using = func(path string, depth int) bool {
		k, err := registry.OpenKey(registry.CURRENT_USER, path, registry.READ)
		if err != nil {
			return false
		}
		defer k.Close()
		start, _, e1 := k.GetIntegerValue("LastUsedTimeStart")
		stop, _, e2 := k.GetIntegerValue("LastUsedTimeStop")
		if e1 == nil && e2 == nil && start > 0 && stop == 0 {
			return true
		}
		if depth == 0 {
			return false
		}
		names, _ := k.ReadSubKeyNames(-1)
		return slices.ContainsFunc(names, func(n string) bool { return !strings.EqualFold(n, own) && using(path+`\`+n, depth-1) })
	}
	return using(micUse, 2)
}
