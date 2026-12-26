//go:build windows

package main

import (
	"os"
	"slices"
	"testing"
	"time"
	"unsafe"

	"field/past"
	"field/procs"
)

func TestDiskCountIsAsWindowsHasIt(t *testing.T) {
	var c diskCount
	if unsafe.Sizeof(c) != 88 || unsafe.Offsetof(c.at) != 56 || unsafe.Offsetof(c.number) != 64 {
		t.Error(unsafe.Sizeof(c), unsafe.Offsetof(c.at))
	}
}

// TestCrowd keeps one thread busy and writes to a file, and has to find itself.
func TestCrowd(t *testing.T) {
	c := crowd{titles: map[string]string{}}
	c.look(time.Now())
	f, err := os.CreateTemp("", "field")
	if err != nil {
		t.Fatal(err)
	}
	defer os.Remove(f.Name())
	defer f.Close()
	b := make([]byte, 1<<20)
	for end := time.Now().Add(1500 * time.Millisecond); time.Now().Before(end); {
		f.WriteAt(b, 0)
	}
	began := time.Now()
	who := c.look(time.Now())
	t.Log(time.Since(began), who)
	if len(who["processor"]) == 0 || who["processor"][0].Much <= 0 {
		t.Error("nobody worked")
	}
	if !slices.ContainsFunc(c.last, func(p procs.Proc) bool { return p.Moved > 0 }) {
		t.Log("Wine doesn't count what programs write")
	} else if len(who["disk"]) == 0 {
		t.Error("nobody wrote")
	}
	c.rest()
	if c.last != nil || len(c.titles) != 0 {
		t.Error("it holds on to what it saw")
	}
}

func TestPastIsThereAfterAStart(t *testing.T) {
	defer os.Remove(data(pastFile))
	began := time.Now().Add(-time.Hour).Truncate(time.Millisecond)
	loadPast(began)
	who := func(string) []past.Who { return []past.Who{{Title: "Music", Much: 60}} }
	for i := range 4 {
		spells.Add(began.Add(time.Duration(i)*past.Every), past.Load{Processor: 99}, who)
	}
	leavePast() // Duskgrass ends in the middle of it
	spells.Log, spells.stop = past.Log{}, false
	loadPast(time.Now())
	if l := spells.All(); len(l) != 1 || l[0].Who[0].Title != "Music" || l[0].Now || !spells.since.Equal(began) {
		t.Error(l, spells.since)
	}
	_, forget, _ := forgetPastPlan(nil, "")
	if err := forget(); err != nil || exists(data(pastFile)) || len(spells.All()) != 0 {
		t.Error("it is not forgotten", err)
	}
	spells.Log = past.Log{}
}
