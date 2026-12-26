package learn

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

// All of this is made up.
var zone = time.FixedZone("test", 5*3600+1800)

func at(day, hour, min int) time.Time { return time.Date(2026, 12, day, hour, min, 0, 0, zone) }

func did(t time.Time, what, name string) Event { return Event{t, what, name, true, ""} }

var (
	work = Key{"mode", "Work"}
	note = Key{"app", "Example Notes"}
	play = Key{"game", "1000"}
)

func mornings() (l []Event) {
	for d := 7; d <= 11; d++ { // Monday to Friday
		l = append(l, did(at(d, 9, 0), "mode", "Work"), did(at(d, 9, 3), "app", "Example Notes"), did(at(d, 21, 0), "game", "1000"))
	}
	return l
}

func TestUsual(t *testing.T) {
	l := mornings()
	if got := Usual(l, at(14, 9, 10), nil); len(got) < 2 || !slices.Contains(got[:2], work) || !slices.Contains(got[:2], note) {
		t.Fatalf("morning: %v", got)
	}
	if got := Usual(l, at(14, 21, 15), nil); len(got) == 0 || got[0] != play {
		t.Fatalf("evening: %v", got)
	}
	// what follows what comes first, at any hour, and what was just done is not offered again
	now := at(14, 15, 0)
	if got := Usual(append(l, did(now.Add(-time.Minute), "mode", "Work")), now, nil); len(got) == 0 || got[0] != note || slices.Contains(got, work) {
		t.Fatalf("after Work: %v", got)
	}
	if got := Usual(l, at(14, 9, 10), []Key{work}); slices.Contains(got, work) {
		t.Fatalf("turned down: %v", got)
	}
	if got := Usual(l[:3], at(9, 9, 10), nil); len(got) != 0 {
		t.Fatalf("done only once: %v", got)
	}
	if got := Usual(nil, now, nil); len(got) != 0 {
		t.Fatalf("nothing done: %v", got)
	}
}

// The weights move to fit the person: two things the plain signs can't tell apart, one of which only follows a break.
func TestNetworkLearns(t *testing.T) {
	a, b := Key{"app", "Example Mail"}, Key{"app", "Example Music"}
	var l []Event
	for d := 1; d <= 20; d++ {
		l = append(l, did(at(d, 8, 0), a.Action, a.Name), did(at(d, 8, 2), b.Action, b.Name), did(at(d, 8, 4), "app", "Example Notes"),
			did(at(d, 8, 30), a.Action, a.Name), did(at(d, 8, 32), b.Action, b.Name))
	}
	if got := Usual(l, at(21, 8, 0), nil); len(got) == 0 || got[0] != a {
		t.Fatalf("first thing in the morning: %v", got)
	}
}

// Offers that stop fitting go quiet by themselves, and come back when they fit again.
func TestPoorOffersStop(t *testing.T) {
	l := mornings()
	for d := 14; d <= 30; d++ {
		for i := range 4 { // the mornings are now something else every time
			l = append(l, did(at(d, 9, 15*i), "app", string(rune('a'+d))+string(rune('a'+i))))
		}
	}
	now := at(31, 9, 0)
	if r := Check(l, now, nil); !r.Poor() {
		t.Fatalf("record %+v", r)
	}
	if got := Usual(l, now, nil); len(got) != 0 {
		t.Fatalf("still offering: %v", got)
	}
	for d := 31; d <= 40; d++ {
		for i := range 8 {
			l = append(l, did(at(d, 9, 2*i), []string{"mode", "app"}[i%2], []string{"Work", "Example Notes"}[i%2]))
		}
	}
	if got := Usual(l, at(41, 9, 30), nil); len(got) == 0 {
		t.Fatalf("did not start again: %+v", Check(l, at(41, 9, 30), nil))
	}
}

func TestRead(t *testing.T) {
	p := filepath.Join(t.TempDir(), "log.jsonl")
	b, _ := json.Marshal(did(at(7, 9, 0), "mode", "Work"))
	os.WriteFile(p, append(b, "\nnot a line\n{\"at\":\"2026-12-07T09:00:00+05:30\",\"action\":\"restart\",\"ok\":true}\n{\"at\":\"2026-12-07T09:00:00+05:30\",\"action\":\"app\",\"name\":\"x\",\"ok\":false}\n"...), 0o600)
	if l := Read(p, p+".gone"); len(l) != 1 || l[0].key() != work {
		t.Fatalf("%v", l)
	}
}

func TestWords(t *testing.T) {
	p, now := filepath.Join(t.TempDir(), "learned.json"), at(7, 9, 0)
	Heard(p, "My pad.", note, now)
	if _, ok := Recall(p, "my pad", now); ok {
		t.Fatal("sure after once")
	}
	Heard(p, "my  PAD", note, now)
	if _, ok := Recall(p, "my pad", now); ok {
		t.Fatal("ran without a yes")
	}
	Use(p, "=my pad", now)
	if k, ok := Recall(p, "My pad!", now); !ok || !slices.Equal(k, []Key{note}) {
		t.Fatal("not recalled", k)
	}
	Heard(p, "my pad", work, now)
	if _, ok := Recall(p, "my pad", now); ok {
		t.Fatal("another choice must start again")
	}
	Heard(p, "louder", Key{"volume", "60"}, now)
	Heard(p, "please open the thing I was writing in yesterday", note, now)
	if b, _ := Open(p, now); len(b.Phrases) != 1 {
		t.Fatalf("kept what it should not: %v", b.Phrases)
	}
	Heard(p, "my pad", work, now)
	if b, _ := Open(p, now.Add(61*24*time.Hour)); len(b.Phrases) != 0 {
		t.Fatal("unused words were not dropped")
	}
	Forget(p, "my pad", now)
	Never(p, play, now)
	if b, _ := Open(p, now); len(b.Phrases) != 0 || !slices.Equal(b.Never, []Key{play}) {
		t.Fatalf("%+v", b)
	}
	os.WriteFile(p, []byte("{"), 0o600)
	if err := Heard(p, "my pad", note, now); err == nil {
		t.Fatal("a damaged book was written over")
	}
	if err := Clear(p, p+".log"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(p); err == nil {
		t.Fatal("still there")
	}
}
