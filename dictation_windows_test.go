//go:build windows

package main

import (
	"context"
	"encoding/binary"
	"os"
	"runtime"
	"strings"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"field/draw"
	"field/fetch"
)

type recording struct{ left []int16 }

// take gives the recording a tenth of a second at a time, faster than it was spoken.
func (r *recording) take() []int16 {
	n := min(len(r.left), 3200)
	s := r.left[:n]
	r.left = r.left[n:]
	return append([]int16(nil), s...)
}
func (r *recording) close() {}

// Dictation from a recording into a real text box, and never into a password box. It needs the engine and the model where
// a build has them (the engine built in, the model in data\speech beside the test program), and DUSKGRASS_SPOKEN naming a file of 16-bit sound at 16 kHz.
//
//	go test -c -o <folder>\t.exe . && <folder>\t.exe -test.run Dictation -test.v
func TestDictationIntoABox(t *testing.T) {
	file := os.Getenv("DUSKGRASS_SPOKEN")
	// on a fresh install, the model comes the way the question's yes brings it
	if os.Getenv("DUSKGRASS_FETCH") != "" && !speechReady() {
		if exists(hearExe()) {
			t.Error("this is not a fresh install: the engine is already unpacked")
		}
		m := &fetch.Manager{Dir: speechDir(), State: data("speech-test.json"), Room: freeRoom}
		if err := draw.Get(context.Background(), m, speechFiles, func(int64, int64) {}); err != nil {
			t.Fatal(err)
		}
		t.Log("the speech model was downloaded and matched its checksums")
	}
	if file == "" || !dictationReady() {
		t.Skip("needs a recording, the engine and the model", file, exists(hearExe()), speechReady(), here())
	}
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	sound := make([]int16, len(raw)/2)
	for i := range sound {
		sound[i] = int16(binary.LittleEndian.Uint16(raw[2*i:]))
	}
	hearing = func() (ear, error) { return &recording{sound}, nil }

	runtime.LockOSThread()
	box := func(style uintptr) windows.HWND { // ponytail: a bare edit control is window enough for this
		w, _ := call(user32.NewProc("CreateWindowExW"), 0, uintptr(unsafe.Pointer(u16("EDIT"))), 0, 0x10CF0000|style, 50, 50, 700, 300, 0, 0, 0, 0)
		call(user32.NewProc("SetForegroundWindow"), w)
		call(user32.NewProc("SetFocus"), w)
		return windows.HWND(w)
	}
	pump := func(d time.Duration) {
		var m message
		for end := time.Now().Add(d); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
			for {
				r, _ := call(user32.NewProc("PeekMessageW"), uintptr(unsafe.Pointer(&m)), 0, 0, 0, 1)
				if r == 0 {
					break
				}
				call(user32.NewProc("TranslateMessage"), uintptr(unsafe.Pointer(&m)))
				call(user32.NewProc("DispatchMessageW"), uintptr(unsafe.Pointer(&m)))
			}
		}
	}
	text := func(w windows.HWND) string {
		b := make([]uint16, 4000)
		call(user32.NewProc("GetWindowTextW"), uintptr(w), uintptr(unsafe.Pointer(&b[0])), 4000)
		return windows.UTF16ToString(b)
	}

	w := box(0x4) // ES_MULTILINE
	pump(300 * time.Millisecond)
	if err := listen(w, 0); err != nil {
		t.Fatal(err)
	}
	pump(time.Duration(len(sound)/32000+1) * time.Second)
	said := time.Now()
	stopListening(true)
	for dictationBusy() && time.Since(said) < time.Minute {
		pump(100 * time.Millisecond)
	}
	pump(500 * time.Millisecond)
	got := text(w)
	t.Logf("typed %v after the end of speech: %q", time.Since(said).Round(100*time.Millisecond), got)
	if len(strings.Fields(got)) < 5 {
		t.Error("too little was typed")
	}

	call(user32.NewProc("DestroyWindow"), uintptr(w))
	p := box(0x20) // ES_PASSWORD
	pump(300 * time.Millisecond)
	if err := listen(p, 0); err == nil || !strings.Contains(err.Error(), "password") {
		t.Error("a password box was listened for:", err)
		stopListening(false)
		for dictationBusy() {
			pump(100 * time.Millisecond)
		}
	}
	if err := typeInto(p, "secret words"); err == nil {
		t.Error("typing into a password box was allowed")
	}
	if text(p) != "" {
		t.Error("something is in the password box")
	}
	restEngine()
}
