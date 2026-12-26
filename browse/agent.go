package browse

/* An AI's way into the browser screen. The AIs plug into the desktop, and the screen is a process of its own, so they
   meet on this computer only, with a key that is written where only the person's own programs can read it. A call comes
   in two halves, as every ability here does: first what would be done and what to ask, then, after a yes, doing it. */

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"
)

// Request is one half of a call. With a Ticket it does what was planned; without one it plans.
type Request struct {
	Tool   string `json:"tool,omitempty"` // read, open, press, type, back, or visit for a link the person opened elsewhere
	Arg    string `json:"arg,omitempty"`
	Caller string `json:"caller,omitempty"`
	Local  bool   `json:"local,omitempty"` // the AI runs on this computer and sends nothing on
	Ticket string `json:"ticket,omitempty"`
}

// Reply is what comes back. With an Ask, the ticket is used only after the person said yes to exactly that.
type Reply struct {
	Ask    *Ask   `json:"ask,omitempty"`
	Ticket string `json:"ticket,omitempty"`
	Said   string `json:"said,omitempty"`
	Error  string `json:"error,omitempty"`
}

// Where is the file in which a running screen says how to reach it.
type Where struct {
	URL string `json:"url"`
	Key string `json:"key"`
}

const (
	ticketLife = 15 * time.Minute // longer than a question stays open
	tickets    = 20
)

var (
	ErrNoScreen = errors.New("The browser is not open")
	errNoPage   = errors.New("No web page is in front. Open one first")
)

type planned struct {
	step  Step
	until time.Time
}

// Agent answers for the browser screen. On runs a function on the browser's own goroutine; Show brings the screen forward.
type Agent struct {
	On   func(func(*Browser))
	Show func()

	mu      sync.Mutex
	pages   map[View]*Tools // one for each page, which keeps what was last read of it
	granted sync.Map        // "AI name|site" the person said yes to
	waiting map[string]planned
}

// with runs f where the browser may be touched, and waits for it.
func (a *Agent) with(ctx context.Context, f func(b *Browser)) error {
	done := make(chan struct{})
	a.On(func(b *Browser) {
		defer close(done)
		f(b)
	})
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// front is the tools for the page in front, or none on a start page.
func (a *Agent) front(ctx context.Context) (*Tools, error) {
	var view View
	open := map[View]bool{}
	if err := a.with(ctx, func(b *Browser) {
		for _, t := range b.tabs {
			if t.view != nil {
				open[t.view] = true
			}
		}
		if t := b.front(); t != nil && !t.blank() {
			view = t.view
		}
	}); err != nil {
		return nil, err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	for v := range a.pages {
		if !open[v] {
			delete(a.pages, v)
		}
	}
	if view == nil {
		return nil, nil
	}
	if a.pages == nil {
		a.pages = map[View]*Tools{}
	}
	if a.pages[view] == nil {
		a.pages[view] = &Tools{Page: NewPage(view), granted: &a.granted}
	}
	return a.pages[view], nil
}

// visit puts an address in a new tab and waits for it to arrive. A start page in front is used as it is.
func (a *Agent) visit(ctx context.Context, to string, already bool) error {
	if err := a.with(ctx, func(b *Browser) {
		for _, t := range b.tabs {
			if already && plain(t.URL) == plain(to) { // the person asked for a page that is open
				t.Home = false
				b.Do(Command{Do: "select", ID: t.ID})
				return
			}
		}
		if t := b.front(); t == nil || t.URL != "" {
			b.Do(Command{Do: "new"})
		}
		b.Do(Command{Do: "go", Text: to})
	}); err != nil {
		return err
	}
	if a.Show != nil {
		a.Show()
	}
	t, err := a.front(ctx)
	if err != nil || t == nil {
		return errors.New("The page did not open")
	}
	select { // the new view is on its empty page for a moment
	case <-time.After(300 * time.Millisecond):
	case <-ctx.Done():
	}
	t.Page.wait(ctx)
	return nil
}

func (a *Agent) plan(ctx context.Context, r Request) (Step, error) {
	c := Caller{Name: r.Caller, Away: !r.Local}
	t, err := a.front(ctx)
	if err != nil {
		return Step{}, err
	}
	if r.Tool == "open" || r.Tool == "visit" {
		to := Address(r.Arg)
		u, ok := web(to)
		if !ok {
			return Step{}, ErrNotWeb
		}
		if r.Tool == "visit" { // the person's own click, in another program
			return Step{Run: func(ctx context.Context) (string, error) { return "Opened", a.visit(ctx, to, true) }}, nil
		}
		if t == nil {
			t = &Tools{Page: NewPage(nil)} // nothing has been read, so no address is free for being a link on it
		}
		step, err := t.Open(c, r.Arg)
		if err != nil {
			return Step{}, err
		}
		step.Run = func(ctx context.Context) (string, error) {
			if leadsHome(ctx, u) {
				return "", ErrNotWeb
			}
			return "Opened", a.visit(ctx, Clean(to), false)
		}
		return step, nil
	}
	if t == nil {
		return Step{}, errNoPage
	}
	switch r.Tool {
	case "read":
		return t.Read(ctx, c)
	case "press":
		return t.Click(ctx, c, strings.TrimSpace(r.Arg))
	case "type":
		ref, text, ok := strings.Cut(strings.TrimSpace(r.Arg), " ")
		if !ok {
			return Step{}, errors.New("Give the field's ref, a space, then the words")
		}
		return t.Type(ctx, c, ref, text)
	case "back":
		return t.Back(), nil
	}
	return Step{}, errors.New("The browser can't do that")
}

func (a *Agent) do(ctx context.Context, r Request) Reply {
	fail := func(err error) Reply { return Reply{Error: err.Error()} }
	if r.Ticket != "" {
		a.mu.Lock()
		p, ok := a.waiting[r.Ticket]
		delete(a.waiting, r.Ticket) // a yes counts once
		a.mu.Unlock()
		if !ok || time.Now().After(p.until) {
			return fail(errors.New("That is no longer waiting. Ask again"))
		}
		said, err := p.step.Run(ctx)
		if err != nil {
			return fail(err)
		}
		return Reply{Said: said}
	}
	step, err := a.plan(ctx, r)
	if err != nil {
		return fail(err)
	}
	b := make([]byte, 12)
	rand.Read(b)
	ticket := hex.EncodeToString(b)
	a.mu.Lock()
	defer a.mu.Unlock()
	for k, p := range a.waiting {
		if time.Now().After(p.until) {
			delete(a.waiting, k)
		}
	}
	if len(a.waiting) >= tickets {
		return fail(errors.New("Other questions are waiting for your answer first"))
	}
	if a.waiting == nil {
		a.waiting = map[string]planned{}
	}
	a.waiting[ticket] = planned{step, time.Now().Add(ticketLife)}
	return Reply{Ask: step.Ask, Ticket: ticket}
}

// Handler answers calls that carry the key. No web page can reach it: it takes no request that names a page it came from.
func (a *Agent) Handler(key string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host, _, _ := net.SplitHostPort(r.Host)
		given := []byte(r.Header.Get("Authorization"))
		if r.Method != http.MethodPost || host != "127.0.0.1" || r.Header.Get("Origin") != "" || key == "" || subtle.ConstantTimeCompare(given, []byte("Bearer "+key)) != 1 {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		var q Request
		if json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&q) != nil {
			http.Error(w, "not understood", http.StatusBadRequest)
			return
		}
		ctx, stop := context.WithTimeout(r.Context(), time.Minute)
		defer stop()
		json.NewEncoder(w).Encode(a.do(ctx, q))
	})
}

// Serve listens on this computer and writes into file how to reach it. The returned function ends that.
func (a *Agent) Serve(file string) (func(), error) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	b := make([]byte, 24)
	rand.Read(b)
	at := Where{URL: "http://" + l.Addr().String(), Key: hex.EncodeToString(b)}
	if err := save(file, at); err != nil {
		l.Close()
		return nil, err
	}
	s := &http.Server{Handler: a.Handler(at.Key), ReadHeaderTimeout: 10 * time.Second}
	go s.Serve(l)
	return func() {
		s.Close()
		os.Remove(file)
	}, nil
}

// Send takes one request to the screen that wrote file.
func Send(ctx context.Context, file string, q Request) (Reply, error) {
	var at Where
	load(file, &at)
	if u, err := url.Parse(at.URL); err != nil || u.Scheme != "http" || u.Hostname() != "127.0.0.1" {
		return Reply{}, ErrNoScreen // the key goes nowhere but this computer
	}
	body, err := json.Marshal(q)
	if err != nil {
		return Reply{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, at.URL, bytes.NewReader(body))
	if err != nil {
		return Reply{}, err
	}
	req.Header.Set("Authorization", "Bearer "+at.Key)
	web := &http.Client{
		Transport:     &http.Transport{Proxy: nil, DisableKeepAlives: true},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	res, err := web.Do(req)
	if err != nil {
		return Reply{}, ErrNoScreen
	}
	defer res.Body.Close()
	var r Reply
	if res.StatusCode != http.StatusOK || json.NewDecoder(io.LimitReader(res.Body, 1<<22)).Decode(&r) != nil {
		return Reply{}, ErrNoScreen
	}
	return r, nil
}
