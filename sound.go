//go:build windows

package main

import (
	"errors"
	"math"
	"runtime"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

/* The volume of the speakers or headphones in use, through Windows' own audio interface. */

var errSound = errors.New("Windows did not answer about the sound")

type object struct{ methods *[32]uintptr }

//go:uintptrescapes
func (o *object) call(n int, a ...uintptr) bool {
	r, _, _ := syscall.SyscallN(o.methods[n], append([]uintptr{uintptr(unsafe.Pointer(o))}, a...)...)
	return int32(r) >= 0
}

// com gives f Windows' list of sound devices.
func com(f func(all *object)) bool {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if windows.CoInitializeEx(0, windows.COINIT_MULTITHREADED) == nil {
		defer windows.CoUninitialize()
	}
	maker, _ := windows.GUIDFromString("{BCDE0395-E52F-467C-8E3D-C4579291692E}")
	list, _ := windows.GUIDFromString("{A95664D2-9614-4F35-A746-DE8DB63617E6}")
	var all *object
	r, ok := call(windows.NewLazySystemDLL("ole32.dll").NewProc("CoCreateInstance"), uintptr(unsafe.Pointer(&maker)), 0, 23, uintptr(unsafe.Pointer(&list)), uintptr(unsafe.Pointer(&all)))
	if !ok || int32(r) < 0 || all == nil {
		return false
	}
	defer all.call(2)
	f(all)
	return true
}

func withSound(f func(*object) bool) (err error) {
	if !com(func(all *object) { err = volumeOf(all, 0, f) }) {
		return errSound
	}
	return err
}

func volumeOf(all *object, flow uintptr, f func(*object) bool) error {
	volume, _ := windows.GUIDFromString("{5CDF2C82-841E-4546-9722-0CF74078229A}")
	var device, vol *object
	if !all.call(4, flow, 1, uintptr(unsafe.Pointer(&device))) || device == nil { // the output programs use
		if flow == 1 {
			return errNoMic
		}
		return errors.New("Nothing is plugged in to play sound")
	}
	defer device.call(2)
	if !device.call(3, uintptr(unsafe.Pointer(&volume)), 23, 0, uintptr(unsafe.Pointer(&vol))) || vol == nil {
		return errSound
	}
	defer vol.call(2)
	if !f(vol) {
		return errSound
	}
	return nil
}

// Sound is what the page shows of it.
type Sound struct {
	Level int  `json:"level"`
	Mute  bool `json:"mute"`
}

func sound() *Sound {
	var level float32
	var mute int32
	if withSound(func(v *object) bool {
		return v.call(9, uintptr(unsafe.Pointer(&level))) && v.call(15, uintptr(unsafe.Pointer(&mute)))
	}) != nil {
		return nil
	}
	return &Sound{int(math.Round(float64(level) * 100)), mute != 0}
}

func setVolume(percent int) error {
	level := float32(min(max(percent, 0), 100)) / 100
	return withSound(func(v *object) bool {
		return v.call(7, uintptr(math.Float32bits(level)), 0) && v.call(14, 0, 0)
	})
}

func setMute(on bool) error {
	n := uintptr(0)
	if on {
		n = 1
	}
	return withSound(func(v *object) bool { return v.call(14, n, 0) })
}
