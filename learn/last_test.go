package learn

import (
	"testing"
	"time"
)

// Only what worked can be given a name, and a saved job opens only the program it was saved with.
func TestOnlyACleanRunCanBeNamed(t *testing.T) {
	var l Last
	now, k := time.Now(), Key{"app", "Zen"}
	l.Going("1", []Key{k, {"mute", ""}})
	if _, err := l.Take(now); err != ErrGoing {
		t.Error("named while going", err)
	}
	l.Ended("1", false, now) // a step failed, was refused or was stopped
	if _, err := l.Take(now); err != ErrNothing {
		t.Error("a run that did not work was kept", err)
	}
	l.Going("2", []Key{k})
	l.Ended("other", true, now)
	l.Ended("2", true, now)
	if got, err := l.Take(now); err != nil || len(got) != 1 {
		t.Error(got, err)
	}
	l.Asked(Key{"bin-empty", ""}) // no yes, or a no
	l.Yes(Key{"restart", ""}, now)
	if _, err := l.Take(now); err != ErrGoing {
		t.Error("named without its yes", err)
	}
	l.Yes(Key{"bin-empty", ""}, now)
	if got, err := l.Take(now); err != nil || got[0].Action != "bin-empty" {
		t.Error(got, err)
	}
	if _, err := l.Take(now.Add(time.Hour)); err != ErrNothing {
		t.Error("too old", err)
	}
}

func TestStill(t *testing.T) {
	if !Still("Notepad", nil, []string{"Notepad"}) {
		t.Error("the same program")
	}
	if Still("Notepad", nil, []string{"Notepad++"}) || Still("Notepad", nil, nil) {
		t.Error("ran on with another program, or none")
	}
}
