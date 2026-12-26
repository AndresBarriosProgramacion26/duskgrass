// Package plug lets any AI that speaks the Model Context Protocol use Duskgrass. An AI gets a list of tools, and every one
// goes through the same steps, whichever AI it is: the person lets it in first, a tool that sends, buys, deletes, installs or
// changes security asks again each time, and nothing runs while a game has the screen or details are hidden.
package plug

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"

	"field/yes"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// Caller is who is using a tool. Local is true only for an AI that runs on this PC and sends nothing on. Nothing that plugs
// in can prove that, so every one that does is taken to be elsewhere.
type Caller struct {
	Name  string
	Local bool
}

// Plan looks at one call before anything happens. A question means it is put to the person, and run follows only a yes to
// exactly that. No question means run follows at once. What run returns goes back to the AI.
type Plan func(c Caller, arg string) (q *yes.Question, run func() (string, error), err error)

// Tool is one thing an AI can do.
type Tool struct {
	Name  string
	Does  string // tells the AI when to use it; nothing private, because any connected program can see the list
	Takes string // what its one argument is; empty when it takes none
	Reads bool   // it only reads
	Plan  Plan
}

// Do is for what only opens or switches something.
func Do(f func(arg string) error) Plan {
	return func(_ Caller, arg string) (*yes.Question, func() (string, error), error) {
		return nil, func() (string, error) { return "Done", f(arg) }, nil
	}
}

// Read is for words that may go to any AI that was let in.
func Read(f func(arg string) (string, error)) Plan {
	return func(_ Caller, arg string) (*yes.Question, func() (string, error), error) {
		return nil, func() (string, error) { return f(arg) }, nil
	}
}

const (
	shown  = 12  // lines of the person's own things in one question
	across = 200 // letters in one of them
)

// Share is for the person's own things, such as what waits for them: every call shows the very lines that would go, and only
// those go, after a yes. An AI on this PC that sends nothing on is not asked for.
func Share(title string, f func(arg string) ([]string, error)) Plan {
	return func(c Caller, arg string) (*yes.Question, func() (string, error), error) {
		all, err := f(arg)
		if err != nil {
			return nil, nil, err
		}
		var lines []string
		for _, l := range all {
			if l = yes.Clean(l); l == "" {
				continue
			}
			if r := []rune(l); len(r) > across {
				l = string(r[:across-1]) + "…"
			}
			lines = append(lines, l)
		}
		if n := len(lines) - shown; n > 0 {
			lines = append(lines[:shown], fmt.Sprintf("And %d more, which are not sent", n))
		}
		if len(lines) == 0 {
			return nil, func() (string, error) { return "There is nothing", nil }, nil
		}
		send := func() (string, error) { return strings.Join(lines, "\n"), nil }
		if c.Local {
			return nil, send, nil
		}
		return &yes.Question{Title: title, Lines: lines, Yes: "Send it"}, send, nil
	}
}

// Careful is for what sends, buys, deletes, installs or changes security: it asks every time.
func Careful(f func(arg string) (yes.Question, func() error, error)) Plan {
	return func(_ Caller, arg string) (*yes.Question, func() (string, error), error) {
		q, run, err := f(arg)
		if err != nil {
			return nil, nil, err
		}
		return &q, func() (string, error) { return "Done", run() }, nil
	}
}

// Hub is what the AIs plug into.
type Hub struct {
	Tools     []Tool
	Questions *yes.Desk
	Busy      func() error                // why nothing may run now, or nil
	Show      func()                      // brings a waiting question to the person
	Means     []string                    // what letting an AI in means, one fact each, for that question
	Log       func(who, what, how string) // hears of every call; never what was asked or found. May be nil
	Clock     func() time.Time            // only for a test

	mu    sync.Mutex
	ais   map[string]*ai
	again time.Time // after a no to letting one in, none is asked about until then
}

type ai struct {
	name   string
	server *mcp.Server

	asking sync.Mutex // one question about letting it in at a time
	limits            // under the hub's lock
}

const (
	longest = 2000 // letters in an argument
	most    = 20   // AIs in one run
	pause   = time.Minute
	rest    = 10 * time.Minute // how long a refused call, or an AI that was refused often, waits
	enough  = 3                // noes in a row that put an AI out
)

var (
	errNo   = errors.New("The person did not say yes, so nothing was done")
	errMany = errors.New("Too many different AIs have connected. Restart Duskgrass")
)

// Name is what an AI calls itself, cut down to what is safe to show in a question.
func Name(s string) string {
	s = strings.Join(strings.Fields(strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || strings.ContainsRune(" -_.", r) {
			return r
		}
		return ' '
	}, s)), " ")
	if r := []rune(s); len(r) > 40 {
		s = strings.TrimSpace(string(r[:40]))
	}
	if s == "" {
		return "An AI"
	}
	return s
}

// seen takes out of an AI's words the letters nobody can see, such as tags and marks that turn text around: a yes to the
// line in a question must be a yes to all of it, and nothing may ride along unseen in a search or an address. The joiners
// stay, because Sinhala needs them.
func seen(s string) string {
	return strings.Map(func(r rune) rune {
		if r != 0x200c && r != 0x200d && (unicode.Is(unicode.Cf, r) || r >= 0xe0100 && r <= 0xe01ef) {
			return -1
		}
		return r
	}, s)
}

// Server gives the server for the AI of that name, or nil when there are too many.
func (h *Hub) Server(name string) *mcp.Server {
	name = Name(name)
	h.mu.Lock()
	defer h.mu.Unlock()
	if a := h.ais[name]; a != nil {
		return a.server
	}
	if len(h.ais) >= most {
		return nil
	}
	a := &ai{name: name, server: mcp.NewServer(&mcp.Implementation{Name: "duskgrass", Version: "1"}, &mcp.ServerOptions{Instructions: howToBehave})}
	for _, t := range h.Tools {
		a.server.AddTool(describe(t), func(ctx context.Context, r *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			said, yesed, err := h.call(ctx, a, t, r.Params.Arguments)
			how := "done"
			switch {
			case errors.Is(err, errNo):
				how = "you said no"
			case errors.Is(err, errStopped) || err != nil && h.stoppedNow(a):
				how, err = "stopped", errStopped
			case errors.Is(err, errLoop) || errors.Is(err, errOne) || errors.Is(err, errSaidNo):
				how = "refused"
			case err != nil:
				how = "failed"
			}
			h.note(a, t.Name, how)
			if err != nil {
				said = err.Error()
			}
			content := []mcp.Content{&mcp.TextContent{Text: said}}
			if yesed && err == nil {
				content = append(content, &mcp.TextContent{Text: onceOnly})
			}
			return &mcp.CallToolResult{IsError: err != nil, Content: content}, nil
		})
	}
	if h.ais == nil {
		h.ais = map[string]*ai{}
	}
	h.ais[name] = a
	return a.server
}

func describe(t Tool) *mcp.Tool {
	schema := map[string]any{"type": "object", "additionalProperties": false}
	if t.Takes != "" {
		schema["properties"] = map[string]any{"name": map[string]any{"type": "string", "description": t.Takes, "maxLength": longest}}
		schema["required"] = []string{"name"}
	}
	return &mcp.Tool{Name: t.Name, Description: t.Does, InputSchema: schema, Annotations: &mcp.ToolAnnotations{ReadOnlyHint: t.Reads}}
}

func (h *Hub) busy() error {
	if h.Busy == nil {
		return nil
	}
	return h.Busy()
}

// agreed puts q to the person and waits.
func (h *Hub) agreed(ctx context.Context, q yes.Question) error {
	if h.Show != nil {
		shown := time.AfterFunc(100*time.Millisecond, h.Show) // once the question is up
		defer shown.Stop()
	}
	ok, err := h.Questions.Wait(ctx, q)
	if err != nil {
		return err
	}
	if !ok {
		return errNo
	}
	return nil
}

// letIn asks when an AI first does something, and again once that yes has run out.
func (h *Hub) letIn(ctx context.Context, a *ai) error {
	a.asking.Lock()
	defer a.asking.Unlock()
	h.mu.Lock()
	in, wait := h.now().Before(a.until), h.now().Before(h.again) || h.now().Before(a.again)
	h.mu.Unlock()
	if in {
		return nil
	}
	if wait { // under whatever name
		return errNo
	}
	err := h.agreed(ctx, yes.Question{
		Title: "Let “" + a.name + "” use Duskgrass?",
		Lines: append(slices.Clone(h.Means), "What you let it see goes wherever that AI runs. This yes lasts one hour, and you can stop it in Settings"),
		Yes:   "Let it in",
		From:  a.name,
	})
	h.mu.Lock()
	switch {
	case errors.Is(err, errNo):
		h.again = h.now().Add(pause)
	case err == nil && !a.stopped:
		a.until = h.now().Add(stays)
	}
	h.mu.Unlock()
	if err == nil || errors.Is(err, errNo) {
		h.log(a.name, "", map[bool]string{true: "let in", false: "not let in"}[err == nil])
	}
	return err
}

// resting says why this call is not looked at now: it got no yes a short while ago, or its question is still waiting.
func (h *Hub) resting(a *ai, call string) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	switch {
	case !h.now().Before(a.refused[call]):
		return nil
	case a.asked:
		return errOne
	}
	return errSaidNo
}

// begun marks a call as asked about, so that the same one can't pile up or come straight back.
func (h *Hub) begun(a *ai, call string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	now := h.now()
	for c, until := range a.refused {
		if now.After(until) {
			delete(a.refused, c)
		}
	}
	if now.Before(a.refused[call]) {
		return false
	}
	if a.refused == nil {
		a.refused = map[string]time.Time{}
	}
	a.refused[call] = now.Add(rest)
	return true
}

// answered takes the mark away again unless the person did not say yes, and puts an AI out that is refused over and over.
func (h *Hub) answered(a *ai, call string, err error) {
	h.mu.Lock()
	no := errors.Is(err, errNo)
	if !no {
		delete(a.refused, call)
		if err == nil {
			a.noes = 0
		}
		h.mu.Unlock()
		return
	}
	a.noes++
	out := a.noes >= enough
	if out {
		a.noes, a.until, a.again = 0, time.Time{}, h.now().Add(rest)
	}
	h.mu.Unlock()
	if out {
		h.log(a.name, "", "put out after three noes")
	}
}

// call also says whether the person was asked and said yes.
func (h *Hub) call(ctx context.Context, a *ai, t Tool, raw json.RawMessage) (said string, yesed bool, err error) {
	if line, ok := ctx.Value(leftKey{}).(context.Context); ok {
		var end context.CancelFunc
		ctx, end = context.WithCancel(ctx)
		defer end()
		defer context.AfterFunc(line, end)()
	}
	var in map[string]string
	if len(raw) > 0 && json.Unmarshal(raw, &in) != nil {
		return "", false, errors.New("That could not be read")
	}
	arg, given := in["name"]
	arg = seen(arg) // what a question shows is all that is done
	delete(in, "name")
	if len(in) > 0 || given != (t.Takes != "") || len([]rune(arg)) > longest {
		return "", false, errors.New("That is not how this tool is used")
	}
	key := t.Name + "\x00" + strings.ToLower(arg)
	ctx, over, err := h.begin(ctx, a, key, t.Reads)
	if err != nil {
		return "", false, err
	}
	defer over()
	if err := h.busy(); err != nil {
		return "", false, err
	}
	if err := h.letIn(ctx, a); err != nil {
		return "", false, err
	}
	call := t.Name + "\x00" + arg
	if err := h.resting(a, call); err != nil {
		return "", false, err
	}
	q, run, err := t.Plan(Caller{Name: a.name}, arg)
	if err != nil {
		return "", false, err
	}
	if q != nil {
		done, err := h.hold(a)
		if err != nil {
			return "", false, err
		}
		defer done()
		asked := *q
		asked.From = a.name    // the question shows who
		if !h.begun(a, call) { // the same question was just refused
			return "", false, errSaidNo
		}
		err = h.agreed(ctx, asked)
		h.answered(a, call, err)
		if err != nil {
			return "", false, err
		}
	} else if err := h.busy(); err != nil { // a game may have started while the person was deciding to let it in
		return "", false, err
	}
	if h.stoppedNow(a) {
		return "", false, errStopped
	}
	said, err = run()
	return said, q != nil, err
}
