// Package chain does several things from one sentence, one after the other, and remembers the last few requests for a little while,
// so that "a bit louder" or "Siege instead" can be understood. Nothing here is ever written down.
package chain

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Step is one thing to do. Careful ones ask first, and are not done after something before them failed.
type Step struct {
	Action  string `json:"-"`
	Name    string `json:"-"`
	Words   string `json:"words"`
	Page    string `json:"page,omitempty"` // a page of Duskgrass to show when its turn comes
	State   string `json:"state"`          // waits, going, done, failed or left
	Why     string `json:"why,omitempty"`
	Careful bool   `json:"-"`
	AI      bool   `json:"-"` // chosen by the AI in the ask box, so that a no or a stop can be counted
	Whole   bool   `json:"-"` // of a saved job: nothing after a step that did not work is done
	Job     string `json:"-"` // names the list it belongs to, so that all of it can be taken back
}

type Run struct {
	ID   string `json:"id"`
	Over bool   `json:"over"`
	List []Step `json:"list"`
}

const Most = 5

var (
	ErrBusy = errors.New("Still doing the last thing you asked for")
	ErrNo   = errors.New("Not done, because you said no")
	errNone = errors.New("There is nothing to do")
	errMany = errors.New("That is more than 5 things at once")
)

// Runner does one list at a time. Do carries out one step, comes back when it is over, and may say it in better words; Changed hears of every change.
type Runner struct {
	Do      func(ctx context.Context, s Step) (string, error)
	Changed func(Run)
	mu      sync.Mutex
	stop    context.CancelFunc
	ai      bool // the list being done was chosen by an AI
	n       int
}

func (r *Runner) Start(list []Step) (string, error) {
	if len(list) == 0 {
		return "", errNone
	}
	if len(list) > Most {
		return "", errMany
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.stop != nil {
		return "", ErrBusy
	}
	ctx, stop := context.WithCancel(context.Background())
	r.n++
	r.stop, r.ai = stop, slices.ContainsFunc(list, func(s Step) bool { return s.AI })
	run := Run{ID: strconv.Itoa(r.n), List: slices.Clone(list)}
	for i := range run.List {
		run.List[i].State, run.List[i].Why = "waits", ""
	}
	go r.follow(ctx, run)
	return run.ID, nil
}

// Stop ends the list being done, and says whether that was one an AI chose.
func (r *Runner) Stop() (ai bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.stop != nil {
		r.stop()
		ai, r.ai = r.ai, false // a second press stops nothing more
	}
	return ai
}

func (r *Runner) follow(ctx context.Context, run Run) {
	tell := func() {
		if r.Changed != nil {
			c := run
			c.List = slices.Clone(run.List)
			r.Changed(c)
		}
	}
	failed := false
	for i := range run.List {
		s := &run.List[i]
		if ctx.Err() != nil {
			s.State, s.Why = "left", "Stopped"
			continue
		}
		if (s.Careful || s.Whole) && failed {
			s.State, s.Why = "left", "Left, because something before it did not work"
			continue
		}
		s.State = "going"
		tell()
		said, err := r.Do(ctx, *s)
		if err == nil && said != "" {
			s.Words = said
		}
		switch {
		case err == nil:
			s.State = "done"
		case ctx.Err() != nil:
			s.State, s.Why = "left", "Stopped"
		case errors.Is(err, ErrNo):
			s.State, s.Why, failed = "left", err.Error(), true
		default:
			s.State, s.Why, failed = "failed", err.Error(), true
		}
	}
	r.mu.Lock()
	r.stop() // frees the context
	r.stop = nil
	r.mu.Unlock()
	run.Over = true
	tell()
}

// Tidy leaves out what stands there twice in a row and puts a page last, because only one can be seen.
func Tidy(list []Step) []Step {
	var out, page []Step
	for _, s := range list {
		s.Name = strings.TrimSpace(s.Name)
		if s.Page != "" {
			page = []Step{s}
		} else if len(out) == 0 || out[len(out)-1].Action != s.Action || !strings.EqualFold(out[len(out)-1].Name, s.Name) {
			out = append(out, s)
		}
	}
	return append(out, page...)
}

// Turn is one request and what was made of it.
type Turn struct {
	Asked, Said string
	at          time.Time
}

const (
	keptTurns = 4
	keptFor   = 10 * time.Minute
	longest   = 600 // of one side of a turn, so that the rules still fit beside them
)

// Talk is what was just said. It lives in memory only.
type Talk struct {
	mu   sync.Mutex
	list []Turn
}

func (t *Talk) Add(asked, said string, now time.Time) {
	if len(asked) > longest || len(said) > longest {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	t.list = append(t.list, Turn{asked, said, now})
	if n := len(t.list) - keptTurns; n > 0 {
		t.list = slices.Clone(t.list[n:])
	}
}

// Before gives what was said lately, oldest first. After a longer pause a new talk begins.
func (t *Talk) Before(now time.Time) []Turn {
	t.mu.Lock()
	defer t.mu.Unlock()
	if n := len(t.list); n > 0 && now.Sub(t.list[n-1].at) > keptFor {
		t.list = nil
	}
	return slices.Clone(t.list)
}

func (t *Talk) Forget() {
	t.mu.Lock()
	t.list = nil
	t.mu.Unlock()
}
