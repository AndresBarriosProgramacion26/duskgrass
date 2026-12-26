package learn

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Learned words run with no AI and no click, so they may only ever open, switch, or turn the sound off and on.
func TestLearnedWordsNeverDoWhatAsks(t *testing.T) {
	path, now := filepath.Join(t.TempDir(), "learned.json"), at(14, 9, 0)
	bad := []Key{{"remove", "Example"}, {"install", "Example"}, {"download", "https://example.com/a"}, {"bin-empty", ""}, {"web", "words"}, {"close-program", "Example"}, {"startup-on", "#1"}}
	for _, k := range bad {
		for range sure + 1 {
			if err := Heard(path, "do "+k.Action, k, now); err != nil {
				t.Fatal(err)
			}
		}
		Use(path, "=do "+k.Action, now)
		if got, ok := Recall(path, "do "+k.Action, now); ok {
			t.Errorf("%v was recalled", got)
		}
	}
	// a book that was written by something else is read, and still names nothing that may not be kept
	if err := write(path, Book{Phrases: []Phrase{{Said: "clean up", Key: Key{"bin-empty", ""}, Times: sure + 5, Last: now}}, State: map[string]string{"=clean up": yes}}); err != nil {
		t.Fatal(err)
	}
	if got, ok := Recall(path, "clean up", now); ok {
		t.Errorf("%v was recalled", got)
	}
}

// What an AI or a longer request had done is on the list of what was done too. It is never offered unless it only opens.
func TestOffersOnlyOpen(t *testing.T) {
	var lines []byte
	for d := 7; d <= 11; d++ {
		for i, k := range []Key{{"remove", "Example"}, {"web", "words"}, {"bin-empty", ""}, {"mode", "Work"}} {
			b, err := json.Marshal(map[string]any{"at": at(d, 9, i).Format(time.RFC3339), "action": k.Action, "name": k.Name, "ok": true})
			if err != nil {
				t.Fatal(err)
			}
			lines = append(append(lines, b...), '\n')
		}
	}
	path := filepath.Join(t.TempDir(), "log.jsonl")
	if err := os.WriteFile(path, lines, 0o600); err != nil {
		t.Fatal(err)
	}
	offered := Usual(Read(path), at(14, 9, 0), nil)
	if len(offered) == 0 {
		t.Fatal("nothing was offered, so this shows nothing")
	}
	for _, k := range offered {
		if !opens[k.Action] {
			t.Errorf("%v is offered", k)
		}
	}
}
