package learn

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

func TestNaming(t *testing.T) {
	for said, want := range map[string]string{"call that job work time": "work time", "Save those steps as “Night”.": "Night", "please call that job movie night!": "movie night"} {
		if got, ok := Naming(said); !ok || got != want {
			t.Errorf("%q gave %q %v", said, got, ok)
		}
	}
	for _, said := range []string{"save this as a PDF", "call Sam", "call that job", "what do you call that job"} {
		if got, ok := Naming(said); ok {
			t.Errorf("%q was taken for a name: %q", said, got)
		}
	}
}

func TestJob(t *testing.T) {
	p, now := filepath.Join(t.TempDir(), "learned.json"), time.Now()
	steps := []Key{{"mode", "Work"}, {"app", "Zen"}, {"volume", "30"}, {"restart", ""}}
	if replaced, err := SaveJob(p, "Work Time", steps, now); err != nil || replaced {
		t.Fatal(replaced, err)
	}
	// much later, still there, however its name is written
	name, got, ok := FindJob(p, " work  time. ", now.Add(400*24*time.Hour))
	if !ok || name != "work time" || !slices.Equal(got, steps) {
		t.Fatal(name, got, ok)
	}
	if _, _, ok := FindJob(p, "work", now); ok {
		t.Error("part of a name ran a job")
	}
	if err := Ran(p, name, now); err != nil {
		t.Fatal(err)
	}
	if replaced, err := SaveJob(p, "work time", steps[:1], now); err != nil || !replaced {
		t.Error("not replaced", err)
	}
	if b, _ := Open(p, now); len(b.Jobs) != 1 || b.Saved != 1 {
		t.Error(b.Jobs, b.Saved)
	}
	if err := ForgetJob(p, "work time", now); err != nil {
		t.Fatal(err)
	}
	if _, _, ok := FindJob(p, "work time", now); ok {
		t.Error("a forgotten job ran")
	}
}

func TestJobKeepsOnlyWhatRepeats(t *testing.T) {
	p, now := filepath.Join(t.TempDir(), "learned.json"), time.Now()
	for _, k := range []Key{{"install", "x"}, {"remove", "x"}, {"download", "x"}, {"web", "x"}, {"note", "x"}, {"files", "x"}, {"remind", "x"}, {"screen", "dimmer"}, {"none", ""}, {"answer", ""}} {
		if _, err := SaveJob(p, "n", []Key{{"mute", ""}, k}, now); err == nil {
			t.Error("saved", k)
		}
	}
	// a book written by something else names no more than could have been saved
	os.WriteFile(p, []byte(`{"jobs":[{"name":"n","steps":[{"what":"remove","name":"x"}]}]}`), 0o600)
	if _, _, ok := FindJob(p, "n", now); ok {
		t.Error("ran what can't be saved")
	}
}
