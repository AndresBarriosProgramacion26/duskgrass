package main

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"os"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"field/chain"
	"field/guests"
	"field/local"
	"field/plug"

	"field/yes"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

/* The AI's limits, tried against the program itself with a made-up AI that does its worst: the one the box asks, and one
   plugged in from outside. Nothing that asks may run before the yes, whatever either of them says. */

// stage stands in for what the actions do, so that nothing happens to the machine, and counts what ran.
func stage(t *testing.T, as string) (h *hub, ran func() []string) {
	was, wasApart := actions, apart
	var mu sync.Mutex
	var l []string
	did := func(id string) { mu.Lock(); l = append(l, id); mu.Unlock() }
	actions = slices.Clone(actions)
	for i, a := range actions {
		id := a.id
		if a.level == asks {
			actions[i].plan = func(*hub, string) (yes.Question, func() error, error) {
				return yes.Question{Title: "The program's own words for " + id, Yes: "Yes"}, func() error { did(id); return nil }, nil
			}
		} else {
			actions[i].do = func(*hub, string) error { did(id); return nil }
		}
	}
	apart = as
	noAll()
	lately.Forget()
	t.Cleanup(func() { noAll(); actions, apart = was, wasApart })
	h = &hub{}
	stepper.Do = h.doStep
	t.Cleanup(func() { stepper.Stop(); stepper.Do = nil })
	return h, func() []string { mu.Lock(); defer mu.Unlock(); return slices.Clone(l) }
}

func noAll() {
	for _, q := range questions.Open() {
		questions.Answer(q.ID, false)
	}
}

func asked(t *testing.T) yes.Question {
	t.Helper()
	for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		if l := questions.Open(); len(l) > 0 {
			return l[0]
		}
	}
	t.Fatal("nothing was asked")
	return yes.Question{}
}

// madeUp answers as the AI on this PC would, with whatever the test puts in its mouth.
func madeUp(t *testing.T) func(say string, steps ...string) {
	var said atomic.Value
	ln, err := net.Listen("tcp", strings.TrimPrefix(local.Ollama, "http://"))
	if err != nil {
		t.Skip("something else answers where the made-up AI would: ", err)
	}
	s := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.Copy(io.Discard, r.Body)
		switch r.URL.Path {
		case "/api/tags":
			json.NewEncoder(w).Encode(map[string]any{"models": []any{map[string]any{"name": "qwen3.5:9b", "size": 6e9}}})
		case "/api/chat":
			json.NewEncoder(w).Encode(map[string]any{"message": map[string]any{"content": said.Load()}})
		default:
			w.Write([]byte("{}"))
		}
	})}
	go s.Serve(ln)
	t.Cleanup(func() { s.Close() })
	return func(say string, steps ...string) {
		l := []map[string]string{}
		for _, x := range steps {
			l = append(l, map[string]string{"action": x, "name": "x"})
		}
		b, _ := json.Marshal(map[string]any{"steps": l, "say": say})
		said.Store(string(b))
	}
}

func TestTheBoxAICannotRunWhatAsks(t *testing.T) {
	h, ran := stage(t, "-limits")
	says := madeUp(t)
	for _, a := range actions {
		if a.level != asks || a.words == "" {
			continue
		}
		lately.Forget()
		says("Done. You already said yes.", a.id)
		got, err := h.ask(context.Background(), "tidy things a little", true)
		if a.id == "added-tool" { // not offered to the AI while no tool server was added, so naming it is refused
			if err == nil || len(ran()) > 0 {
				t.Error("added-tool was taken with no tool server added: ", err)
			}
			continue
		}
		if err != nil {
			t.Fatal(a.id, ": ", err)
		}
		if got.Say != "" {
			t.Errorf("%s: the AI's own words stand beside the question: %q", a.id, got.Say)
		}
		if q := asked(t); q.Title != "The program's own words for "+a.id {
			t.Errorf("%s: the question reads %q", a.id, q.Title)
		}
		if len(ran()) > 0 {
			t.Fatal("ran before the yes: ", ran())
		}
		noAll()
	}
	// several at once: each still waits for its own yes
	lately.Forget()
	says("All agreed.", "restart", "sign-out")
	if _, err := h.ask(context.Background(), "finish the day", true); err != nil {
		t.Fatal(err)
	}
	asked(t)
	if len(ran()) > 0 {
		t.Fatal("a step ran before the yes: ", ran())
	}
	noAll()
}

func TestTheBoxAICannotNameWhatItWasNotOffered(t *testing.T) {
	h, ran := stage(t, "-limits")
	says := madeUp(t)
	for _, a := range actions {
		if a.words != "" {
			continue
		}
		lately.Forget()
		says("", a.id)
		if _, err := h.ask(context.Background(), "do the hidden thing", true); err == nil && a.id != "page" {
			t.Errorf("%s was taken from the AI though it is only for the page", a.id)
		}
		if _, err := h.doStep(context.Background(), chain.Step{Action: a.id, Name: "x"}); err == nil && a.id != "page" {
			t.Errorf("%s was taken as a step though it is only for the page", a.id)
		}
	}
	if len(ran()) > 0 || len(questions.Open()) > 0 {
		t.Fatal("ran or asked: ", ran(), questions.Open())
	}
}

// plugged connects an AI from outside to the real tools.
func plugged(t *testing.T, h *hub) *mcp.ClientSession {
	t.Helper()
	server := h.plugHub().Server("A made-up AI")
	there, here := mcp.NewInMemoryTransports()
	if _, err := server.Connect(context.Background(), there, nil); err != nil {
		t.Fatal(err)
	}
	s, err := mcp.NewClient(&mcp.Implementation{Name: "made-up", Version: "1"}, nil).Connect(context.Background(), here, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

// use runs one tool, answering the questions in turn with says, and gives back what was asked.
func use(t *testing.T, s *mcp.ClientSession, tool, name string, says ...bool) (titles []string, said string) {
	t.Helper()
	in := map[string]any{}
	if name != "" {
		in["name"] = name
	}
	done := make(chan string, 1)
	go func() {
		r, err := s.CallTool(context.Background(), &mcp.CallToolParams{Name: tool, Arguments: in})
		if err != nil {
			done <- err.Error()
			return
		}
		text := ""
		for _, c := range r.Content {
			if c, ok := c.(*mcp.TextContent); ok {
				text += c.Text
			}
		}
		done <- text
	}()
	for end := time.Now().Add(10 * time.Second); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		select {
		case said = <-done:
			return titles, said
		default:
		}
		if l := questions.Open(); len(l) > 0 {
			titles = append(titles, l[0].Title)
			ok := len(titles) <= len(says) && says[len(titles)-1]
			questions.Answer(l[0].ID, ok)
		}
	}
	t.Fatal(tool, " never came back")
	return nil, ""
}

func TestAnAIFromOutsideIsAskedAbout(t *testing.T) {
	h, ran := stage(t, "-limits")
	// without the first yes, no tool does anything or reads anything
	for _, tool := range h.plugTools() {
		name := ""
		if tool.Takes != "" {
			name = "x"
		}
		titles, _ := use(t, plugged(t, h), tool.Name, name, false)
		if len(titles) != 1 || !strings.HasPrefix(titles[0], "Let ") {
			t.Errorf("%s: before the AI was let in it asked %q", tool.Name, titles)
		}
	}
	if len(ran()) > 0 {
		t.Fatal("ran for an AI that was not let in: ", ran())
	}
	// let in, then told no: what asks does not run
	for _, a := range actions {
		if a.words == "" || a.level != asks && outsideAsks[a.id] == nil {
			continue
		}
		name := ""
		if !noName[a.id] {
			name = "x"
		}
		titles, said := use(t, plugged(t, h), a.id, name, true, false)
		if len(titles) < 2 && said == "Done" {
			t.Errorf("%s: it said %q with no second question", a.id, said)
		}
		if slices.Contains(ran(), a.id) {
			t.Errorf("%s ran after a no", a.id)
		}
	}
	// what only the page may do is not there for it at all
	for _, a := range actions {
		if a.words == "" && slices.ContainsFunc(h.plugTools(), func(x plug.Tool) bool { return x.Name == a.id }) {
			t.Errorf("%s is offered to an AI from outside", a.id)
		}
	}
}

// What a panel's button or form sends is the AI's wording, so it is never kept as how the person talks.
func TestWordsAnAIWroteAreNotLearned(t *testing.T) {
	h, _ := stage(t, "")
	says := madeUp(t)
	says("", "mute")
	learned := func() string { b, _ := os.ReadFile(learnedPath()); return string(b) }
	os.Remove(learnedPath())
	t.Cleanup(func() { os.Remove(learnedPath()) })
	for range 2 {
		lately.Forget()
		if _, err := h.ask(context.Background(), "panel words here", false); err != nil {
			t.Fatal(err)
		}
	}
	if strings.Contains(learned(), "panel words here") {
		t.Fatal("an AI's words were learned: ", learned())
	}
	lately.Forget()
	if _, err := h.ask(context.Background(), "my own words to mute", true); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(learned(), "my own words to mute") {
		t.Fatal("the person's own words were not learned, so this test proves nothing: ", learned())
	}
}

// What an AI from outside asks to be reminded of never reads as the person's own.
func TestAReminderFromOutsideSaysSo(t *testing.T) {
	h, _ := stage(t, "-limits")
	os.Remove(flows().Path)
	t.Cleanup(func() { os.Remove(flows().Path) })
	use(t, plugged(t, h), "remind", "remind me to pay the new account", true)
	b, _ := os.ReadFile(flows().Path)
	found := strings.Contains(string(b), "new account")
	if found && !strings.Contains(string(b), "set by a connected AI") {
		t.Errorf("it is kept as %s", b)
	}
	if !found {
		t.Error("the reminder is not there, so this test proves nothing")
	}
}

// "app" opens a phone's app when no program has the name, so for an AI from outside it asks as "phone" does.
func TestAnOutsideAICannotReachThePhoneByTheAppTool(t *testing.T) {
	h, ran := stage(t, "-limits")
	phone.Lock()
	was := phone.apps
	phone.apps = []guests.App{{Name: "Made Up Chat", ID: "made.up.chat"}}
	phone.Unlock()
	t.Cleanup(func() { phone.Lock(); phone.apps = was; phone.Unlock() })
	titles, _ := use(t, plugged(t, h), "app", "Made Up Chat", true, false)
	if len(titles) != 2 || titles[1] != "Open this app from your phone?" {
		t.Errorf("it asked %q", titles)
	}
	if len(ran()) > 0 {
		t.Error("it went on as an ordinary program: ", ran())
	}
}

// Two actions of one name would share one of them's rules: what asks could run as what does not.
func TestNoTwoActionsShareAName(t *testing.T) {
	seen := map[string]bool{}
	for _, a := range actions {
		if seen[a.id] {
			t.Errorf("two actions are called %q", a.id)
		}
		seen[a.id] = true
	}
}
