package wheel

import (
	"math"
	"testing"
	"time"
)

func spot(i int) (float64, float64) {
	a := float64(i) * 2 * math.Pi / Slots
	return Width/2 + 150*math.Sin(a), Width/2 - 150*math.Cos(a)
}

func TestWedges(t *testing.T) {
	for i := range Slots {
		if x, y := spot(i); Wedge(x, y) != i {
			t.Error("place", i, "is", Wedge(x, y))
		}
	}
	if Wedge(220, 220) != -1 || Wedge(0, 0) != -2 {
		t.Error("the middle or the outside")
	}
}

func TestRestingOpensAGroupAndTheMiddleGoesBack(t *testing.T) {
	d := NewDrag(Dragged(Now{Files: []File{{Kind: "picture"}}, Places: []string{"Business"}}))
	now := time.Now()
	over := func(i int, after time.Duration) {
		x, y := spot(i)
		now = now.Add(after)
		d.Over(x, y, now)
	}
	over(0, 0)
	if r, ok := d.Choice(); !ok || r.What != "convert to pdf" {
		t.Fatal("letting go on top gives", r, ok)
	}
	over(5, 0)
	if _, ok := d.Choice(); ok || len(d.Path) != 0 {
		t.Fatal("a group takes nothing and does not open at once")
	}
	over(5, Dwell)
	if len(d.Path) != 1 {
		t.Fatal("resting on a group did not open it")
	}
	over(0, 0)
	if r, ok := d.Choice(); !ok || r.Kind != "move" || r.What != "Business" {
		t.Fatal(r, ok)
	}
	d.Over(220, 220, now)
	d.Over(220, 220, now.Add(Dwell))
	if len(d.Path) != 0 {
		t.Fatal("the middle did not go back")
	}
	d.Over(0, 0, now)
	if _, ok := d.Choice(); ok {
		t.Fatal("outside the wheel takes nothing")
	}
}

func TestFilesFromTwoFoldersAreNotMovedOrBinned(t *testing.T) {
	each(Dragged(Now{Files: []File{{Kind: "picture"}, {Kind: "picture"}}, Apart: true, Places: []string{"Business"}}).Ring, func(s *Slice) {
		switch s.run.Kind {
		case "move", "copy", "bin", "zip", "send", "claude", "unpack":
			t.Error(s.Label, "is offered")
		}
	})
}
