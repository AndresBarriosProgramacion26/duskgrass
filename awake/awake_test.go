package awake

import (
	"testing"
	"time"
)

func TestTake(t *testing.T) {
	now := time.Date(2026, 12, 23, 22, 0, 0, 0, time.UTC)
	for words, want := range map[string]int64{
		"on": Always, "off": 0, "60": now.Add(time.Hour).UnixMilli(), "30 minutes": now.Add(30 * time.Minute).UnixMilli(),
		"until 23:30": now.Add(90 * time.Minute).UnixMilli(), "until 7 am": now.Add(9 * time.Hour).UnixMilli(),
	} {
		p := Plan{Until: 5}
		if err := p.Take(words, now); err != nil || p.Until != want {
			t.Errorf("%q: %d, %v, want %d", words, p.Until, err, want)
		}
	}
	for _, words := range []string{"", "0", "100000", "until soon", "forever"} {
		p := Plan{Until: 5}
		if p.Take(words, now) == nil || p.Until != 5 {
			t.Errorf("%q was taken", words)
		}
	}
}

func TestWant(t *testing.T) {
	now := time.Now()
	var p Plan
	check := func(name string, working, system, screen bool) {
		t.Helper()
		if a, b := p.Want(now, working); a != system || b != screen {
			t.Errorf("%s: %v %v", name, a, b)
		}
	}
	check("nothing", false, false, false)
	check("working", true, true, false)
	p.Take("screen on", now)
	check("screen held", false, true, true)
	p.Take("off", now)
	check("off, the screen choice does not hold on its own", true, true, false)
	p.Take("1", now)
	now = now.Add(2 * time.Minute)
	check("the time is over", false, false, false)
}
