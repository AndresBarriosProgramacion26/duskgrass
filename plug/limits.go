package plug

import (
	"context"
	"errors"
	"maps"
	"slices"
	"time"
)

/* The limits on an AI that was let in. They are here, where its calls arrive, so that no AI has to be trusted to keep them:
   the yes that let it in runs out, the person can stop it at once, it has one question open at a time, a no is not asked
   again straight away, a loop is cut off, and every call is written down. */

const (
	stays       = time.Hour   // how long the yes that let an AI in lasts
	window      = time.Minute // what calls are counted over
	mostSame    = 5           // the same call in a window, for what changes something or asks
	mostCalls   = 60          // calls of one AI in a window
	onceOnly    = "The owner's yes was for this one time. It is not permission to do it again or to do anything else."
	howToBehave = "A yes from the owner covers exactly the one thing that was asked, once. It is not permission for anything more. " +
		"If the owner says no or stops you, do not try another way to the same end. Repeating a call over and over is refused."
)

var (
	errStopped = errors.New("The owner stopped this AI. Nothing was done")
	errLoop    = errors.New("This was asked for too many times in a row, so it was not done. Stop and tell the owner")
	errOne     = errors.New("A question of yours is still waiting for the owner. Wait for the answer")
	errSaidNo  = errors.New("The owner said no to this a moment ago, so they are not asked again. Nothing was done")
)

// Session is one AI that is let in.
type Session struct {
	Name  string
	Until time.Time
}

type limits struct {
	until   time.Time // the yes lasts to then
	stopped bool
	asked   bool // one of its questions waits
	calls   []made
	again   time.Time            // put out: it may ask to be let in again from then
	noes    int                  // in a row, to anything it wanted to do
	refused map[string]time.Time // a call that got no yes is not asked about again before then
	n       int
	running map[int]context.CancelFunc
	noted   int // lines written about it since then
	since   time.Time
}

type made struct {
	key string
	at  time.Time
}

func (h *Hub) now() time.Time {
	if h.Clock != nil {
		return h.Clock()
	}
	return time.Now()
}

func (h *Hub) log(who, what, how string) {
	if h.Log != nil {
		h.Log(who, what, how)
	}
}

// note writes how a call went. Only so many a window: an AI that calls on and on must not push older lines off the list.
func (h *Hub) note(a *ai, what, how string) {
	h.mu.Lock()
	if now := h.now(); now.Sub(a.since) >= window {
		a.since, a.noted = now, 0
	}
	a.noted++
	n := a.noted
	h.mu.Unlock()
	switch {
	case n <= mostCalls:
		h.log(a.name, what, how)
	case n == mostCalls+1:
		h.log(a.name, "", "more calls, not listed")
	}
}

// Sessions are the AIs that are let in now, by name.
func (h *Hub) Sessions() (l []Session) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, name := range slices.Sorted(maps.Keys(h.ais)) {
		if a := h.ais[name]; !a.stopped && h.now().Before(a.until) {
			l = append(l, Session{name, a.until})
		}
	}
	return l
}

// Stop ends what the AI of that name is doing, closes its questions and refuses it until Duskgrass is started again.
func (h *Hub) Stop(name string) bool {
	h.mu.Lock()
	a := h.ais[name]
	if a == nil {
		h.mu.Unlock()
		return false
	}
	a.stopped, a.until = true, time.Time{}
	for _, end := range a.running {
		end()
	}
	h.mu.Unlock()
	h.log(name, "", "stopped by you")
	return true
}

// begin counts a call and gives it a context that Stop ends.
func (h *Hub) begin(ctx context.Context, a *ai, key string, reads bool) (context.Context, func(), error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if a.stopped {
		return ctx, nil, errStopped
	}
	now := h.now()
	a.calls = slices.DeleteFunc(a.calls, func(m made) bool { return now.Sub(m.at) >= window })
	same := 0
	for _, m := range a.calls {
		if m.key == key {
			same++
		}
	}
	if len(a.calls) >= mostCalls || !reads && same >= mostSame {
		return ctx, nil, errLoop
	}
	a.calls = append(a.calls, made{key, now})
	ctx, end := context.WithCancel(ctx)
	a.n++
	n := a.n
	if a.running == nil {
		a.running = map[int]context.CancelFunc{}
	}
	a.running[n] = end
	return ctx, func() {
		h.mu.Lock()
		delete(a.running, n)
		h.mu.Unlock()
		end()
	}, nil
}

func (h *Hub) stoppedNow(a *ai) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return a.stopped
}

// hold takes the one place for a question of this AI.
func (h *Hub) hold(a *ai) (done func(), err error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if a.asked {
		return nil, errOne
	}
	a.asked = true
	return func() {
		h.mu.Lock()
		defer h.mu.Unlock()
		a.asked = false
	}, nil
}
