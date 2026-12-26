//go:build windows

package main

import (
	"errors"
	"field/fallback"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

/* The one settings page. Each part keeps its own settings where it always did; this only changes them there. */

// Options is what the settings page shows.
type Options struct {
	Start     bool     `json:"start"`            // comes up with Windows, under every window
	Wind      string   `json:"wind"`             // when the evening wind-down asks, empty when it is off
	Later     string   `json:"later"`            // where its Later button moves it
	CanSet    bool     `json:"canSet"`           // the wind-down is installed
	Screen    bool     `json:"screen"`           // the modes can change the brightness
	Bar       bool     `json:"bar"`              // Duskgrass's bar stands in for the Windows taskbar
	CanStart  bool     `json:"canStart"`         // that part is ready for use
	Tray      bool     `json:"tray"`             // the small icons of other programs are on the bar
	Reader    bool     `json:"reader,omitempty"` // a screen reader is running
	TextSize  int      `json:"textSize"`         // Windows' text size, in percent
	Pins      []string `json:"pins,omitempty"`   // programs that stay on the bar
	StartKey  bool     `json:"startKey"`         // the Windows key opens Duskgrass, not the Start menu
	Files     bool     `json:"files"`            // Windows offers Duskgrass for opening files
	Plain     bool     `json:"plain"`            // no small surprises: moon, fireflies, breeze
	NoOffers  bool     `json:"noOffers"`         // no help offered without being asked
	NoYear    bool     `json:"noYear"`           // the days are not written down
	Updates   bool     `json:"updates"`          // this build can tell of a newer release
	NoUpdates bool     `json:"noUpdates"`        // and is not to
	Newer     string   `json:"newer"`            // the newer release, when there is one
	NoLearn   bool     `json:"noLearn"`          // nothing is learned from how it is used
	Key       string   `json:"key"`              // brings Duskgrass over any program; empty when Windows gave it none
	// more of what can be switched off, as in settings
	NoSlowed   bool   `json:"noSlowed"`
	NoChanged  bool   `json:"noChanged"`
	NoHistory  bool   `json:"noHistory"`
	NoVersions bool   `json:"noVersions"`
	NoMisses   bool   `json:"noMisses"`
	NoWaiting  bool   `json:"noWaiting"`
	NoHealth   bool   `json:"noHealth"`
	NoStudy    bool   `json:"noStudy"`
	NoSpent    bool   `json:"noSpent"`
	Spent      string `json:"spent,omitempty"` // what the AIs used this week, in words
	Details    bool   `json:"details"`         // missing details are looked up
	Arrived    int64  `json:"arrived"`         // goes up when more has arrived
	NoLibrary  bool   `json:"noLibrary"`
	NoTests    bool   `json:"noTests"`
}

const runKey = `Software\Microsoft\Windows\CurrentVersion\Run`

var windTimes = []string{"off", "17:00", "18:00", "19:00", "20:00", "21:00"}

// ownExe is the program Windows is told to start: never the good copy, or new builds would not start.
func ownExe() string {
	exe, _ := os.Executable()
	return fallback.Real(exe)
}

func startLine() string { return `"` + ownExe() + `" --wallpaper --signin` }

func options(set settings) Options {
	_, all := ini()
	w := all["WindDown"]
	o := Options{Wind: w["time"], Later: w["later"], CanSet: exists(beside("modes", "set-winddown.ps1")), Screen: exists(beside("modes", "ModeSwitch.exe"))}
	o.CanStart = true
	o.Files = filesOn()
	o.Bar, o.StartKey, o.Tray, o.Plain = set.Bar, set.StartKey, set.Tray, set.Plain
	o.Pins = set.Pins
	o.Details, o.Arrived = set.Details, detailsSeq.Load()
	o.Reader, o.TextSize = screenReader(), textSize()
	o.NoOffers, o.NoYear, o.NoLearn = set.NoOffers, set.NoYear, set.NoLearn
	o.NoSlowed, o.NoChanged, o.NoMisses, o.NoWaiting = set.NoSlowed, set.NoChanged, set.NoMisses, set.NoWaiting
	o.NoHistory, o.NoVersions = set.NoHistory, set.NoVersions
	o.NoStudy, o.NoLibrary, o.NoTests = set.NoStudy, set.NoLibrary, set.NoTests
	o.Updates, o.NoUpdates, o.Newer = releaseRepo != "" && version != "", set.NoUpdates, newVersion()
	o.NoHealth = set.NoHealth
	o.NoSpent, o.Spent = set.NoSpent, spentBook().Week(time.Now())
	o.Key, _ = keyName.Load().(string)
	if k, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.QUERY_VALUE); err == nil {
		v, _, _ := k.GetStringValue(title)
		o.Start = v == startLine()
		k.Close()
	}
	return o
}

/*
The capture box has its own shortcut in the Startup folder. While Duskgrass starts with Windows that shortcut waits

	beside the capture box and Duskgrass starts it; it goes back when Duskgrass no longer does.
*/
func captureLinks() (startup, parked string) {
	const link = "Capture anything.lnk"
	return filepath.Join(os.Getenv("APPDATA"), `Microsoft\Windows\Start Menu\Programs\Startup`, link), beside("capture", link)
}

func captureWithField(with bool) error {
	from, to := captureLinks()
	if !with {
		from, to = to, from
	}
	if !exists(from) {
		return nil // not installed, or already there
	}
	if os.Rename(from, to) != nil {
		return errors.New("The capture box still starts by itself")
	}
	return nil
}

// startCapture runs when Duskgrass starts under every window; a second capture box ends by itself.
func startCapture() {
	if _, parked := captureLinks(); exists(parked) {
		run(beside("capture", "Capture.exe"), "run")
	}
}

// soon lets the sign-in programs start at once; Windows otherwise holds them back until it is idle, and its desktop would show first.
func soon(on bool) {
	const path = `Software\Microsoft\Windows\CurrentVersion\Explorer\Serialize`
	k, was, err := registry.CreateKey(registry.CURRENT_USER, path, registry.SET_VALUE|registry.QUERY_VALUE)
	if err != nil {
		return
	}
	defer k.Close()
	for _, name := range []string{"StartupDelayInMSec", "WaitForIdleState"} {
		if v, _, err := k.GetIntegerValue(name); on && (err != nil || !was) {
			k.SetDWordValue(name, 0)
		} else if !on && err == nil && v == 0 {
			k.DeleteValue(name)
		}
	}
}

// The name it had before. Its sign-in entry is moved over once, so that the PC doesn't start the old program.
const oldTitle = "Field"

func takeOverStart() {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, runKey, registry.SET_VALUE|registry.QUERY_VALUE)
	if err != nil {
		return
	}
	defer k.Close()
	v, _, err := k.GetStringValue(oldTitle)
	if err != nil || !strings.Contains(strings.ToLower(v), strings.ToLower(here()+`\`)) {
		return // none, or one that is not ours
	}
	if k.SetStringValue(title, startLine()) == nil {
		k.DeleteValue(oldTitle)
	}
}

// screenReader asks Windows whether something is reading the screen aloud.
func screenReader() bool {
	var on int32
	call(user32.NewProc("SystemParametersInfoW"), 0x0046, 0, uintptr(unsafe.Pointer(&on)), 0) // SPI_GETSCREENREADER
	return on != 0
}

const mostPins = 12

// pin keeps a program on the bar, or takes it off.
func (h *hub) pin(name string, on bool) error {
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 120 {
		return errUnknown
	}
	h.mu.Lock()
	l := slices.DeleteFunc(slices.Clone(h.set.Pins), func(p string) bool { return strings.EqualFold(p, name) })
	if on {
		if len(l) >= mostPins {
			h.mu.Unlock()
			return errors.New("The bar holds 12 programs. Take one off first")
		}
		l = append(l, name)
	}
	h.set.Pins = l
	s := h.set
	h.mu.Unlock()
	h.poke()
	return s.save()
}

func setOption(what, value string) error {
	switch what {
	case "files":
		switch value {
		case "on", "off":
			return setFiles(value == "on")
		case "choose":
			return chooseDefaults()
		}
	case "start":
		k, _, err := registry.CreateKey(registry.CURRENT_USER, runKey, registry.SET_VALUE)
		if err != nil {
			return errors.New("Windows did not allow that")
		}
		defer k.Close()
		// the person asked for this, and Go back says so
		return duskgrassDid("", []string{"Starts with Windows"}, func() error {
			if value == "on" {
				err = k.SetStringValue(title, startLine())
			} else if err = k.DeleteValue(title); err == registry.ErrNotExist {
				err = nil
			}
			if err != nil {
				return errors.New("Windows did not allow that")
			}
			soon(value == "on")
			return captureWithField(value == "on")
		})
	case "wind": // the wind-down's own script also moves its scheduled task
		if !slices.Contains(windTimes, value) {
			return errUnknown
		}
		shell := filepath.Join(os.Getenv("SystemRoot"), `System32\WindowsPowerShell\v1.0\powershell.exe`)
		c := exec.Command(shell, "-NoProfile", "-ExecutionPolicy", "Bypass", "-File", beside("modes", "set-winddown.ps1"), "-Time", value)
		c.SysProcAttr = &windows.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
		stop := time.AfterFunc(40*time.Second, func() { c.Process.Kill() })
		defer stop.Stop()
		if err := c.Run(); err != nil {
			return errors.New("The wind-down time did not change")
		}
		return nil
	case "screen":
		if value == "brighter" || value == "dimmer" {
			return run(beside("modes", "ModeSwitch.exe"), value)
		}
	}
	return errUnknown
}
