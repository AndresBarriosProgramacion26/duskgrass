//go:build windows

// The made-up parts around the program for test/five.js, told by its own name which one to be: ModeSwitch.exe writes down the mode it was given,
// claude.exe takes a moment, makes a file and answers, and steam.exe writes down what it was called with and shows a window that takes the whole screen, as games do.
package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

func main() {
	exe, _ := os.Executable()
	dir, name := filepath.Split(exe)
	said := strings.Join(os.Args[1:], " ")
	switch strings.ToLower(name) {
	case "modeswitch.exe":
		os.WriteFile(filepath.Join(dir, "state.txt"), []byte("2026-12-23T10:00:00 "+said), 0o600)
	case "claude.exe":
		in, _ := io.ReadAll(os.Stdin)
		os.WriteFile("../seen.txt", []byte(said+"\n"+string(in)+"\n"+strings.Join(os.Environ(), "\n")), 0o600)
		fmt.Println(`{"type":"system","subtype":"init","session_id":"s-1"}`)
		time.Sleep(3 * time.Second)
		os.WriteFile("Plan.md", []byte("x"), 0o600)
		fmt.Println(`{"type":"result","subtype":"success","is_error":false,"result":"The answer.","session_id":"s-1"}`)
	case "steam.exe":
		os.WriteFile(filepath.Join(dir, "called.txt"), []byte(said), 0o600)
		game()
	}
}

// game stays until somebody ends it.
func game() {
	runtime.LockOSThread()
	user := syscall.NewLazyDLL("user32.dll")
	call := func(name string, a ...uintptr) uintptr { r, _, _ := user.NewProc(name).Call(a...); return r }
	text := func(s string) uintptr { p, _ := syscall.UTF16PtrFromString(s); return uintptr(unsafe.Pointer(p)) }
	const popup, visible, appWindow = 0x80000000, 0x10000000, 0x40000
	w := call("CreateWindowExW", appWindow, text("Static"), text("Made-up game"), popup|visible, 0, 0, call("GetSystemMetrics", 0), call("GetSystemMetrics", 1), 0, 0, 0, 0)
	call("SetForegroundWindow", w)
	var msg [12]uintptr
	for int32(call("GetMessageW", uintptr(unsafe.Pointer(&msg[0])), 0, 0, 0)) > 0 {
		call("DispatchMessageW", uintptr(unsafe.Pointer(&msg[0])))
	}
}
