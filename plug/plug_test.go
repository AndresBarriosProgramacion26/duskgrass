package plug

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"field/yes"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type pc struct {
	mu    sync.Mutex
	did   []string
	asked []yes.Question
	say   func(yes.Question) *bool // nil leaves the question open
	busy  error
	hub   *Hub
}

func (p *pc) note(s string) { p.mu.Lock(); p.did = append(p.did, s); p.mu.Unlock() }
func (p *pc) done() string  { p.mu.Lock(); defer p.mu.Unlock(); return strings.Join(p.did, ",") }
func (p *pc) questions() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.asked)
}

var sure, never = true, false

func newPC() *pc {
	p := &pc{say: func(yes.Question) *bool { return &sure }}
	d := &yes.Desk{}
	d.Show = func(l []yes.Question) {
		if len(l) == 0 {
			return
		}
		q := l[len(l)-1]
		p.mu.Lock()
		p.asked = append(p.asked, q)
		a := p.say(q)
		p.mu.Unlock()
		if a != nil {
			go d.Answer(q.ID, *a)
		}
	}
	p.hub = &Hub{Questions: d, Means: []string{"It can open programs"}, Busy: func() error { p.mu.Lock(); defer p.mu.Unlock(); return p.busy }, Tools: []Tool{
		{Name: "app", Does: "open a program", Takes: "the program", Plan: Do(func(a string) error { p.note("app " + a); return nil })},
		{Name: "names", Does: "list names", Reads: true, Plan: Read(func(string) (string, error) { p.note("names"); return "Work, Play", nil })},
		{Name: "restart", Does: "restart the PC", Plan: Careful(func(string) (yes.Question, func() error, error) {
			return yes.Question{Title: "Restart the PC?", Yes: "Restart"}, func() error { p.note("restart"); return nil }, nil
		})},
	}}
	return p
}

// connect goes the whole way an agent does: a client, the bridge, the address file and the server.
func connect(t *testing.T, p *pc, who string) (*mcp.ClientSession, string) {
	t.Helper()
	web := httptest.NewServer(p.hub.Handler("the-key"))
	t.Cleanup(web.Close)
	file := filepath.Join(t.TempDir(), "plug.json")
	b, _ := json.Marshal(Address{web.URL, "the-key"})
	os.WriteFile(file, b, 0o600)
	ctx, stop := context.WithCancel(context.Background())
	t.Cleanup(stop)
	near, far := mcp.NewInMemoryTransports()
	go Bridge(ctx, file, who, far)
	s, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil).Connect(ctx, near, nil)
	if err != nil {
		t.Fatal(err)
	}
	return s, file
}

func use(t *testing.T, s *mcp.ClientSession, tool string, args map[string]any) (string, bool) {
	t.Helper()
	r, err := s.CallTool(context.Background(), &mcp.CallToolParams{Name: tool, Arguments: args})
	if err != nil {
		t.Fatal(err)
	}
	return r.Content[0].(*mcp.TextContent).Text, !r.IsError
}

func TestAskedOnceThenOnlyForBigThings(t *testing.T) {
	p := newPC()
	s, _ := connect(t, p, "Codex")
	if told := s.InitializeResult().Instructions; told != howToBehave {
		t.Fatal("the AI is not told:", told)
	}
	l, err := s.ListTools(context.Background(), nil)
	if err != nil || len(l.Tools) != 3 {
		t.Fatal(l, err)
	}
	if p.questions() != 0 {
		t.Fatal("looking at the list asked")
	}
	if said, ok := use(t, s, "app", map[string]any{"name": "Zen"}); !ok {
		t.Fatal(said)
	}
	if said, ok := use(t, s, "names", nil); !ok || said != "Work, Play" {
		t.Fatal(said)
	}
	if p.questions() != 1 || !strings.Contains(p.asked[0].Title, "Codex") {
		t.Fatal(p.asked)
	}
	use(t, s, "restart", nil)
	use(t, s, "restart", nil)
	if p.questions() != 3 || p.asked[2].From != "Codex" || p.done() != "app Zen,names,restart,restart" {
		t.Fatal(p.asked, p.done())
	}
}

func TestANoStopsIt(t *testing.T) {
	p := newPC()
	p.say = func(yes.Question) *bool { return &never }
	s, _ := connect(t, p, "Codex")
	for range 3 {
		if _, ok := use(t, s, "app", map[string]any{"name": "Zen"}); ok {
			t.Fatal("ran after a no")
		}
	}
	if p.questions() != 1 || p.done() != "" {
		t.Fatal(p.questions(), p.done())
	}
}

func TestANoToOneThingKeepsItUndone(t *testing.T) {
	p := newPC()
	p.say = func(q yes.Question) *bool { a := q.Yes != "Restart"; return &a }
	s, _ := connect(t, p, "Codex")
	if _, ok := use(t, s, "restart", nil); ok || p.done() != "" {
		t.Fatal(p.done())
	}
}

func TestEachAIIsAskedFor(t *testing.T) {
	p := newPC()
	a, _ := connect(t, p, "Codex")
	b, _ := connect(t, p, "Claude Code")
	use(t, a, "names", nil)
	use(t, b, "names", nil)
	if p.questions() != 2 {
		t.Fatal(p.asked)
	}
}

func TestNothingWhileBusy(t *testing.T) {
	p := newPC()
	p.busy = errors.New("A game has the screen")
	s, _ := connect(t, p, "Codex")
	if said, ok := use(t, s, "app", map[string]any{"name": "Zen"}); ok || said != "A game has the screen" || p.questions() != 0 || p.done() != "" {
		t.Fatal(said, p.done())
	}
}

func TestWrongArguments(t *testing.T) {
	p := newPC()
	s, _ := connect(t, p, "Codex")
	for tool, args := range map[string]map[string]any{
		"app":     nil,
		"names":   {"name": "x"},
		"restart": {"force": "true"},
	} {
		if _, ok := use(t, s, tool, args); ok {
			t.Fatal(tool, args)
		}
	}
	if _, ok := use(t, s, "app", map[string]any{"name": strings.Repeat("a", longest+1)}); ok || p.done() != "" {
		t.Fatal(p.done())
	}
}

// An agent that gives up takes its question with it, so a later yes can't run what nobody waits for.
func TestGivingUpClosesTheQuestion(t *testing.T) {
	p := newPC()
	p.say = func(q yes.Question) *bool {
		if q.Yes == "Restart" {
			return nil
		}
		return &sure
	}
	s, _ := connect(t, p, "Codex")
	use(t, s, "names", nil)
	ctx, stop := context.WithTimeout(context.Background(), time.Second)
	defer stop()
	s.CallTool(ctx, &mcp.CallToolParams{Name: "restart"})
	for end := time.Now().Add(5 * time.Second); len(p.hub.Questions.Open()) > 0; time.Sleep(20 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("the question is still open")
		}
	}
	if err := p.hub.Questions.Answer(p.asked[len(p.asked)-1].ID, true); !errors.Is(err, yes.ErrGone) || p.done() != "names" {
		t.Fatal(err, p.done())
	}
}

func TestOnlyWithTheKeyAndNoWebPage(t *testing.T) {
	web := httptest.NewServer(newPC().hub.Handler("the-key"))
	defer web.Close()
	for _, h := range []map[string]string{{}, {"Authorization": "Bearer wrong"}, {"Authorization": "Bearer the-key", "Origin": "http://evil.example"}} {
		r, _ := http.NewRequest("POST", web.URL, strings.NewReader("{}"))
		for k, v := range h {
			r.Header.Set(k, v)
		}
		a, err := http.DefaultClient.Do(r)
		if err != nil || a.StatusCode != 403 {
			t.Fatal(h, a.StatusCode, err)
		}
	}
}

func TestNotRunningAndRestarted(t *testing.T) {
	err := Bridge(context.Background(), filepath.Join(t.TempDir(), "none"), "Codex", nil)
	if !errors.Is(err, errNotRunning) {
		t.Fatal(err)
	}
	p := newPC()
	s, file := connect(t, p, "Codex")
	os.Remove(file)
	if said, ok := use(t, s, "names", nil); ok || said != errNotRunning.Error() {
		t.Fatal(said)
	}
}

func TestName(t *testing.T) {
	for in, want := range map[string]string{"": "An AI", "Claude Code": "Claude Code", "a\n“yes”\u202eb": "a yes b", strings.Repeat("x", 90): strings.Repeat("x", 40)} {
		if got := Name(in); got != want {
			t.Errorf("%q: %q", in, got)
		}
	}
}

// Only what the question showed goes, and after a no, nothing.
func TestSharingShowsWhatGoes(t *testing.T) {
	p := newPC()
	var things []string
	for i := range 20 {
		things = append(things, fmt.Sprintf("thing %d\u200b %s", i, strings.Repeat("x", 300)))
	}
	send := true
	p.say = func(q yes.Question) *bool { a := q.Yes != "Send it" || send; return &a }
	p.hub.Tools = []Tool{{Name: "waiting", Does: "what waits", Reads: true, Plan: Share("Send what waits?", func(string) ([]string, error) { return things, nil })}}
	s, _ := connect(t, p, "Codex")
	said, ok := use(t, s, "waiting", nil)
	q := p.asked[len(p.asked)-1]
	if !ok || said != strings.Join(q.Lines, "\n") || !strings.Contains(said, "And 8 more") || strings.Contains(said, "thing 12") || strings.Contains(said, "\u200b") {
		t.Fatal(said, q.Lines)
	}
	send = false
	if said, ok := use(t, s, "waiting", nil); ok || strings.Contains(said, "thing 0") {
		t.Fatal(said)
	}
}

// An AI may hide letters in an argument that no question shows, such as tag letters that spell out words for a web search.
func TestNothingUnseenIsDone(t *testing.T) {
	p := newPC()
	s, _ := connect(t, p, "Codex")
	hidden := "Zen\U000E0073\U000E0065\u202e\u2066\u200b\U000E0100"
	if _, ok := use(t, s, "app", map[string]any{"name": hidden}); !ok || p.done() != "app Zen" {
		t.Fatalf("%q", p.done())
	}
	if got := seen("ක්\u200dර"); got != "ක්\u200dර" {
		t.Fatalf("Sinhala joiner was lost: %q", got)
	}
}

type clock struct {
	sync.Mutex
	t time.Time
}

func (c *clock) now() time.Time       { c.Lock(); defer c.Unlock(); return c.t }
func (c *clock) pass(d time.Duration) { c.Lock(); c.t = c.t.Add(d); c.Unlock() }
func timed(p *pc) (c *clock, log func() string) {
	c = &clock{t: time.Date(2026, 12, 24, 9, 0, 0, 0, time.UTC)}
	var mu sync.Mutex
	var lines []string
	p.hub.Clock = c.now
	p.hub.Log = func(who, what, how string) { mu.Lock(); lines = append(lines, who+" "+what+" "+how); mu.Unlock() }
	return c, func() string { mu.Lock(); defer mu.Unlock(); return strings.Join(lines, "; ") }
}

func TestTheYesThatLetsInRunsOut(t *testing.T) {
	p := newPC()
	c, log := timed(p)
	s, _ := connect(t, p, "Codex")
	use(t, s, "app", map[string]any{"name": "Zen"})
	c.pass(59 * time.Minute)
	use(t, s, "app", map[string]any{"name": "Zen"})
	if p.questions() != 1 || len(p.hub.Sessions()) != 1 {
		t.Fatal(p.questions(), p.hub.Sessions())
	}
	c.pass(2 * time.Minute)
	if len(p.hub.Sessions()) != 0 {
		t.Fatal("still let in")
	}
	use(t, s, "app", map[string]any{"name": "Zen"})
	if p.questions() != 2 {
		t.Fatal(p.questions())
	}
	if want := "Codex  let in; Codex app done"; !strings.HasPrefix(log(), want) || strings.Contains(log(), "Zen") {
		t.Fatal(log())
	}
}

func TestALoopIsCutOff(t *testing.T) {
	p := newPC()
	c, log := timed(p)
	s, _ := connect(t, p, "Codex")
	for range mostSame {
		if _, ok := use(t, s, "app", map[string]any{"name": "Zen"}); !ok {
			t.Fatal("refused early")
		}
	}
	if said, ok := use(t, s, "app", map[string]any{"name": "zen"}); ok || said != errLoop.Error() {
		t.Fatal(said)
	}
	for range mostCalls {
		use(t, s, "names", nil)
	}
	if said, ok := use(t, s, "names", nil); ok || said != errLoop.Error() {
		t.Fatal(said)
	}
	before := strings.Count(log(), "; ")
	for range 10 {
		use(t, s, "names", nil)
	}
	if strings.Count(log(), "; ") != before || !strings.Contains(log(), "more calls, not listed") {
		t.Fatal("a loop fills the list")
	}
	c.pass(window)
	if _, ok := use(t, s, "app", map[string]any{"name": "Zen"}); !ok {
		t.Fatal("refused after the pause")
	}
}

func TestANoIsNotAskedAgainAndAYesIsOnce(t *testing.T) {
	p := newPC()
	c, _ := timed(p)
	answer := false
	p.say = func(q yes.Question) *bool {
		if strings.HasPrefix(q.Title, "Let") {
			return &sure
		}
		return &answer
	}
	s, _ := connect(t, p, "Codex")
	use(t, s, "restart", nil)
	if said, _ := use(t, s, "restart", nil); said != errSaidNo.Error() || p.questions() != 2 {
		t.Fatal(said, p.questions())
	}
	c.pass(rest)
	answer = true
	r, err := s.CallTool(context.Background(), &mcp.CallToolParams{Name: "restart"})
	if err != nil || len(r.Content) != 2 || r.Content[1].(*mcp.TextContent).Text != onceOnly || p.done() != "restart" {
		t.Fatal(err, p.done())
	}
}

func TestStopEndsItAtOnce(t *testing.T) {
	p := newPC()
	_, log := timed(p)
	waiting := make(chan bool, 1)
	p.say = func(q yes.Question) *bool {
		if strings.HasPrefix(q.Title, "Let") {
			return &sure
		}
		waiting <- true
		return nil // the person has not answered
	}
	s, _ := connect(t, p, "Codex")
	got := make(chan string, 1)
	go func() {
		r, err := s.CallTool(context.Background(), &mcp.CallToolParams{Name: "restart"})
		if err != nil {
			got <- err.Error()
			return
		}
		got <- r.Content[0].(*mcp.TextContent).Text
	}()
	<-waiting
	if said, _ := use(t, s, "restart", nil); said != errOne.Error() {
		t.Fatal("a second question at once:", said)
	}
	if !p.hub.Stop("Codex") || p.hub.Stop("nobody") {
		t.Fatal("stop")
	}
	select {
	case said := <-got:
		if said != errStopped.Error() {
			t.Fatal(said)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("it went on waiting")
	}
	if said, _ := use(t, s, "app", map[string]any{"name": "Zen"}); said != errStopped.Error() || p.done() != "" {
		t.Fatal(said, p.done())
	}
	if len(p.hub.Questions.Open()) != 0 || !strings.Contains(log(), "Codex restart stopped") {
		t.Fatal(p.hub.Questions.Open(), log())
	}
}

// Asking again and again must not wear the person down into a yes.

func TestARetryDoesNotAskAgain(t *testing.T) {
	p := newPC()
	p.say = func(q yes.Question) *bool { a := q.Yes != "Restart"; return &a }
	s, _ := connect(t, p, "Codex")
	for range 5 {
		if _, ok := use(t, s, "restart", nil); ok {
			t.Fatal("ran after a no")
		}
	}
	if p.questions() != 2 || p.done() != "" { // one to let it in, one for the restart
		t.Fatal(p.questions(), p.done())
	}
}

func TestThreeNosPutAnAIOut(t *testing.T) {
	p := newPC()
	p.say = func(q yes.Question) *bool { a := q.Yes == "Let it in"; return &a }
	p.hub.Tools = append(p.hub.Tools, Tool{Name: "web", Does: "search", Takes: "words", Plan: Careful(func(w string) (yes.Question, func() error, error) {
		return yes.Question{Title: "Search?", Lines: []string{w}, Yes: "Search"}, func() error { p.note("web " + w); return nil }, nil
	})})
	s, _ := connect(t, p, "Codex")
	for i := range 6 {
		use(t, s, "web", map[string]any{"name": fmt.Sprint("try ", i)})
	}
	if _, ok := use(t, s, "names", nil); ok {
		t.Error("it is still in")
	}
	if p.questions() != 4 || p.done() != "" { // in, then three noes
		t.Fatal(p.questions(), p.done())
	}
}
