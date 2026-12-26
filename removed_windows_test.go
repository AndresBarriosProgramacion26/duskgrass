//go:build windows

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestARemovedProgramsNameDoesNotOpenAnother(t *testing.T) {
	programsHere.Lock()
	was, at := programsHere.list, programsHere.at
	programsHere.list, programsHere.at = []installed{{"Example Paint Shop Pro", "x"}}, time.Now()
	programsHere.Unlock()
	programsSeen.Store("example paint", true)
	defer func() {
		programsHere.Lock()
		programsHere.list, programsHere.at = was, at
		programsHere.Unlock()
		programsSeen.Delete("example paint")
	}()
	if err := startAny("Example Paint"); err == nil || !strings.Contains(err.Error(), "not installed any more") {
		t.Fatal(err)
	}
}

func TestSeenProgramsAreKeptAcrossARestart(t *testing.T) {
	old, _ := os.ReadFile(seenPath())
	defer os.WriteFile(seenPath(), old, 0o600)
	os.MkdirAll(filepath.Dir(seenPath()), 0o700)
	noteSeen([]installed{{"Example Brush", "x"}})
	programsSeen.Delete("example brush") // as after a restart
	if removed("example brush") {
		t.Fatal("still held in memory")
	}
	readSeen()
	defer programsSeen.Delete("example brush")
	if !removed("example brush") {
		t.Fatal("not read back from disk")
	}
}
