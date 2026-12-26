//go:build windows

package main

import (
	"bytes"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

// A real pseudo console: what is typed reaches the shell, and what it says is kept.
func TestTerminal(t *testing.T) {
	// as in the real program, a window program that has none of these
	for _, which := range []uint32{windows.STD_INPUT_HANDLE, windows.STD_OUTPUT_HANDLE, windows.STD_ERROR_HANDLE} {
		was, _ := windows.GetStdHandle(which)
		windows.SetStdHandle(which, 0)
		defer windows.SetStdHandle(which, was)
	}
	// Wine gives a child no handles of the new console by itself, so this one opens them by name
	x, err := startTerm("test", `cmd.exe /d /q /c "cmd.exe /d /q <CONIN$ >CONOUT$ 2>&1"`, "", 80, 24)
	if err != nil {
		t.Skip("no pseudo console here: ", err)
	}
	defer x.end()
	x.size(100, 30)
	var said []byte
	var n int64
	// what is typed before the shell has shown its prompt can be lost
	for end := time.Now().Add(5 * time.Second); !bytes.Contains(said, []byte(">")) && time.Now().Before(end); time.Sleep(100 * time.Millisecond) {
		b, next, _, _ := x.after(n)
		said, n = append(said, b...), next
	}
	// the answer is a word that is not in what was typed, on a line of its own, so it is not broken at the edge
	if err := x.write("echo.&echo %OS%\r"); err != nil {
		t.Fatal(err)
	}
	for end := time.After(20 * time.Second); !bytes.Contains(said, []byte("Windows_NT")); {
		b, next, done, more := x.after(n)
		said, n = append(said, b...), next
		if done {
			t.Fatalf("the shell ended: %q", said)
		}
		select {
		case <-more:
		case <-time.After(100 * time.Millisecond):
		case <-end:
			t.Fatalf("no answer: %q", said)
		}
	}
	x.write("exit\r")
	for end := time.Now().Add(10 * time.Second); ; time.Sleep(100 * time.Millisecond) {
		if _, _, done, _ := x.after(n); done {
			return
		}
		if time.Now().After(end) {
			b, _, _, _ := x.after(0)
			t.Fatalf("it did not end: %q", b)
		}
	}
}

// What a shell said is bounded, however much it says.
func TestKeptIsBounded(t *testing.T) {
	x := &term{changed: make(chan struct{})}
	for range 100 {
		x.add(make([]byte, 16<<10))
	}
	b, n, _, _ := x.after(0)
	if len(b) > mostKept+mostKept/4 || n != 100*16<<10 {
		t.Fatal(len(b), n)
	}
}
