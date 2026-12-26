//go:build windows

package main

import (
	"testing"
	"time"

	"field/quiet"
)

// TestQuietPutsBack checks that Windows gets back what it had, whatever happened meanwhile.
func TestQuietPutsBack(t *testing.T) {
	now, works := loudBell, true
	bell, ring = func() string { return now }, func(to string) bool {
		if works {
			now = to
		}
		return works
	}
	defer func() { bell, ring = readBell, putBell }()
	h := &hub{last: map[string][]byte{}, subs: map[*sub]bool{}}
	do := func(words string) {
		t.Helper()
		if err := setQuiet(h, words); err != nil {
			t.Fatal(words, err)
		}
	}
	is := func(what, want string, on bool) {
		t.Helper()
		calm.Lock()
		defer calm.Unlock()
		if now != want || quietNow().On != on {
			t.Errorf("%s: %s, %+v", what, now, quietNow())
		}
	}
	fresh := func(at string) {
		now, works = at, true
		calm.Plan, calm.read = quiet.Plan{From: "22:00", To: "07:00"}, time.Time{}
	}

	fresh(loudBell)
	do("30")
	is("on", quietBell, true)
	do("off")
	is("off", loudBell, false)

	do("30")
	calm.Until = time.Now().Add(-time.Second).UnixMilli() // it ran out
	keepQuiet()
	is("over by itself", loudBell, false)

	do("on")
	leaveQuiet()
	if now != loudBell || calm.Until != quiet.Always {
		t.Error("closing Duskgrass leaves the bell off, or forgets the plan")
	}
	keepQuiet()
	is("started again", quietBell, true)
	now = loudBell // in Windows itself
	keepQuiet()
	is("the person turned it off in Windows", loudBell, false)

	fresh(quietBell) // it was quiet before Duskgrass
	do("30")
	calm.Until = 1
	keepQuiet()
	is("what was quiet stays quiet", quietBell, true)
	do("off")
	is("until it is turned off here", loudBell, false)

	fresh(loudBell)
	works = false
	if setQuiet(h, "30") == nil || calm.On || calm.Until != 0 {
		t.Error("a refusal is not said, or leaves a plan", calm.Plan)
	}
}
