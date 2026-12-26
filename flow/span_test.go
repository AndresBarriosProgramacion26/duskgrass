package flow

import "testing"

func TestHeldCountsTheTimeSaid(t *testing.T) {
	for _, c := range []struct{ name, said, want string }{
		{"on", "keep the pc awake for half an hour", "30"},
		{"on", "quiet for a quarter of an hour", "15"},
		{"on", "quiet for three quarters of an hour", "45"},
		{"on", "stay awake for an hour and a half", "90"},
		{"on", "don't sleep for a couple of hours", "120"},
		{"60", "quiet for 2 hours", "120"},
		{"on", "do not disturb for 20 minutes please", "20"},
		{"on", "keep the pc awake", "on"},
		{"on", "no notifications until I say", "on"},
		{"off", "turn quiet off in 10 minutes", "off"},
		{"until 18:00", "awake until 6 for an hour of work", "until 18:00"},
		{"daily 22:00-07:00", "quiet every night for 9 hours", "daily 22:00-07:00"},
		{"30", "quiet for thirty", "30"},
		{"half an hour", "keep awake for half an hour", "30"},
	} {
		if got, ok := Held(c.name, c.said); !ok || got != c.want {
			t.Errorf("%q, %q: %q %v, not %q", c.name, c.said, got, ok, c.want)
		}
	}
	for _, said := range []string{"keep awake for some hours", "quiet for a while", "stay awake until five", "quiet for a few minutes"} {
		if got, ok := Held("on", said); ok {
			t.Errorf("%q was taken as %q", said, got)
		}
	}
}
