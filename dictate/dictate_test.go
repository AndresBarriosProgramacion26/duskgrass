package dictate

import (
	"math"
	"testing"
)

func TestTidy(t *testing.T) {
	own := "# names\nDuskgrass\ndusk grass = Duskgrass\n"
	for said, want := range map[string]string{
		"Um, I think, uh, we should go.":             "I think, we should go.",
		"um so it works":                             "So it works",
		"Is it, um? Yes.":                            "Is it? Yes.",
		"The umbrella is in the hmm.":                "The umbrella is in the.",
		"Buy a new line of shoes.":                   "Buy a new line of shoes.",
		"Dear team. New line. the report is ready.":  "Dear team.\nThe report is ready.",
		"First part, new paragraph, second part.":    "First part\n\nSecond part.",
		"Meet at five. Scratch that. Meet at six.":   "Meet at six.",
		"Hello. Meet at five, scratch that, at six.": "Hello. At six.",
		"I love dusk grass and DUSKGRASS.":           "I love Duskgrass and Duskgrass.",
		"Don't scratch that itch.":                   "Don't scratch that itch.",
		"":                                           "",
	} {
		if got := Tidy(said, own); got != want {
			t.Errorf("Tidy(%q) = %q, want %q", said, got, want)
		}
	}
}

func tone(seconds float64, loud int16) []int16 {
	s := make([]int16, int(seconds*Rate))
	for i := range s {
		s[i] = int16(float64(loud) * math.Sin(float64(i)/5))
	}
	return s
}

func TestCut(t *testing.T) {
	if Spoken(tone(2, 20)) || !Spoken(tone(.2, 3000)) {
		t.Error("Spoken")
	}
	if Cut(tone(7, 3000)) != 0 || Cut(tone(20, 3000)) != 0 {
		t.Error("cut with no pause before thirty seconds")
	}
	s := append(append(tone(9, 3000), tone(1, 0)...), tone(3, 3000)...)
	if at := Cut(s); at < 9*Rate || at > 10*Rate {
		t.Error("pause at", at)
	}
	if at := Cut(tone(31, 3000)); at < 25*Rate || at > 30*Rate {
		t.Error("forced at", at)
	}
}
