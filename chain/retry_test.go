package chain

import "testing"

func TestRetryNeverDoesSomethingElse(t *testing.T) {
	first := Step{Action: "quiet", Name: "half an hour"}
	if name, ok := Retry(first, []Step{{Action: "quiet", Name: "30"}}); !ok || name != "30" {
		t.Fatal("a better name was not taken", name, ok)
	}
	for _, second := range [][]Step{
		nil,
		{{Action: "lock", Name: "30"}},
		{{Action: "quiet", Name: "half an hour"}},
		{{Action: "quiet", Name: "30"}, {Action: "lock"}},
		{{Action: "quiet", Name: "https://example.com/x"}},
	} {
		if name, ok := Retry(first, second); ok {
			t.Fatal("taken", second, name)
		}
	}
}

func TestUnaskedModeIsDropped(t *testing.T) {
	both := []Step{{Action: "mode", Name: "Gaming"}, {Action: "game", Name: "Example Quest"}}
	if got := Unasked(both, "time for some example quest"); len(got) != 1 || got[0].Action != "game" {
		t.Fatal(got)
	}
	for _, said := range []string{"gaming and example quest", "Study mode, then example quest"} {
		if got := Unasked(both, said); len(got) != 2 {
			t.Fatal(said, got)
		}
	}
	if got := Unasked(both[:1], "something"); len(got) != 1 {
		t.Fatal("a mode alone was dropped", got)
	}
}
