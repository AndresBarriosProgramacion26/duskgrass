package habits

import (
	"testing"
	"time"

	"field/learn"
)

// The made-up fortnight in testdata, written before the detector. At least four of its five habits, and at most one
// offer that is none of them.
func TestTwoWeeks(t *testing.T) {
	past := learn.Read("testdata/two-weeks.jsonl")
	now := time.Date(2026, 12, 21, 8, 0, 0, 0, time.FixedZone("IST", 19800))
	want := map[string]bool{"app|Outlook": true, "app|Slack": true, "mode|Wind down": true, "app|Spotify": true, "app|Strava": true}
	found, other := 0, 0
	for _, o := range Find(past, now) {
		t.Logf("%s: %s %s (%d of %d)", o.Rule.Trigger(), o.Key(), o.Rule.Mode, o.Times, o.Out)
		if want[o.Key()] {
			found++
		} else {
			other++
		}
	}
	if found < 4 || other > 1 {
		t.Errorf("habits found %d of 5, other offers %d", found, other)
	}
}
