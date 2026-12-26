//go:build windows

package binds

import (
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	user32     = windows.NewLazySystemDLL("user32.dll")
	register   = user32.NewProc("RegisterHotKey")
	unregister = user32.NewProc("UnregisterHotKey")
	sendInput  = user32.NewProc("SendInput")
	keyState   = user32.NewProc("GetAsyncKeyState")
	scanCode   = user32.NewProc("MapVirtualKeyW")
)

// Windows is the real System. The window gets a WM_HOTKEY message for each key.
type Windows struct{ Window func() windows.HWND }

func (w Windows) Take(id int, with, key uint16) bool {
	ok, _, _ := register.Call(uintptr(w.Window()), uintptr(id), uintptr(with), uintptr(key))
	return ok != 0
}

func (w Windows) Free(id int) { unregister.Call(uintptr(w.Window()), uintptr(id)) }

func (Windows) Held() (down []uint16) {
	for _, k := range []uint16{0xA0, 0xA1, 0xA2, 0xA3, 0xA4, 0xA5, 0x5B, 0x5C} { // left and right Shift, Ctrl, Alt, Windows
		if s, _, _ := keyState.Call(uintptr(k)); s&0x8000 != 0 {
			down = append(down, k)
		}
	}
	return
}

func (Windows) Send(l []Stroke) {
	type input struct {
		kind, _   uint32
		key, scan uint16
		flags     uint32
		_         [24]byte
	}
	in := make([]input, len(l))
	for i, s := range l {
		scan, _, _ := scanCode.Call(uintptr(s.Key), 0)
		in[i] = input{kind: 1, key: s.Key, scan: uint16(scan)}
		if s.Key >= 0x21 && s.Key <= 0x28 || s.Key == 0x2D || s.Key == 0x2E || s.Key == 0x5B || s.Key == 0x5C || s.Key == 0xA3 || s.Key == 0xA5 {
			in[i].flags = 1 // these share their number with the number pad or the left side
		}
		if s.Up {
			in[i].flags |= 2
		}
	}
	if len(in) > 0 { // all in one go, so nothing typed can come in between
		sendInput.Call(uintptr(len(in)), uintptr(unsafe.Pointer(&in[0])), unsafe.Sizeof(in[0]))
	}
}

func (Windows) Running(guarded func(exe string) bool) bool {
	s, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return true // not known, so nothing is held
	}
	defer windows.CloseHandle(s)
	var e windows.ProcessEntry32
	e.Size = uint32(unsafe.Sizeof(e))
	for err = windows.Process32First(s, &e); err == nil; err = windows.Process32Next(s, &e) {
		if guarded(strings.ToLower(windows.UTF16ToString(e.ExeFile[:]))) {
			return true
		}
	}
	return false
}
