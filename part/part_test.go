package part

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const good = `{"id":"llama","name":"llama.cpp","about":"A model","slot":"model","talk":"openai","address":"http://127.0.0.1:8080","touches":{"net":["this-pc"],"uses":["gpu"]}}`

func put(t *testing.T, dir, name, text string) string {
	p := filepath.Join(dir, "parts", name)
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestAddedAndTakenAway(t *testing.T) {
	dir := t.TempDir()
	if l, no := Added(dir); len(l)+len(no) != 0 {
		t.Fatal("nothing was added")
	}
	p := put(t, dir, "llama.json", good)
	l, no := Added(dir, "local", "claude")
	if len(l) != 1 || l[0].ID != "llama" || len(no) != 0 {
		t.Fatal(l, no)
	}
	if l, no := Added(dir, "LLAMA"); len(l) != 0 || len(no) != 1 {
		t.Error("a file can't take a name that is in use")
	}
	os.Remove(p)
	if l, _ := Added(dir); len(l) != 0 {
		t.Error("taking the file away removes the part")
	}
}

func TestRefused(t *testing.T) {
	change := func(from, to string) string {
		if !strings.Contains(good, from) {
			t.Fatal("no", from)
		}
		return strings.Replace(good, from, to, 1)
	}
	for why, bad := range map[string]string{
		"somewhere else":   change("127.0.0.1:8080", "192.168.1.2:8080"),
		"a name elsewhere": change("127.0.0.1:8080", "example.com"),
		"a user in it":     change("127.0.0.1", "a@127.0.0.1"),
		"a program":        change(`"talk":"openai"`, `"talk":"command"`),
		"another slot":     change(`"slot":"model"`, `"slot":"program"`),
		"no declaration":   change(`,"touches":{"net":["this-pc"],"uses":["gpu"]}`, ``),
		"the internet":     change(`["this-pc"]`, `["this-pc","internet"]`),
		"files":            change(`"uses":["gpu"]`, `"files":["documents"]`),
		"the microphone":   change(`["gpu"]`, `["mic"]`),
		"an unknown word":  change(`"slot"`, `"run":"x.exe","slot"`),
		"not json":         "{",
	} {
		dir := t.TempDir()
		put(t, dir, "x.json", bad)
		if l, no := Added(dir); len(l) != 0 || len(no) != 1 || no[0].Why == "" {
			t.Error(why, "was taken in", l)
		}
	}
}

func TestSwitch(t *testing.T) {
	dir := t.TempDir()
	if !On(dir, "a") {
		t.Fatal("a part is on until it is turned off")
	}
	for _, on := range []bool{false, false, true, false} {
		if err := Set(dir, "a", on); err != nil || On(dir, "a") != on || !On(dir, "b") {
			t.Fatal(on, err)
		}
	}
	os.WriteFile(filepath.Join(dir, "parts-off.json"), []byte("{"), 0o600)
	if On(dir, "b") || Set(dir, "b", true) == nil {
		t.Error("switches that can't be read turn nothing on")
	}
}

func TestTouches(t *testing.T) {
	var none *Touches
	if none.Check() == nil || (&Touches{}).Check() != nil {
		t.Error("nothing must still be said")
	}
	for _, bad := range []Touches{{Net: []string{"any"}}, {Net: []string{"*.example.com"}}, {Uses: []string{"all"}}, {Files: []string{`C:\`}}, {Run: []string{`C:\x.exe`}}, {Leaves: []string{"words"}}} {
		if bad.Check() == nil {
			t.Error("accepted", bad)
		}
	}
	if h := (&Touches{Net: []string{"api.anthropic.com"}, Leaves: []string{"words"}}); h.Check() != nil || h.Words()[0] != "reaches api.anthropic.com" {
		t.Error("a host can be named")
	}
	w := (&Touches{Net: []string{"internet"}, Files: []string{"music", "downloads:write"}, Run: []string{"mpv"}, Leaves: []string{"what you type"}}).Words()
	if len(w) != 5 || w[2] != "changes your downloads folder" {
		t.Error(w)
	}
}
