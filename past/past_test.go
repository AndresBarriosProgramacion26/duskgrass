package past

import (
	"testing"
	"time"
)

var start = time.Date(2026, 12, 23, 14, 0, 0, 0, time.UTC)

// run takes one look every 15 seconds, and says how often something was worth storing.
func run(l *Log, from time.Time, who func(string) []Who, loads ...Load) (stored int) {
	for i, v := range loads {
		if l.Add(from.Add(time.Duration(i)*Every), v, who) {
			stored++
		}
	}
	return stored
}

func times(n int, v Load) (l []Load) {
	for range n {
		l = append(l, v)
	}
	return l
}

func TestSpell(t *testing.T) {
	asked := 0
	who := func(what string) []Who {
		asked++
		return []Who{{"Music", 60}, {"Browser", 20}, {"Tiny", 1}}
	}
	calm, busy := Load{Processor: 20, Memory: 50}, Load{Processor: 95, Memory: 50}
	var l Log
	if n := run(&l, start, who, times(40, calm)...); n != 0 || asked != 0 || len(l.All()) != 0 {
		t.Fatal("a calm PC leaves something", n, asked, l.All())
	}
	at := start.Add(10 * time.Minute)
	run(&l, at, who, times(8, busy)...)
	if a := l.All(); len(a) != 1 || !a[0].Now {
		t.Fatal("it is not shown while it goes on", a)
	}
	if n := run(&l, at.Add(2*time.Minute), who, times(8, calm)...); n != 1 {
		t.Error("stored", n, "times")
	}
	a := l.All()
	if len(a) != 1 || a[0].Now || a[0].What != "processor" || a[0].Peak != 95 || a[0].From != at.UnixMilli() || a[0].To != at.Add(7*Every).UnixMilli() {
		t.Fatal(a)
	}
	if w := a[0].Who; len(w) != 2 || w[0] != (Who{"Music", 60}) || w[1].Title != "Browser" {
		t.Error(w)
	}
}

func TestShortOnesAndGaps(t *testing.T) {
	none := func(string) []Who { return nil }
	calm, busy, less := Load{Processor: 20}, Load{Processor: 95}, Load{Processor: 75}
	var l Log
	run(&l, start, none, append(append([]Load{busy}, times(8, calm)...), times(3, less)...)...)
	if len(l.All()) != 0 {
		t.Error("one look, or a load that is only high, makes a spell", l.All())
	}
	l = Log{}
	run(&l, start, none, busy, busy, calm, less, busy, busy, calm, calm, calm, calm, calm)
	if a := l.All(); len(a) != 1 || a[0].To != start.Add(5*Every).UnixMilli() {
		t.Error("a short breath splits it", a)
	}
	l = Log{} // the PC slept for eight hours in the middle
	run(&l, start, none, busy, busy)
	run(&l, start.Add(8*time.Hour), none, busy, busy)
	if a := l.All(); len(a) != 2 || a[1].To != start.Add(Every).UnixMilli() {
		t.Error("the sleep counts as slow", a)
	}
}

func TestKindsStuckAndForgetting(t *testing.T) {
	who := func(what string) []Who { return []Who{{what + " eater", 5}} }
	var l Log
	run(&l, start, who, times(4, Load{Memory: 95, Disk: 99, Stuck: []string{"Editor"}})...)
	if !l.End() || len(l.All()) != 3 {
		t.Fatal(l.All())
	}
	for _, s := range l.All() {
		if want := map[string]string{"memory": "memory eater", "disk": "disk eater", Stuck: "Editor"}[s.What]; len(s.Who) != 1 || s.Who[0].Title != want {
			t.Error(s)
		}
	}
	l.Add(start.Add(Keeps-time.Hour), Load{}, who)
	if len(l.All()) != 3 {
		t.Error("forgotten too early")
	}
	l.Add(start.Add(Keeps+time.Hour), Load{}, who)
	if len(l.All()) != 0 {
		t.Error("kept too long", l.All())
	}
	for i := range 1000 {
		run(&l, start.Add(Keeps*2+time.Duration(i)*100*time.Second), who, Load{Processor: 99}, Load{Processor: 99}, Load{}, Load{}, Load{}, Load{})
	}
	if n := len(l.Done); n > most {
		t.Error(n, "are kept")
	}
}
