package wheel

import (
	"strings"
	"testing"

	"field/convert"
)

func each(l []*Slice, f func(*Slice)) {
	for _, s := range l {
		if s != nil {
			f(s)
			each(s.Ring, f)
		}
	}
}

func full() Now {
	n := Now{App: "Code", Text: true, Modes: []string{"Game", "Work", "AI", "Learn", "Relax"}, Warmup: true, Games: []string{"One", "Two"}, Places: []string{"Business"}, Apps: []string{"Zen"}, Server: []string{"terminal"}, Layouts: []string{"desk"}, Session: "One", Jobs: []string{"morning"}}
	for range 9 {
		n.Keys = append(n.Keys, Shortcut{"Next file", "Alt+D", "Ctrl+PageDown"})
	}
	return n
}

func TestPlacesNeverMove(t *testing.T) {
	a, b := Build(Now{}), Build(full())
	for _, w := range []*Wheel{a, b} {
		if len(w.Ring) != Slots {
			t.Fatal("the first ring has", len(w.Ring))
		}
		each(w.Ring, func(s *Slice) {
			if s.Ring != nil && len(s.Ring) != Slots {
				t.Error(s.Label, "has", len(s.Ring))
			}
		})
	}
	for i := 1; i < Slots; i++ { // the first is named after the program in front
		if a.Ring[i].Label != b.Ring[i].Label {
			t.Error("place", i, "was", a.Ring[i].Label, "and is", b.Ring[i].Label)
		}
	}
}

func TestEveryChoiceRunsItsOwnThing(t *testing.T) {
	w := Build(full())
	seen := map[int]bool{}
	each(w.Ring, func(s *Slice) {
		if s.Ring != nil || s.Off {
			if s.ID != 0 {
				t.Error(s.Label, "has a number and runs nothing")
			}
			return
		}
		r, ok := w.Run(s.ID)
		if !ok || seen[s.ID] || r != s.run {
			t.Error(s.Label, "is number", s.ID)
		}
		seen[s.ID] = true
	})
	if _, ok := w.Run(0); ok {
		t.Error("nothing has the number 0")
	}
	if _, ok := w.Run(len(seen) + 1); ok {
		t.Error("a number past the last runs something")
	}
}

func TestALongSetKeepsEveryKey(t *testing.T) {
	n := 0
	each(Build(full()).Ring[0].Ring, func(s *Slice) {
		if s.Ring == nil {
			n++
		}
	})
	if n != 9 {
		t.Fatal(n, "of 9 keys are on the wheel")
	}
}

func TestAProgramWithoutASetGetsTheUsualKeys(t *testing.T) {
	w := Build(Now{})
	r, _ := w.Run(w.Ring[0].Ring[0].ID)
	if w.Title != "This program" || r.Kind != "keys" || r.What != "Ctrl+C" {
		t.Fatal(w.Title, r)
	}
}

func TestEveryMakingIsUnderstoodByTheConverter(t *testing.T) {
	for _, m := range makings {
		if _, err := convert.Parse(m.words); err != nil {
			t.Error(m.words, err)
		}
	}
}

func TestOnlyWhatFitsEveryCopiedFileIsOffered(t *testing.T) {
	labels := func(kinds ...string) (l []string) {
		var n Now
		for _, k := range kinds {
			n.Files = append(n.Files, File{Kind: k})
		}
		for _, s := range made(n) {
			l = append(l, s.Label)
		}
		return
	}
	if l := labels("picture", "sound"); len(l) != 0 {
		t.Error("a picture and a song", l)
	}
	if l := labels(""); len(l) != 0 {
		t.Error("a file of no known kind", l)
	}
	if l := labels("sound"); len(l) != 2 || l[0] != "To MP3" {
		t.Error("a song", l)
	}
	if l := labels("picture", "pdf"); len(l) == 0 || l[0] != "Join into one PDF" {
		t.Error("a picture and a PDF", l)
	}
}

// Every key Duskgrass takes for itself is also a place on the wheel, which shows the key in its middle.
func TestEveryKeyOfDuskgrassIsOnTheWheel(t *testing.T) {
	hints := " "
	each(Build(full()).Ring, func(s *Slice) { hints += s.Hint + " | " })
	const m = "Ctrl + Alt + Shift + "
	for _, key := range []string{"Win + `", "Alt + Space", "The Windows key", "Win + X", "Win + Ctrl + T", "Win + Shift + C", "Ctrl + Alt + D", "Ctrl + Alt + C", "Ctrl + Alt + F", m + "2", m + "3", m + "4",
		m + "1", m + "5", m + "6", m + "9", m + "0", m + "Left", m + "Right", m + "Up", m + "Down"} {
		if !strings.Contains(hints, key) {
			t.Error(key, "is not on the wheel")
		}
	}
}
