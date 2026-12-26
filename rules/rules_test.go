package rules

import (
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func step(s string) (Step, bool) {
	name, ok := strings.CutPrefix(s, "open ")
	return Step{"app", name}, ok
}

func TestParse(t *testing.T) {
	for said, want := range map[string]string{
		"every weekday at 8 am, open gmail":                "Every weekday at 08:00",
		"Every monday and friday at 6:30pm open spotify.":  "Every Monday, Friday at 18:30",
		"daily at 21:00 then open notes and open calendar": "Every day at 21:00",
		"when duskgrass starts, open gmail":                "When Duskgrass starts",
		"when work mode starts open slack":                 "When work mode starts",
	} {
		r, ours, err := Parse(said, step)
		if !ours || err != nil || r.Trigger() != want {
			t.Errorf("%q: %q %v %v", said, r.Trigger(), ours, err)
		}
	}
	for _, said := range []string{"every time I try it fails", "open gmail", "every day at 8 remind me to stretch", "when is the meeting"} {
		if _, ours, _ := Parse(said, step); ours {
			t.Errorf("%q was taken for a rule", said)
		}
	}
	for _, said := range []string{"every day at 8, delete my files", "every day at 25:00 open gmail", "daily at 13pm open x"} {
		if _, ours, err := Parse(said, step); !ours || err == nil {
			t.Errorf("%q was accepted", said)
		}
	}
}

func TestDue(t *testing.T) {
	at := func(d, h, m int) time.Time { return time.Date(2026, 12, d, h, m, 0, 0, time.UTC) } // the 25th is a Friday
	r := Rule{When: "time", Days: []time.Weekday{time.Friday}, Hour: 23, Min: 30, Made: at(20, 0, 0)}
	for _, c := range []struct {
		now time.Time
		ran time.Time
		due bool
	}{
		{at(25, 23, 29), time.Time{}, false},
		{at(25, 23, 30), time.Time{}, true},
		{at(26, 0, 10), time.Time{}, true}, // missed by less than an hour, over midnight
		{at(26, 1, 0), time.Time{}, false},
		{at(25, 23, 50), at(25, 23, 30), false},
	} {
		r.Ran = c.ran
		if r.Due(Now{At: c.now}) != c.due {
			t.Error(c.now, c.ran)
		}
	}
	m := Rule{When: "mode", Mode: "Work", Ran: at(25, 9, 0)}
	if m.Due(Now{At: at(25, 9, 5), Mode: "work"}) || !m.Due(Now{At: at(25, 10, 0), Mode: "work"}) || m.Due(Now{At: at(25, 10, 0)}) {
		t.Error("mode")
	}
}

func TestBook(t *testing.T) {
	b := &Book{Path: filepath.Join(t.TempDir(), "r.json")}
	for range 3 {
		if err := b.Add(Rule{When: "start"}, time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	if err := b.Remove(2); err != nil {
		t.Fatal(err)
	}
	b.Add(Rule{When: "start"}, time.Now())
	l, _ := b.List()
	if len(l) != 3 || l[2].ID != 2 {
		t.Error(l)
	}
}
