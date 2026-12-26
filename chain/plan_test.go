package chain

import "testing"

func TestAPlanStaysWithinWhatWasAsked(t *testing.T) {
	offered := []string{"app", "web", "download"}
	for _, c := range []struct {
		steps []Step
		said  []string
		ok    bool
	}{
		{[]Step{{Action: "app", Name: "Zen"}, {Action: "web", Name: "weather in Kandy"}}, []string{"open zen and look up the weather"}, true},
		{[]Step{{Action: "download", Name: "https://example.com/a.mp4 to mp3"}}, []string{"download https://example.com/a.mp4 and then to mp3"}, true},
		{[]Step{{Action: "download", Name: "https://example.com/a.mp4"}}, []string{"download https://example.com/a.mp4", "that one again"}, true},
		{[]Step{{Action: "app", Name: "Zen"}, {Action: "web", Name: "https://elsewhere.example/?q=x"}}, []string{"open zen and search"}, false},
		{[]Step{{Action: "web", Name: "go to WWW.elsewhere.example."}}, []string{"search"}, false},
		{[]Step{{Action: "app", Name: "Zen"}, {Action: "address", Name: "x"}}, []string{"open zen"}, false},
	} {
		if got := Allowed(c.steps, offered, c.said...); (got == nil) != c.ok {
			t.Error(c.steps, c.said, got)
		}
	}
}
