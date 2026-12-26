package router

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// All of this is made up.
var names = Names{Modes: []string{"Work", "Learn", "Game"}, Apps: []string{"Steam", "Example Notes", "Zen", "Notepad"}, Games: []string{"Example Quest", "Zen"}}

// The fixed set of requests. want is what is done with no AI; empty means it goes on to an AI.
var requests = []struct{ said, want string }{
	{"open steam", "app Steam"}, {"Open Steam.", "app Steam"}, {"could you open Example Notes please", "app Example Notes"},
	{"launch notepad for me", "app Notepad"}, {"play example quest", "game Example Quest"}, {"work mode", "mode Work"},
	{"switch to learn mode", "mode Learn"}, {"mute", "mute "}, {"turn the sound on", "unmute "}, {"volume 40", "volume 40"},
	{"set the volume to 25%", "volume 25"}, {"brightness 70", "screen 70"}, {"dimmer", "screen dimmer"},
	// these need an AI: more than one thing, something else, a question, a guess, or two things by one name
	{"open steam and mute", ""}, {"close steam", ""}, {"uninstall steam", ""}, {"don't open steam", ""},
	{"how do i open steam", ""}, {"open steam at 18:00", ""}, {"volume 400", ""}, {"a bit louder", ""},
	{"lock the pc", "lock "}, {"Lock my computer please", "lock "}, {"lock steam", ""}, {"do not lock the pc", ""}, {"open zen", ""}, {"open the browser", ""}, {"delete my downloads", ""}, {"buy example quest", ""},
	{"open steam in notepad", ""}, {"play my playlist on steam", ""}, {"volume up 10", ""}, {"turn the volume down 30", ""},
	{"mute everyone on zen", ""}, {"open my chat program", ""}, {"search the web for steam", ""}, {"send notepad to steam", ""},
	// looser ways of saying the plain things
	{"i want to open steam now", "app Steam"}, {"let me play some example quest", "game Example Quest"},
	{"the volume should be at 30", "volume 30"}, {"get the volume down to 30 percent", "volume 30"},
}

func TestFixed(t *testing.T) {
	for _, r := range requests {
		action, name, ok := Fixed(r.said, names)
		got := ""
		if ok {
			got = action + " " + name
		}
		if got != r.want {
			t.Errorf("%q: %q, want %q", r.said, got, r.want)
		}
		if ok && !Plain(action) {
			t.Errorf("%q: %s is not plain", r.said, action)
		}
	}
}

func TestSpent(t *testing.T) {
	b := &Book{Path: filepath.Join(t.TempDir(), "spent.json")}
	now := time.Date(2026, 12, 24, 9, 0, 0, 0, time.UTC)
	u, ok := ClaudeUse([]byte(`{"type":"result","usage":{"input_tokens":10,"cache_creation_input_tokens":90,"cache_read_input_tokens":500,"output_tokens":20}}`))
	if !ok || u != (Use{100, 500, 20}) {
		t.Fatal(u, ok)
	}
	if _, ok := ClaudeUse([]byte(`{"type":"assistant","usage":{"input_tokens":1}}`)); ok {
		t.Error("counted twice")
	}
	b.Used("claude", u, now.AddDate(0, 0, -40)) // too old to keep
	b.Free(now)
	b.Used("claude", u, now)
	b.Thrown("claude", now)
	b.Thrown("claude", now) // once only
	if got, want := b.Week(now), "1 with no AI. claude answered 1 with 120 tokens, 500 more reused, 120 thrown away"; got != want {
		t.Error(got)
	}
	if t2, _ := os.ReadFile(b.Path); strings.Contains(string(t2), "2026-11") {
		t.Error("old days are kept")
	}
	if err := b.Clear(); err != nil || b.Week(now) != "" {
		t.Error(err)
	}
}
