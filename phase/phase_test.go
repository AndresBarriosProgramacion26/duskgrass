package phase

import (
	"testing"
	"time"
)

func TestPhases(t *testing.T) {
	var tr Tracker
	at := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)
	look := func(sec int, s Seen, want Phase) {
		t.Helper()
		if got := tr.Look(s, at.Add(time.Duration(sec)*time.Second)); got != want {
			t.Fatalf("at %d s: %s, want %s", sec, got, want)
		}
	}
	look(0, Seen{}, Working)
	look(5, Seen{Mic: true}, Working) // a dictation is not a call
	look(10, Seen{}, Working)
	look(20, Seen{Mic: true}, Working)
	look(50, Seen{Mic: true}, Call)
	look(60, Seen{Mic: true, Game: true}, Game)
	look(70, Seen{Mic: true}, Game) // out of the game for a moment
	look(80, Seen{Mic: true, Game: true}, Game)
	look(90, Seen{Mic: true}, Game)
	look(160, Seen{Mic: true}, Call)
	look(170, Seen{}, Call)
	if _, _, ok := tr.Ended(at.Add(170 * time.Second)); ok {
		t.Fatal("nothing has ended yet")
	}
	look(240, Seen{}, Working)
	from, during, ok := tr.Ended(at.Add(241 * time.Second))
	if !ok || during != "full screen" || !from.Equal(at.Add(50*time.Second)) {
		t.Fatal("the stretch", from, during, ok)
	}
	if _, _, ok := tr.Ended(at.Add(240*time.Second + Told)); ok {
		t.Fatal("old news")
	}
	look(1000, Seen{Focus: true}, Focus)
	look(1010, Seen{}, Focus)
	look(1080, Seen{}, Working)
	if _, during, _ := tr.Ended(at.Add(1081 * time.Second)); during != "focus time" {
		t.Fatal(during)
	}
}
