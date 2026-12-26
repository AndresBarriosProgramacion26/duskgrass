package learn

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// What an AI from outside did never turns into what the person usually does.
func TestOutsideActionsAreNoHabit(t *testing.T) {
	now := time.Date(2026, 12, 20, 20, 0, 0, 0, time.UTC)
	p := filepath.Join(t.TempDir(), "log.jsonl")
	var lines []byte
	for d := 6; d > 0; d-- {
		at := now.AddDate(0, 0, -d).Format(time.RFC3339)
		lines = append(lines, `{"at":"`+at+`","action":"app","name":"Planted","ok":true,"by":"outside"}`+"\n"...)
		lines = append(lines, `{"at":"`+at+`","action":"app","name":"Mine","ok":true}`+"\n"...)
	}
	if err := os.WriteFile(p, lines, 0o600); err != nil {
		t.Fatal(err)
	}
	got := Usual(Read(p), now, nil)
	if len(got) != 1 || got[0].Name != "Mine" {
		t.Fatalf("offered %v, want only Mine", got)
	}
}

func TestNamedGivesTheRealProgram(t *testing.T) {
	own, installed := []string{"Music"}, []string{"Notepad", "Paint", "Paint 3D"}
	for _, c := range []struct{ want, got string }{{"Music", "Music"}, {"pad", "Notepad"}, {"paint", "Paint"}, {"pain", ""}, {"", ""}, {"calc", ""}} {
		got, ok := Named(c.want, own, installed)
		if got != c.got || ok != (c.got != "") {
			t.Errorf("Named(%q) = %q %v, want %q", c.want, got, ok, c.got)
		}
	}
}
