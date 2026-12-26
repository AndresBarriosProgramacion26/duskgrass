package flow

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

var zone = time.FixedZone("x", 19800)
var now = time.Date(2026, 12, 23, 10, 24, 20, 0, zone) // a Wednesday

func TestRemind(t *testing.T) {
	for _, c := range []struct{ q, text, at string }{
		{"remind me at 6 to call the supplier", "Call the supplier", "23 18:00"},
		{"Remind me to call the supplier at 6", "Call the supplier", "23 18:00"},
		{"remind me in 20 minutes to check the oven", "Check the oven", "23 10:44"},
		{"remind me in an hour and a half about the tea", "The tea", "23 11:54"},
		{"remind me tomorrow to renew the domain", "Renew the domain", "24 09:00"},
		{"remind me to renew the domain tomorrow at 6", "Renew the domain", "24 18:00"},
		{"remind me to renew the domain tomorrow at 6 am", "Renew the domain", "24 06:00"},
		{"remind me tomorrow evening at 8 to read", "Read", "24 20:00"},
		{"remind me tonight to lock the shop", "Lock the shop", "23 20:00"},
		{"remind me on friday to send the bills", "Send the bills", "25 09:00"},
		{"remind me on wednesday to send the bills", "Send the bills", "30 09:00"},
		{"remind me about the monday order at 4:30 pm", "The monday order", "23 16:30"},
		{"remind me on 30 December at 10 to count stock", "Count stock", "30 10:00"},
		{"remind me at 9 to go", "Go", "23 21:00"},
		{"remind me at 9 am to go", "Go", "24 09:00"},
		{"remind me at 14:15 to go", "Go", "23 14:15"},
		{"remind me at 11.30 to go", "Go", "23 11:30"},
		{"remind me in the morning to go", "Go", "24 09:00"},
		{"remind me to water the plants every day at 8", "Water the plants", "24 08:00"},
		{"remind me every friday at 5 to close the week", "Close the week", "25 17:00"},
		{"remind me today at 11 to pay", "Pay", "23 11:00"},
		{"remind me at noon to eat", "Eat", "23 12:00"},
		{"remind me at midnight to sleep", "Sleep", "24 00:00"},
		{"don't let me forget the glass order", "The glass order", ""},
		{"reminder: pay the May invoice", "Pay the May invoice", ""},
		{"remind me to buy a 2 m cable", "Buy a 2 m cable", ""},
	} {
		r, ok, err := Remind(c.q, now)
		at := ""
		if !r.At.IsZero() {
			at = r.At.Format("02 15:04")
		}
		if !ok || err != nil || r.Text != c.text || at != c.at {
			t.Errorf("%q: %q %q %v %v, want %q %q", c.q, r.Text, at, ok, err, c.text, c.at)
		}
	}
	for _, q := range []string{"remind me", "note remind me of it", "reminders", ""} {
		if r, ok, _ := Remind(q, now); ok {
			t.Errorf("%q was read as %+v", q, r)
		}
	}
	if _, ok, err := Remind("remind me today at 9 am to go", now); !ok || err == nil {
		t.Error("a time that has passed was accepted")
	}
	if r, _, _ := Remind("remind me every weekday at 8 am to open up", time.Date(2026, 12, 25, 12, 0, 0, 0, zone)); r.At.Format("Mon 15:04") != "Mon 08:00" {
		t.Error("the weekend counts as a weekday:", r.At)
	}
}

var things = []Thing{{"game", "1", "Tom Clancy's Rainbow Six® Siege X", nil}, {"game", "2", "Path of Exile", nil}, {"game", "3", "Path of Exile 2", nil}, {"game", "4", "Counter-Strike 2", nil},
	{"area", "study", "Study", []string{"course"}}, {"mode", "Work", "Work", nil}, {"mode", "Learn", "Learn", nil}}

func TestFor(t *testing.T) {
	for _, c := range []struct {
		q, id string
		min   int
	}{
		{"siege for an hour", "1", 60}, {"play poe 2 for 45 minutes", "3", 45}, {"poe for 2h", "2", 120}, {"cs2 for half an hour", "4", 30},
		{"study for 45 min", "study", 45}, {"course until noon", "study", 95}, {"work mode for 1.5 hours", "Work", 90}, {"let's play siege for 1 hour and 30 minutes", "1", 90}, {"work until 1", "Work", 155},
	} {
		w, until, ok := For(c.q, things, now)
		if got := int(until.Sub(now).Minutes()); !ok || w.ID != c.id || got != c.min {
			t.Errorf("%q: %v %v %d", c.q, ok, w.ID, got)
		}
	}
	for _, q := range []string{"siege", "look for an hour", "path of for an hour", "what is on for 2 hours", "siege for 40 hours", "search for work", "wait until 7"} {
		if w, _, ok := For(q, things, now); ok {
			t.Errorf("%q was read as %s", q, w.Name)
		}
	}
}

const brief = `{"written":"2026-12-23T08:00:00+05:30","extra":7,"needs":[{"area":"business","title":"Order paper","note":"One box is left"},{"area":"pc","title":"Restart","until_restart":"2026-12-23T08:30:00+05:30"}],
"events":[{"area":"personal","title":"Morning walk","start":"2026-12-23T07:30:00+05:30","end":"2026-12-23T08:00:00+05:30"},{"area":"business","title":"Website","start":"2026-12-23T19:00:00+05:30","end":"2026-12-23T21:00:00+05:30"}],
"dates":[{"area":"business","title":"Stock count","on":"2026-12-26T09:00:00+05:30"},{"area":"business","title":"Far away","on":"2027-03-01T09:00:00+05:30"}]}`

func book(t *testing.T) *Book { return &Book{Path: filepath.Join(t.TempDir(), "me", "flow.json")} }

func titles(l []Item) string {
	s := []string{}
	for _, i := range l {
		s = append(s, i.Title)
	}
	return strings.Join(s, "|")
}

func TestWaiting(t *testing.T) {
	b := book(t)
	add := func(q string) {
		r, ok, err := Remind(q, now)
		if !ok || err != nil || b.Add(r, now) != nil {
			t.Fatal(q)
		}
	}
	add("remind me at 6 to call")
	add("remind me on monday to pay")
	add("remind me to read")
	see := func(at time.Time) *List {
		l, err := b.Waiting(json.RawMessage(brief), time.Time{}, nil, at)
		if err != nil {
			t.Fatal(err)
		}
		return l
	}
	l := see(now)
	if titles(l.Now) != "Order paper|Restart" || titles(l.Today) != "Call|Website" || titles(l.Soon) != "Stock count|Pay" || titles(l.Time) != "Read" {
		t.Fatalf("%+v", l)
	}
	if x, _ := b.Waiting(json.RawMessage(brief), now, nil, now); titles(x.Now) != "Order paper" {
		t.Error("the restart happened, but it still waits:", titles(x.Now))
	}
	paper, call := l.Now[0].ID, l.Today[0].ID
	evening := now.Add(8 * time.Hour)
	if d := string(b.Day(json.RawMessage(brief), now)); strings.Contains(d, "Call") || !strings.Contains(d, `"extra":7`) || !strings.Contains(d, "Order paper") {
		t.Error(d)
	}
	if d := string(b.Day(nil, now)); d != "" {
		t.Error("a day without anything:", d)
	}
	if d := string(b.Day(nil, evening)); !strings.Contains(d, `"title":"Call"`) || !strings.Contains(d, `"due":true`) {
		t.Error("the reminder isn't in a day without a brief:", d)
	}
	if b.Rings(now, evening) != 1 || b.Rings(evening, evening.Add(time.Minute)) != 0 {
		t.Error("it should ring once")
	}
	// done, put off and back again, also after a restart of the program
	if b.Done(paper, now) != nil || b.Done(call, now) != nil {
		t.Fatal("done")
	}
	b = &Book{Path: b.Path}
	if l = see(evening); titles(l.Now) != "Restart" || strings.Contains(string(b.Day(json.RawMessage(brief), now)), "Order paper") {
		t.Error("done, but still there:", titles(l.Now))
	}
	if changed := strings.Replace(brief, "One box is left", "None is left", 1); !strings.Contains(string(b.Day(json.RawMessage(changed), now)), "Order paper") {
		t.Error("news about something that was done stays hidden")
	}
	if b.Undo(paper, now) != nil || b.Undo(call, now) != nil || titles(see(evening).Now) != "Call|Order paper|Restart" {
		t.Error("undo:", titles(see(evening).Now))
	}
	if b.Later(paper, evening, now) != nil || titles(see(now).Off) != "Order paper" || titles(see(evening).Off) != "" || titles(see(evening).Now) != "Call|Order paper|Restart" {
		t.Error("put off")
	}
	if b.Done("rnothing", now) != ErrGone || b.Later("x", evening, now) != ErrGone || b.Undo("nothing", now) != ErrGone {
		t.Error("something unknown was accepted")
	}
}

func TestEvery(t *testing.T) {
	b := book(t)
	r, _, _ := Remind("remind me every day at 8 am to open up", now)
	b.Add(r, now)
	due := time.Date(2026, 12, 24, 8, 5, 0, 0, zone)
	l, _ := b.Waiting(nil, time.Time{}, nil, due)
	if titles(l.Now) != "Open up" || b.Done(l.Now[0].ID, due) != nil {
		t.Fatal(l)
	}
	if x, _ := b.Waiting(nil, time.Time{}, nil, due); len(x.Now) != 0 || titles(x.Soon) != "Open up" || time.UnixMilli(x.Soon[0].At).In(zone).Format("02 15:04") != "25 08:00" {
		t.Errorf("%+v", x)
	}
	if b.Undo(l.Now[0].ID, due); titles(l.Now) != "Open up" {
		t.Error("undo of a repeated one")
	}
	if s := r.Say(now); s != "Every day at 8 AM, first tomorrow at 8 AM" {
		t.Error(s)
	}
}

func TestSession(t *testing.T) {
	b := book(t)
	if _, err := b.End(now); err != ErrGone {
		t.Error("ended nothing")
	}
	b.Begin(Session{Kind: "game", ID: "1", Name: "Siege", From: now, Until: now.Add(time.Hour), Mode: "Work", Windows: []Window{{"Mail", "Zen"}, {"Private window", "Zen"}, {"Calculator", ""}, {"", ""}}}, now)
	if d := string(b.Day(json.RawMessage(brief), now)); !strings.Contains(d, `"title":"Siege","start"`) {
		t.Error(d)
	}
	b.Begin(Session{Kind: "game", ID: "2", Name: "Other", From: now, Until: now.Add(time.Hour), Mode: "Game"}, now) // the work before the first one is what counts
	over := now.Add(2 * time.Hour)
	if d := string(b.Day(nil, over)); !strings.Contains(d, "Other: time is up") {
		t.Error(d)
	}
	if u, err := b.More(15*time.Minute, over); err != nil || u != over.Add(15*time.Minute) {
		t.Error(u, err)
	}
	b = &Book{Path: b.Path}
	s, err := b.End(over)
	if err != nil || s.Mode != "Work" || len(s.Windows) != 2 || s.Windows[0].App != "Zen" || s.Windows[1].Title != "Calculator" || b.Now() != nil {
		t.Errorf("%+v %v", s, err)
	}
}

func TestDamaged(t *testing.T) {
	b := book(t)
	os.MkdirAll(filepath.Dir(b.Path), 0o700)
	os.WriteFile(b.Path, []byte(`{"reminders":[`), 0o600)
	if b.Add(Reminder{Text: "x"}, now) == nil {
		t.Error("a damaged file was written over")
	}
	if d := string(b.Day(json.RawMessage(brief), now)); d != brief {
		t.Error("the day is lost with it")
	}
}

func TestWaysOfSayingWhen(t *testing.T) {
	now := time.Date(2026, 12, 24, 11, 40, 0, 0, zone)
	for q, want := range map[string]string{
		"remind me at 6 to call the supplier please":    "Call the supplier|24 18:00|",
		"remind me everyday at 2pm to stretch":          "Stretch|24 14:00|day",
		"remind me to stretch daily at 2pm":             "Stretch|24 14:00|day",
		"remind me to check the oven after ten minutes": "Check the oven|24 11:50|",
		"remind me to renew it next week":               "Renew it|31 11:40|",
	} {
		r, _, err := Remind(q, now)
		if got := r.Text + "|" + r.At.Format("2 15:04") + "|" + r.Every; err != nil || got != want {
			t.Errorf("%s: %s (%v), want %s", q, got, err, want)
		}
	}
	if r, _, _ := Remind("remind me every monday and tuesday to water", now); r.Every != "monday,tuesday" || r.At.Weekday() != time.Monday {
		t.Error("two days were not both taken:", r.Text, r.At, r.Every)
	}
	if r, ok, _ := Remind("remind me at 6", now); !ok || r.Text != "Reminder" || r.At.Hour() != 18 {
		t.Error("a time with nothing to name:", ok, r.Text, r.At)
	}
}

func TestARepeatKeepsItsClockOverASpringForward(t *testing.T) {
	ny, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Skip(err)
	}
	at := time.Date(2027, 3, 13, 2, 30, 0, 0, ny)
	lost := Next("day", at, at)             // the 14th has no 2:30
	from, _ := time.Parse("15:04", "02:30") // as Done does it, from the clock time kept
	if got := Next("day", from, lost).Format("15:04"); got != "02:30" {
		t.Error("after the lost hour it comes at", got)
	}
}
