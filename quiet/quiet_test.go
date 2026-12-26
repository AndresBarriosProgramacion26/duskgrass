package quiet

import (
	"testing"
	"time"
)

func when(day, h, m int) time.Time { return time.Date(2026, 12, day, h, m, 0, 0, time.UTC) }

func TestNow(t *testing.T) {
	night := "daily 22:00-07:00"
	for _, c := range []struct {
		name  string
		words []string // taken at 23 Dec, 21:00, unless at says otherwise
		at    time.Time
		now   time.Time
		on    bool
		until time.Time
	}{
		{"nothing chosen", nil, when(23, 21, 0), when(23, 21, 0), false, time.Time{}},
		{"an hour", []string{"60"}, when(23, 21, 0), when(23, 21, 59), true, when(23, 22, 0)},
		{"an hour later", []string{"60"}, when(23, 21, 0), when(23, 22, 0), false, time.Time{}},
		{"until turned off", []string{"on"}, when(23, 21, 0), when(29, 3, 0), true, time.Time{}},
		{"turned off", []string{"on", "off"}, when(23, 21, 0), when(23, 21, 1), false, time.Time{}},
		{"until later today", []string{"until 22:30"}, when(23, 21, 0), when(23, 22, 0), true, when(23, 22, 30)},
		{"until tomorrow", []string{"until 7 AM"}, when(23, 21, 0), when(24, 6, 0), true, when(24, 7, 0)},
		{"before the night", []string{night}, when(23, 21, 0), when(23, 21, 59), false, time.Time{}},
		{"in the evening", []string{night}, when(23, 21, 0), when(23, 22, 0), true, when(24, 7, 0)},
		{"after midnight", []string{night}, when(23, 21, 0), when(24, 6, 59), true, when(24, 7, 0)},
		{"in the morning", []string{night}, when(23, 21, 0), when(24, 7, 0), false, time.Time{}},
		{"off at night ends that night", []string{night, "off"}, when(23, 23, 0), when(24, 3, 0), false, time.Time{}},
		{"and the next night comes", []string{night, "off"}, when(23, 23, 0), when(24, 22, 1), true, when(25, 7, 0)},
		{"on again in the same night", []string{night, "off", "30"}, when(23, 23, 0), when(23, 23, 40), true, when(24, 7, 0)},
		{"the longer one counts", []string{night, "until 9:00"}, when(23, 23, 0), when(24, 1, 0), true, when(24, 9, 0)},
		{"by day", []string{"daily 9 AM to 5 PM"}, when(23, 8, 0), when(23, 16, 0), true, when(23, 17, 0)},
		{"no daily time any more", []string{night, "daily off"}, when(23, 21, 0), when(23, 23, 0), false, time.Time{}},
	} {
		var p Plan
		for _, w := range c.words {
			if err := p.Take(w, c.at); err != nil {
				t.Fatal(c.name, w, err)
			}
		}
		if on, until := p.Now(c.now); on != c.on || !until.Equal(c.until) {
			t.Errorf("%s: %v until %v, want %v until %v", c.name, on, until, c.on, c.until)
		}
	}
}

func TestTakeRefuses(t *testing.T) {
	p := Plan{Until: 5, Daily: true, From: "22:00", To: "07:00"}
	was := p
	for _, w := range []string{"", "0", "-5", "1441", "until", "until 25:00", "daily", "daily 22:00", "daily 7:00-7:00", "forever"} {
		if p.Take(w, when(23, 21, 0)) == nil || p != was {
			t.Errorf("%q was taken", w)
		}
	}
}

func TestTakeReadsOnFor(t *testing.T) {
	now := time.Date(2026, 12, 24, 14, 0, 0, 0, time.Local)
	for _, words := range []string{"on for 30 minutes", "for 30 min"} {
		var p Plan
		if err := p.Take(words, now); err != nil || p.Until != now.Add(30*time.Minute).UnixMilli() {
			t.Fatal(words, p.Until, err)
		}
	}
}
