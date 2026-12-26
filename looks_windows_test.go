package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"field/procs"
)

/*
What each repeated look at the PC costs, so that they are ranked by figures and not by guess. On Windows:

	go test -run ^$ -bench Looks -benchmem
*/
func BenchmarkLooks(b *testing.B) {
	var held procs.Snapshot
	seenPrograms := map[[2]int64]bool{}
	for _, l := range []struct {
		name string
		look func()
	}{
		{"keyHook_every500ms", func() { gaming() }},
		{"playing", func() { playing() }},
		{"covered_every1s", func() { covered() }},
		{"windowList_every700ms", func() { openWindows() }},
		{"processByName", func() { running("claude.exe") }},
		{"drives", func() { drives() }},
		{"processList_direct", func() { held.Read() }},
		{"dayFiles", func() { c := cloudDrive(drives()); day(c); briefFile(c) }},
		{"modesAndApps", func() { modes(); appCommands() }},
		{"talkers", func() { talkers() }},
		{"sound", func() { sound() }},
		{"options", func() { options(settings{}) }},
		{"programsFull_as_on_the_Running_page", func() { runNow.at = time.Now().Add(-2 * time.Second); runNow.read() }},
		{"watchLook_every2s", func() { lookAtPrograms(seenPrograms) }},
		{"broken_every30s", func() { findBroken() }},
	} {
		b.Run(l.name, func(b *testing.B) {
			for b.Loop() {
				l.look()
			}
		})
	}
}

func TestAProcessIsFoundByName(t *testing.T) {
	me, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if !running(strings.ToUpper(filepath.Base(me))) || running("no-such-program.exe") {
		t.Fatal("the list of processes was read wrong")
	}
	if _, read := anyProcess(func(string) bool { return false }); !read {
		t.Fatal("the list of processes was not read")
	}
}
