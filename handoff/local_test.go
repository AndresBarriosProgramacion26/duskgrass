package handoff

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestAJobForTheAIOnThisPC(t *testing.T) {
	t.Setenv("OPENAI_API_KEY", "a-paid-key")
	t.Setenv("OPENCODE_PERMISSION", `{"bash":"allow"}`)
	d := desk(t, "")
	d.Env = nil
	d.Program = func() string { return "" } // Claude is not needed for this
	d.Local = func(string) (Other, error) {
		return Other{Program: os.Args[0], Address: "http://127.0.0.1:11434/", Model: "m"}, nil
	}
	id, err := d.StartWith(Here, "Tidy the list", nil, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	j := wait(t, d, id)
	if j.State != "done" || j.Turns[0].Answer != "Tidied." || j.Session != "o-1" || j.Who() != "The AI on this PC" || !slices.Equal(j.Made, []string{"list.md"}) {
		t.Errorf("%+v", j)
	}
	b, _ := os.ReadFile(filepath.Join(d.Dir, id, "seen.txt"))
	seen := string(b)
	for _, no := range []string{"a-paid-key", "OPENCODE_PERMISSION="} {
		if strings.Contains(seen, no) {
			t.Error("passed on:", no)
		}
	}
	for _, yes := range []string{`"*":"deny","read":"allow"`, `"external_directory":"deny"`, `http://127.0.0.1:11434/v1`, "HTTPS_PROXY=http://127.0.0.1:9", "OPENCODE_DISABLE_PROJECT_CONFIG=1", "run --pure --format json", "Tidy the list"} {
		if !strings.Contains(seen, yes) {
			t.Error("missing:", yes)
		}
	}
	if _, err := os.Stat(filepath.Join(d.work(id), ".git", "HEAD")); err != nil {
		t.Error("no fence:", err)
	}
	if err := d.More(id, "Shorter"); err != nil {
		t.Fatal(err)
	}
	wait(t, d, id)
	if b, _ = os.ReadFile(filepath.Join(d.Dir, id, "seen.txt")); !strings.Contains(string(b), "--session o-1") {
		t.Error(string(b))
	}
}

func TestNoOpenCode(t *testing.T) {
	d := desk(t, "works")
	if _, err := d.StartWith(Here, "x", nil, time.Now()); err != ErrNoLocal {
		t.Fatal(err)
	}
	if _, err := d.StartWith("other", "x", nil, time.Now()); err == nil || len(d.List()) != 0 {
		t.Fatal(err)
	}
}

func TestSettingsAreWhole(t *testing.T) {
	if s := (Other{Address: "http://127.0.0.1:1", Model: `a"b`}).settings(); !json.Valid([]byte(s)) {
		t.Error(s)
	}
}

// What one turn wrote must not run or steer OpenCode in the next: it runs the code in a .opencode folder, and git reads
// the folder's .git.
func TestFenceTakesAwayWhatWouldRun(t *testing.T) {
	work := t.TempDir()
	for _, p := range []string{".OpenCode/plugins/p.js", ".git/config", "kept.md"} {
		full := filepath.Join(work, p)
		if err := os.MkdirAll(filepath.Dir(full), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := fence(work); err != nil {
		t.Fatal(err)
	}
	for p, there := range map[string]bool{".OpenCode": false, ".git/config": false, ".git/HEAD": true, "kept.md": true} {
		if _, err := os.Stat(filepath.Join(work, p)); (err == nil) != there {
			t.Errorf("%s: there %v, want %v", p, err == nil, there)
		}
	}
}

// A job that goes over to another AI takes what was said with it, and gets no web.
func TestAJobGoesOverToAnotherAI(t *testing.T) {
	j := &Job{Given: []string{}, Carried: true}
	a := (&Desk{}).args(j)
	if slices.Contains(a, "WebSearch,WebFetch") || strings.Contains(strings.Join(a, " "), "WebSearch") {
		t.Fatal(a)
	}
}

func TestAStepWrittenOutIsNotADoneJob(t *testing.T) {
	for s, want := range map[string]bool{
		`{"name": "write", "arguments": {"filePath": "a.md", "content": "x"}}`: true,
		"```json\n{\"name\":\"Read\",\"parameters\":{}}\n```":                  true,
		"<tool_call>\n{}\n</tool_call>":                                        true,
		"I wrote a.md":                                                         false,
		`{"name": "Example Quest", "arguments": []}`:                           false,
		`{"name": "write"}`:                                                    false,
	} {
		if unrun(s) != want {
			t.Errorf("%q: %v", s, !want)
		}
	}
}
