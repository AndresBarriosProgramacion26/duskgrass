package learn

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func spoken(k Key) string { return k.Name }

var programs = []string{"Pad", "Player", "Painter", "Browser"}

func find(action, name string) (Key, bool) {
	for _, p := range programs {
		if action == "app" && strings.EqualFold(p, name) {
			return Key{"app", p}, true
		}
	}
	return Key{}, false
}

func TestPattern(t *testing.T) {
	p, now := filepath.Join(t.TempDir(), "learned.json"), at(14, 9, 0)
	Heard(p, "fire up pad", Key{"app", "Pad"}, now)
	Heard(p, "fire up player", Key{"app", "Player"}, now)
	if _, ok := Propose(p, spoken, now); ok {
		t.Fatal("two cases are no pattern, and once is not sure")
	}
	Heard(p, "fire up painter", Key{"app", "Painter"}, now)
	q, ok := Propose(p, spoken, now)
	if !ok || q.Like == nil || q.Like.Before != "fire up" || len(q.Like.From) != 3 {
		t.Fatalf("%+v", q)
	}
	if _, _, ok := Match(p, "fire up browser", spoken, find, now); ok {
		t.Fatal("ran without a yes")
	}
	if _, again := Propose(p, spoken, now); again {
		t.Fatal("asked twice")
	}
	Use(p, q.ID, now)
	// the same results as the AI on every recorded case, and on a name it never saw
	for _, c := range []struct{ said, name string }{{"fire up pad", "Pad"}, {"fire up player", "Player"}, {"fire up painter", "Painter"}, {"Fire up Browser!", "Browser"}} {
		k, _, ok := Match(p, c.said, spoken, find, now)
		if exact := c.said != "Fire up Browser!"; ok == exact { // recorded words are the phrase's own business
			t.Fatalf("%q: %v %v", c.said, k, ok)
		}
		if ok && k.Name != c.name {
			t.Fatalf("%q: %v", c.said, k)
		}
	}
	for _, said := range []string{"fire up the roof", "close browser", "fire up browser and pad"} {
		if k, _, ok := Match(p, said, spoken, find, now); ok {
			t.Fatalf("%q did %v", said, k)
		}
	}
	// a case the AI read otherwise, and the pattern is none
	Heard(p, "fire up pad now", Key{"app", "Pad"}, now)
	Heard(p, "fire up the old one", Key{"app", "Player"}, now)
	if _, _, ok := Match(p, "fire up browser", spoken, find, now); ok {
		t.Fatal("it does not agree with a recorded case")
	}
	Drop(p, "fire up the old one", now)
	Drop(p, "fire up pad now", now)
	Failed(p, q.ID, now)
	if _, _, ok := Match(p, "fire up browser", spoken, find, now); ok {
		t.Fatal("it failed, and still runs")
	}
	later := now.Add(rests + 1)
	if _, _, ok := Match(p, "fire up browser", spoken, find, later); !ok {
		t.Fatal("it does not come back after its rest")
	}
	Remove(p, q.ID, later)
	Use(p, q.ID, later)
	if _, _, ok := Match(p, "fire up browser", spoken, find, later); ok {
		t.Fatal("taken away, and still runs")
	}
}

func TestRoutine(t *testing.T) {
	p, now := filepath.Join(t.TempDir(), "learned.json"), at(14, 9, 0)
	steps := []Key{{"mode", "Work"}, {"app", "Pad"}, {"volume", "20"}}
	for range 2 {
		Heard(p, "desk time at 20", steps[0], now, steps[1:]...)
		Heard(p, "desk time quieter", steps[0], now, steps[1:]...) // the number was not said
		Heard(p, "tidy up and go", Key{"mode", "Work"}, now, Key{"bin-empty", ""})
	}
	q, ok := Propose(p, spoken, now)
	if !ok || q.Words == nil || q.Words.Said != "desk time at 20" {
		t.Fatalf("%+v", q)
	}
	if _, more := Propose(p, spoken, now); more {
		t.Fatal("only one of these may run with no AI")
	}
	Use(p, q.ID, now)
	if got, ok := Recall(p, "desk time at 20", now); !ok || !slices.Equal(got, steps) {
		t.Fatal(got)
	}
	if b, _ := Open(p, now); b.Saved != 1 {
		t.Fatal(b.Saved)
	}
	Heard(p, "desk time at 20", Key{"mode", "Work"}, now) // another choice needs a new yes
	if _, ok := Recall(p, "desk time at 20", now); ok {
		t.Fatal("the old yes held for a new meaning")
	}
	Forget(p, "desk time at 20", now)
	for range 2 {
		Heard(p, "desk time at 20", steps[0], now)
	}
	if _, ok := Propose(p, spoken, now); ok {
		t.Fatal("taken away, and asked about again")
	}
}
