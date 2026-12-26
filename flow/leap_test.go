package flow

import (
	"testing"
	"time"
)

// 29 February said in another year has to be kept for the next year that has one, not saved with no time.
func TestLeapDay(t *testing.T) {
	for now, want := range map[time.Time]string{
		time.Date(2026, 12, 28, 8, 0, 0, 0, time.UTC): "2028-02-29",
		time.Date(2028, 3, 1, 8, 0, 0, 0, time.UTC):   "2032-02-29",
		time.Date(2028, 2, 1, 8, 0, 0, 0, time.UTC):   "2028-02-29",
	} {
		r, ok, err := Remind("remind me to stretch on 29 february", now)
		if !ok || err != nil || r.At.Format("2006-01-02") != want {
			t.Errorf("%s: %v %v %v, not %s", now.Format("2006-01-02"), r.At, ok, err, want)
		}
	}
}
