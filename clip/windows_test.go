//go:build windows

package clip

import (
	"os"
	"testing"
	"time"
)

// It changes what is on the clipboard, so it only runs when asked to.
func TestClipboard(t *testing.T) {
	if os.Getenv("TRY_CLIPBOARD") == "" {
		t.Skip("it would change the clipboard")
	}
	got := make(chan string, 10)
	stop, err := Listen(func(s string) { got <- s })
	if err != nil {
		t.Fatal(err)
	}
	next := func() string {
		select {
		case s := <-got:
			return s
		case <-time.After(700 * time.Millisecond):
			return "nothing"
		}
	}
	next() // what was there before
	if err := Put("ආයුබෝවන්\r\nline two", false); err != nil {
		t.Fatal(err)
	}
	if s := next(); s != "ආයුබෝවන්\r\nline two" {
		t.Fatalf("%q", s)
	}
	if err := Put("private", true); err != nil {
		t.Fatal(err)
	}
	if s := next(); s != "nothing" {
		t.Fatalf("a private copy was read: %q", s)
	}
	if s, ok := read(0); ok {
		t.Fatalf("%q", s)
	}
	stop()
	time.Sleep(200 * time.Millisecond)
	Put("later", false)
	if s := next(); s != "nothing" {
		t.Fatalf("still listening: %q", s)
	}
	if stop, err = Listen(func(s string) { got <- s }); err != nil {
		t.Fatal("a second time:", err)
	}
	Put("again", false)
	if s := next(); s != "again" {
		t.Fatalf("%q", s)
	}
	stop()
}
