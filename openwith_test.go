//go:build windows

package main

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// Putting Duskgrass in "Open with" and taking it out again leaves the registry as it was found.
func TestOpenHere(t *testing.T) {
	if filesOn() {
		t.Skip("this PC already opens files with this test's own name")
	}
	other := classes + `.txt\OpenWithProgids`
	if write(other, map[string]string{"Another.Program": ""}) != nil {
		t.Skip("the registry cannot be written here")
	}
	defer drop(other, "Another.Program")
	lines := func() []string { // Windows keeps lines of its own here, such as Notepad's
		k, err := registry.OpenKey(registry.CURRENT_USER, other, registry.QUERY_VALUE)
		if err != nil {
			t.Fatal(err)
		}
		defer k.Close()
		l, _ := k.ReadValueNames(0)
		slices.Sort(l)
		return l
	}
	before := lines()
	if err := setFiles(true); err != nil {
		t.Fatal(err)
	}
	if !filesOn() {
		t.Fatal("it was not listed")
	}
	if err := setFiles(false); err != nil {
		t.Fatal(err)
	}
	if filesOn() {
		t.Fatal("it is still listed")
	}
	if _, err := registry.OpenKey(registry.CURRENT_USER, `Software\Duskgrass`, registry.QUERY_VALUE); err != registry.ErrNotExist {
		t.Error("its keys were left behind", err)
	}
	if after := lines(); !slices.Equal(after, before) {
		t.Error("another program's line changed:", before, after)
	}
	if err := setFiles(false); err != nil {
		t.Error("taking it out twice:", err)
	}
}

func TestShownOnceThereIsAPage(t *testing.T) {
	p := filepath.Join(t.TempDir(), "a picture.jpg")
	os.WriteFile(p, []byte("x"), 0o600)
	h := &hub{subs: map[*sub]bool{}}
	h.showOutside(p)
	if h.toShow != p {
		t.Fatalf("kept %q", h.toShow)
	}
	s := &sub{map[string][]byte{}, make(chan struct{}, 1)}
	h.subs[s], h.mains = true, 1
	h.showOutside(p)
	if len(s.next["page"]) == 0 {
		t.Fatal("the page was not told")
	}
}

// What a second Duskgrass hands over reaches the first one once.
func TestHandOver(t *testing.T) {
	apart = "OpenTest"
	defer func() { apart = "" }()
	defer os.Remove(openNext())
	e, err := windows.CreateEvent(nil, 0, 0, u16(openFileEvent()))
	if err != nil {
		t.Fatal(err)
	}
	defer windows.CloseHandle(e)
	if !handOver(`C:\Some folder\a file.txt`) {
		t.Fatal("not handed over")
	}
	if got, _ := windows.WaitForSingleObject(e, 1000); got != windows.WAIT_OBJECT_0 {
		t.Fatal("not told")
	}
	if a, b := takeOver(), takeOver(); a != `C:\Some folder\a file.txt` || b != "" {
		t.Error(a, b)
	}
}
