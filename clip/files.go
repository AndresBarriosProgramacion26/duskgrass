//go:build windows

package clip

import (
	"encoding/binary"
	"errors"
	"runtime"
	"time"
	"unsafe"

	"field/dropfiles"

	"golang.org/x/sys/windows"
)

const hdrop = 15

// The clipboard says with this whether the files are to be copied or moved.
const effect = "Preferred DropEffect"

func opened() bool {
	for range 10 { // another program may still hold it
		if r, _, _ := openClipboard.Call(0); r != 0 {
			return true
		}
		time.Sleep(20 * time.Millisecond)
	}
	return false
}

// PutFiles puts files on the clipboard as File Explorer does, so that any program can paste them.
func PutFiles(paths []string, cut bool) error {
	failed := errors.New("They could not be put on the clipboard")
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if !opened() {
		return failed
	}
	defer closeClipboard.Call()
	user32.NewProc("EmptyClipboard").Call()
	way := make([]byte, 4)
	binary.LittleEndian.PutUint32(way, 1|4) // copy, or a link
	if cut {
		binary.LittleEndian.PutUint32(way, 2)
	}
	for _, f := range []struct {
		format uintptr
		b      []byte
	}{{hdrop, dropfiles.Pack(paths)}, {format(effect), way}} {
		h, _, _ := kernel32.NewProc("GlobalAlloc").Call(2, uintptr(len(f.b)))
		if h == 0 {
			return failed
		}
		p, _, _ := globalLock.Call(h)
		if p == 0 {
			kernel32.NewProc("GlobalFree").Call(h)
			return failed
		}
		windows.WriteProcessMemory(windows.CurrentProcess(), p, (*byte)(unsafe.Pointer(&f.b[0])), uintptr(len(f.b)), nil)
		globalUnlock.Call(h)
		if r, _, _ := user32.NewProc("SetClipboardData").Call(f.format, h); r == 0 {
			kernel32.NewProc("GlobalFree").Call(h)
			return failed
		}
	}
	return nil
}

// Files gives the files on the clipboard, and whether they were cut. None is no error.
func Files() (paths []string, cut bool) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if !opened() {
		return nil, false
	}
	defer closeClipboard.Call()
	if !has(hdrop) {
		return nil, false
	}
	paths = dropfiles.Paths(bytes(hdrop, 4<<20))
	if way := bytes(format(effect), 64); len(way) >= 4 {
		cut = way[0]&2 != 0
	}
	return paths, cut
}
