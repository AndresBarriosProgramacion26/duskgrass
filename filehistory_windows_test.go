package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

// The watching, as it runs: what is there is copied, a later save is copied within seconds, and what is left alone is not.
func TestSavesAreCopied(t *testing.T) {
	dir := t.TempDir()
	old := versionedFolders
	versionedFolders = func() []string { return []string{dir} }
	defer func() { versionedFolders = old }()
	defer versionStore().Clear()
	prices := filepath.Join(dir, "prices.csv")
	if err := os.WriteFile(prices, []byte("paper,120"), 0o600); err != nil {
		t.Fatal(err)
	}
	stop, err := windows.CreateEvent(nil, 1, 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	changed := make(chan string, 256)
	ended := make(chan bool)
	go func() { watchFolder(dir, stop, changed); ended <- true }()
	go copyAsSaved(stop, changed)
	defer func() {
		windows.SetEvent(stop)
		select {
		case <-ended:
		case <-time.After(5 * time.Second):
			t.Error("the watching did not end")
		}
	}()
	copies := func(name string) int {
		for _, f := range versionStore().List(name, 10) {
			return len(f.Versions)
		}
		return 0
	}
	wait := func(name string, n int) {
		t.Helper()
		for end := time.Now().Add(20 * time.Second); copies(name) < n; time.Sleep(200 * time.Millisecond) {
			if time.Now().After(end) {
				t.Fatal(name, "has", copies(name), "copies, not", n)
			}
		}
	}
	wait("prices.csv", 1)
	os.Mkdir(filepath.Join(dir, "sub"), 0o700)
	os.WriteFile(filepath.Join(dir, "sub", "letter.txt"), []byte("draft"), 0o600)
	os.WriteFile(filepath.Join(dir, "~$lock"), []byte("x"), 0o600)
	os.WriteFile(prices, []byte(""), 0o600)
	wait("letter.txt", 1)
	wait("prices.csv", 2)
	if n := copies("~$lock"); n != 0 {
		t.Fatal("a lock file was copied")
	}
	v := versionStore().List("prices.csv", 1)[0].Versions
	if err := versionStore().Restore(v[1].ID); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(prices); string(b) != "paper,120" {
		t.Fatalf("got %q", b)
	}
}
