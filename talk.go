//go:build windows

package main

import (
	"errors"
	"field/hearkit"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

/* Talking instead of typing in Duskgrass's own box. Duskgrass's dictation (dictation.go) does it, on this PC alone. Until
   its speech model is there, the button starts a dictation tool that types into the box instead: Claude's Quick Write,
   which listens while the right Ctrl key is held and sends the sound to Claude, so Duskgrass holds it, or Handy (MIT,
   github.com/cjpais/Handy), which works on this PC alone and is told over its command line. */

var talking struct {
	sync.Mutex
	how   string
	limit *time.Timer
}

var errTalk = errors.New("Dictation needs Claude's Quick Write or Handy on this PC")

func rightCtrl(down bool) {
	type input struct {
		kind      uint32
		_         uint32
		key, scan uint16
		flags     uint32
		_         [24]byte
	}
	in := input{kind: 1, key: 0xA3, scan: 0x1D, flags: 1}
	if !down {
		in.flags |= 2
	}
	call(user32.NewProc("SendInput"), 1, uintptr(unsafe.Pointer(&in)), 40)
}

func handy() string {
	for _, p := range []string{filepath.Join(os.Getenv("LOCALAPPDATA"), "Handy", "handy.exe"), filepath.Join(os.Getenv("ProgramFiles"), "Handy", "handy.exe")} {
		if exists(p) {
			return p
		}
	}
	return ""
}

func tellHandy(args ...string) error {
	c := exec.Command(handy(), args...)
	c.SysProcAttr = &windows.SysProcAttr{HideWindow: true}
	if err := c.Start(); err != nil {
		return errors.New("Handy could not be started")
	}
	go c.Wait()
	return nil
}

// talkers are the tools that can listen right now, the preferred one first.
func talkers() []string {
	if dictationReady() { // nothing that sends sound elsewhere is offered beside it
		return []string{"here"}
	}
	l := []string{}
	if running("claude.exe") {
		l = append(l, "quick")
	}
	if handy() != "" {
		l = append(l, "handy")
	}
	if len(l) == 0 && hearkit.Has() { // Speak asks for the model
		l = append(l, "here")
	}
	return l
}

// talk starts or stops listening. name is here, quick, handy, stop or cancel.
func talk(name string) error {
	talking.Lock()
	defer talking.Unlock()
	if name == "stop" || name == "cancel" {
		return hush(name == "cancel")
	}
	if talking.how != "" {
		hush(true)
	}
	if w := windows.GetForegroundWindow(); uintptr(w) != field.Load() { // the words go to whatever is in front
		return errors.New("Duskgrass has to be in front to listen")
	}
	switch name {
	case "here":
		if err := listen(windows.HWND(field.Load()), 0); err != nil {
			return err
		}
	case "quick":
		if !running("claude.exe") {
			return errTalk
		}
		rightCtrl(true)
	case "handy":
		if handy() == "" {
			return errTalk
		}
		if !running("handy.exe") {
			if err := tellHandy("--start-hidden", "--no-tray"); err != nil {
				return err
			}
			time.Sleep(2500 * time.Millisecond)
		}
		if err := tellHandy("--toggle-transcription"); err != nil {
			return err
		}
	default:
		return errUnknown
	}
	talking.how = name
	var limit *time.Timer
	limit = time.AfterFunc(115*time.Second, func() { // Quick Write itself stops after two minutes; a key must never stay down
		talking.Lock()
		defer talking.Unlock()
		if talking.limit == limit {
			hush(false)
		}
	})
	talking.limit = limit
	return nil
}

func hush(drop bool) (err error) { // the caller holds the lock
	switch talking.how {
	case "here":
		stopListening(!drop)
	case "quick":
		rightCtrl(false)
	case "handy":
		if drop {
			err = tellHandy("--cancel")
		} else {
			err = tellHandy("--toggle-transcription")
		}
	}
	if talking.limit != nil {
		talking.limit.Stop()
	}
	talking.how, talking.limit = "", nil
	return err
}
