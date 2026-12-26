package tune

import (
	"slices"
	"strings"
	"testing"
)

func TestEverySettingGoesAndComesBack(t *testing.T) {
	seen := map[string]bool{}
	for _, s := range All {
		if seen[s.ID] || s.Title == "" || s.Group == "" || s.value == nil {
			t.Fatal(s.ID, "is there twice or has something missing")
		}
		seen[s.ID] = true
		was := make([]int, max(3, len(s.Regs)))
		if len(s.Regs) > 0 {
			was = slices.Repeat([]int{Missing}, len(s.Regs))
		}
		try := []int{s.least, s.most}
		for _, c := range s.Choices {
			try = append(try, c.Value)
		}
		for _, v := range try {
			raw := s.Raw(v, was)
			if got := s.Value(raw); got != v {
				t.Errorf("%s: %d became %v, which means %d", s.ID, v, raw, got)
			}
			if s.Words(v) == "" {
				t.Errorf("%s: no words for %d", s.ID, v)
			}
		}
	}
}

func TestWhatWindowsHasNotWrittenDown(t *testing.T) {
	for id, want := range map[string]int{"dark": 0, "see-through": 1, "adverts": 1, "game-mode": 1} {
		s := Find(id)
		if got := s.Value(slices.Repeat([]int{Missing}, len(s.Regs))); got != want {
			t.Error(id, got)
		}
	}
}

func TestTheOtherBitsStay(t *testing.T) {
	s := Find("key-interrupt")
	if got := s.Raw(0, []int{510, 126, 62}); !slices.Equal(got, []int{506, 122, 58}) {
		t.Fatal(got)
	}
	if got := s.Raw(1, []int{506, 122, 58}); !slices.Equal(got, []int{510, 126, 62}) {
		t.Fatal(got)
	}
}

func TestRead(t *testing.T) {
	now := func(*Setting) (int, bool) { return 10, true }
	for text, want := range map[string]int{"mouse-speed 12": 12, "Mouse-Speed fast": 16, "mouse-speed more": 13, "mouse-speed less": 7, "dark on": 1, "dark off": 0, "dark 1": 1} {
		if _, got, err := Read(text, now); err != nil || got != want {
			t.Error(text, got, err)
		}
	}
	for _, text := range []string{"", "nothing 1", "mouse-speed 0", "mouse-speed 21", "mouse-speed", "dark 2", "dark more", "mouse-speed on", "key-rate less 3"} {
		if _, _, err := Read(text, now); err == nil {
			t.Error(text, "was taken")
		}
	}
	if _, _, err := Read("mouse-speed more", func(*Setting) (int, bool) { return 20, true }); err == nil {
		t.Error("faster than the fastest")
	}
}

func TestNote(t *testing.T) {
	n := Note{}
	n.Keep("mouse-speed", []int{10}, []int{12})
	n.Keep("mouse-speed", []int{12}, []int{14})
	if !slices.Equal(n["mouse-speed"], []int{10}) {
		t.Fatal(n)
	}
	n.Keep("mouse-speed", []int{14}, []int{10})
	if len(n) != 0 {
		t.Fatal("as it was, and still noted", n)
	}
	n.Keep("mouse-speed", []int{10}, []int{10})
	if len(n) != 0 {
		t.Fatal("nothing changed, and it was noted")
	}
}

func TestSearch(t *testing.T) {
	all := []Zone{{"Sri Lanka Standard Time", "(UTC+05:30) Sri Jayawardenepura"}, {"India Standard Time", "(UTC+05:30) Chennai, Kolkata, Mumbai, New Delhi"}, {"W. Europe Standard Time", "(UTC+01:00) Amsterdam, Berlin, Rome"}}
	for text, want := range map[string]string{"sri lanka": "Sri Lanka Standard Time", "mumbai": "India Standard Time", "berl": "W. Europe Standard Time", "+01": "W. Europe Standard Time"} {
		if l := Search(all, text); len(l) != 1 || l[0].ID != want {
			t.Error(text, l)
		}
	}
	if len(Search(all, "")) != 0 || len(Search(all, "atlantis")) != 0 || len(Search(all, "05:30")) != 2 {
		t.Error("too much or too little")
	}
	if !strings.Contains(Names(), "mouse-speed") {
		t.Error(Names())
	}
}
