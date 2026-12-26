package learn

import (
	"errors"
	"slices"
	"sync"
	"time"
)

/* Last is what the request just before this one did, in memory only. It can be given a name only once it has worked:
   every step of a list is done, and what asks first has had its yes. */

var (
	ErrNothing = errors.New("There is nothing just done to save. Ask for it first, then name it")
	ErrGoing   = errors.New("That is still going. Name it once it has finished")
)

const lastFor = 10 * time.Minute

type Last struct {
	mu    sync.Mutex
	keys  []Key // done
	at    time.Time
	id    string // of the list of steps that is going
	going []Key
	asked *Key // waits for its yes
}

func (l *Last) clear() { l.keys, l.id, l.going, l.asked = nil, "", nil, nil }

func (l *Last) Forget() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.clear()
}

// Done notes what has been done.
func (l *Last) Done(keys []Key, now time.Time) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.clear()
	l.keys, l.at = slices.Clone(keys), now
}

// Going notes a list of steps that has started. It counts once Ended says it all worked.
func (l *Last) Going(id string, keys []Key) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.clear()
	l.id, l.going = id, slices.Clone(keys)
}

func (l *Last) Ended(id string, clean bool, now time.Time) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if id == "" || id != l.id {
		return
	}
	keys := l.going
	l.clear()
	if clean {
		l.keys, l.at = keys, now
	}
}

// Asked notes one thing that has only put its question so far.
func (l *Last) Asked(k Key) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.clear()
	l.asked = &k
}

// Yes hears that a question's work was done. It counts if it is the one noted by Asked.
func (l *Last) Yes(k Key, now time.Time) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.asked == nil || *l.asked != k {
		return
	}
	l.clear()
	l.keys, l.at = []Key{k}, now
}

// Take gives what can be named now.
func (l *Last) Take(now time.Time) ([]Key, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	switch {
	case l.id != "" || l.asked != nil:
		return nil, ErrGoing
	case len(l.keys) == 0 || now.Sub(l.at) > lastFor:
		return nil, ErrNothing
	}
	return slices.Clone(l.keys), nil
}
