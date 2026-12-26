package main

import (
	"os"
	"slices"
	"testing"

	"field/tune"
)

// Changes each of Windows' own settings and puts it back, so it runs only where that is wanted: DUSKGRASS_TUNE=1.
func TestTuneOnThisWindows(t *testing.T) {
	if os.Getenv("DUSKGRASS_TUNE") != "1" {
		t.Skip("it changes this PC for a moment; set DUSKGRASS_TUNE=1")
	}
	for i := range tune.All {
		s := &tune.All[i]
		was, ok := rawOf(s)
		if !ok {
			t.Errorf("%s: Windows does not say", s.ID)
			continue
		}
		now := s.Value(was)
		to := 1 - min(now, 1)
		if len(s.Choices) > 0 {
			to = s.Choices[0].Value
			if to == now {
				to = s.Choices[1].Value
			}
		}
		if err := putRaw(s, s.Raw(to, was)); err != nil {
			t.Errorf("%s to %d: %v", s.ID, to, err)
		}
		if got, _ := rawOf(s); s.Value(got) != to {
			t.Errorf("%s is %v, not %d", s.ID, got, to)
		}
		if err := tuneBack(s.ID); err != nil {
			t.Errorf("%s back: %v", s.ID, err)
		}
		if got, _ := rawOf(s); !slices.Equal(got, was) {
			t.Errorf("%s is %v, and was %v", s.ID, got, was)
		}
		t.Log(s.ID, was, "to", to, "and back")
	}
	if n := tuneNote(); len(n) != 0 {
		t.Error("still noted:", n)
	}

	zone := zoneNow()
	other := "Tokyo Standard Time"
	if zone.ID == other {
		other = "UTC"
	}
	if err := setZone(other); err != nil {
		t.Error("the time zone:", err)
	} else if err := setZone(zone.ID); err != nil || zoneNow() != zone {
		t.Error("the time zone back:", err, zoneNow())
	}

	for _, s := range mayUse() {
		to := map[bool]string{true: "on", false: "off"}
		for _, on := range []bool{!s.Others, s.Others} {
			if err := setMayUse(s.ID + "|others|" + to[on]); err != nil {
				t.Error(s.ID, err)
			}
			if i := slices.IndexFunc(mayUse(), func(n sense) bool { return n.ID == s.ID }); mayUse()[i].Others != on {
				t.Error(s.ID, "did not become", to[on])
			}
		}
		t.Log(s.ID, "whole PC off:", s.Whole, "on:", s.On, "others:", s.Others, len(s.Apps), "apps", len(s.Programs), "programs")
	}
}
