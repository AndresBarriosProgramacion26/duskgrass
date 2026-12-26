package wind

import (
	"testing"
	"time"
)

func TestDue(t *testing.T) {
	for _, c := range []struct {
		now, at, later string
		want           bool
	}{
		{"2026-12-23 17:59", "18:00", "21:15", false},
		{"2026-12-23 18:00", "18:00", "21:15", true},
		{"2026-12-23 20:30", "18:00", "21:15", true}, // between the two: ModeExtras decides
		{"2026-12-23 23:14", "18:00", "21:15", true},
		{"2026-12-23 23:15", "18:00", "21:15", false},
		{"2026-12-23 19:59", "18:00", "", true},
		{"2026-12-23 20:00", "18:00", "", false},
		{"2026-12-24 00:30", "23:00", "", true},
		{"2026-12-24 01:30", "22:00", "00:00", true},
		{"2026-12-23 18:30", "", "21:15", false},
		{"2026-12-23 18:30", "off", "", false},
		{"2026-12-23 09:30", "9:00", "", true},
	} {
		now, err := time.ParseInLocation("2006-01-02 15:04", c.now, time.UTC)
		if err != nil {
			t.Fatal(err)
		}
		if got := Due(now, c.at, c.later); got != c.want {
			t.Errorf("Due(%s, %q, %q) = %v", c.now, c.at, c.later, got)
		}
	}
}
