// Package wind says when the evening wind-down is worth asking about. The wind-down itself, with its notice and all its
// rules (a game, a call, "Later", an answer already given), stays in the modes' ModeExtras.exe.
package wind

import "time"

const (
	Every  = 10 * time.Minute // how often the modes' scheduled tasks look, and so does this
	window = 2 * time.Hour    // how long after its time the wind-down may still ask
)

// Due says whether now lies between at and two hours after at, or two hours after later, its "Later" time.
// at and later are clock times such as "18:00" and "21:15". An empty or unreadable at means the wind-down is off.
func Due(now time.Time, at, later string) bool {
	t, ok := clock(at)
	if !ok {
		return false
	}
	long := window
	if l, ok := clock(later); ok {
		gap := l - t
		if gap <= 0 {
			gap += 24 * time.Hour
		}
		long += gap
	}
	for _, days := range []int{0, -1} { // an evening may run past midnight
		y, m, d := now.AddDate(0, 0, days).Date()
		from := time.Date(y, m, d, 0, int(t/time.Minute), 0, 0, now.Location())
		if !now.Before(from) && now.Before(from.Add(long)) {
			return true
		}
	}
	return false
}

func clock(s string) (time.Duration, bool) {
	t, err := time.Parse("15:04", s)
	if err != nil {
		return 0, false
	}
	return time.Duration(t.Hour())*time.Hour + time.Duration(t.Minute())*time.Minute, true
}
