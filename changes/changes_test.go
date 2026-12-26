package changes

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestLook(t *testing.T) {
	p := filepath.Join(t.TempDir(), "data", "changes.json")
	at := func(h int) time.Time { return time.Date(2026, 12, 23, h, 0, 0, 0, time.UTC) }
	game := func(v string) Item { return Item{"Setting", "game-mode", "Game Mode", v, "", ""} }
	mouse := Item{"Device", "1", "Mouse", "there", "", ""}
	look := func(h int, items ...Item) []string {
		t.Helper()
		c, err := Look(p, at(h), items)
		if err != nil {
			t.Fatal(err)
		}
		return Lines(c)
	}
	same := func(got []string, want ...string) {
		t.Helper()
		if len(got) != len(want) {
			t.Fatalf("got %q, want %q", got, want)
		}
		for i := range got {
			if got[i] != want[i] {
				t.Fatalf("got %q, want %q", got[i], want[i])
			}
		}
	}

	same(look(9, game("On"), mouse)) // the first look is only the starting point
	same(look(10, game("On"), mouse))
	off := "Setting Game Mode: On → Off (between 23 Dec 10:00 and 23 Dec 11:00)"
	same(look(11, game("Off"), mouse), off)
	// devices could not be read: the mouse is not called gone, and its last look stays at 11
	same(look(12, game("Off")), off)
	other := Item{"Device", "2", "Pad", "there", "", ""}
	same(look(13, game("Off"), other),
		"Device Mouse: gone (between 23 Dec 11:00 and 23 Dec 13:00)",
		"Device Pad: new, there (between 23 Dec 11:00 and 23 Dec 13:00)", off)

	if err := os.WriteFile(p, []byte("{broken"), 0o600); err != nil {
		t.Fatal(err)
	}
	same(look(14, game("On")))
}

func TestKeepsMost(t *testing.T) {
	p := filepath.Join(t.TempDir(), "c.json")
	var last []Change
	for i := range Most + 10 {
		v := "a"
		if i%2 == 0 {
			v = "b"
		}
		last, _ = Look(p, time.Unix(int64(i), 0), []Item{{"Setting", "x", "X", v, "", ""}})
	}
	if len(last) != Most {
		t.Fatal(len(last))
	}
}

func TestTwoWithOneKey(t *testing.T) {
	p := filepath.Join(t.TempDir(), "c.json")
	a, b := Item{"Starts with Windows", "Sync", "Sync", "on", "", ""}, Item{"Starts with Windows", "Sync", "Sync", "off", "", ""}
	for i, list := range [][]Item{{a, b}, {b, a}, {a, b}} {
		c, err := Look(p, time.Unix(int64(i), 0), list)
		if err != nil || len(c) != 0 {
			t.Fatal(c, err)
		}
	}
}
