package correct

import (
	"path/filepath"
	"testing"
	"time"
)

func TestAKeptCaseIsKeptOnceAndReplays(t *testing.T) {
	path := filepath.Join(t.TempDir(), "me", "corrections.jsonl")
	if l, err := List(path); err != nil || len(l) != 0 {
		t.Fatal(l, err)
	}
	bad := Case{How: No, Say: "the song is cool", Wrong: []Step{{Action: "app", Name: "Spotify"}}}
	ran := Case{How: Undo, Say: "open spotify", Wrong: []Step{{Action: "app", Name: "Spotify"}}}
	for _, c := range []Case{bad, ran, bad} {
		if err := Keep(path, c, time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	l, err := List(path)
	if err != nil || len(l) != 2 {
		t.Fatal(l, err)
	}
	for _, c := range l {
		if got := Failed(c, c.Wrong); (len(got) > 0) != (c.Say == "open spotify") {
			t.Error(c.Say, got)
		}
	}
	if err := Clear(path); err != nil {
		t.Fatal(err)
	}
	if l, _ := List(path); len(l) != 0 {
		t.Error("still there", l)
	}
}
