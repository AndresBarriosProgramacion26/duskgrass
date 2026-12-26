// Package queue holds work that may have to wait: for a game to end, or for a connection the person picked before
// something large comes down. It starts things by itself when they may, one at a time, and keeps the list in a file so
// that it lasts over a restart. It finds nothing and downloads nothing itself; each kind of item brings its runner.
// Nothing runs when the list is empty.
package queue

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"slices"
	"sync"
	"time"
)

// Large is the size from which an item waits for a connection the person picked. An unknown size counts as large.
const Large = 300 << 20

// Item is one thing to do later or now. The person has said yes to it before it is added.
type Item struct {
	Kind     string          `json:"kind"`  // which runner does it
	Key      string          `json:"key"`   // what it is, with its version; the same one is not added twice
	Title    string          `json:"title"` // as the strip shows it
	Args     json.RawMessage `json:"args,omitempty"`
	Size     int64           `json:"size"`     // bytes to come down, 0 when not known
	Pausable bool            `json:"pausable"` // it can be stopped and carried on, as a plain download can; an installer can't
}

// State is an item and how it stands.
type State struct {
	Item
	Running     bool   `json:"running"`
	Why         string `json:"why,omitempty"` // why it waits
	Done, Total int64
	Now         bool `json:"now,omitempty"`     // the person said not to wait for a connection
	Started     bool `json:"started,omitempty"` // it was running when the list was saved
}

// Network is the connection in use.
type Network struct {
	Name    string // "" when there is none
	Metered bool   // Windows counts its data, as with a phone's hotspot
}

// Runner does one kind of item. A pausable one must stop when ctx ends and carry on when run again.
type Runner func(ctx context.Context, args json.RawMessage, progress func(done, total int64)) (note string, err error)

type Queue struct {
	File    string
	Playing func() bool
	Network func() Network
	Changed func([]State)                         // after every change, never while the queue is locked
	Ended   func(it Item, note string, err error) // an item finished or failed
	Waits   func(it Item) string                  // another reason for one to wait, or ""; may be nil. "Now" passes it
	Every   time.Duration                         // how often a waiting item is looked at again

	mu      sync.Mutex
	tell    sync.Mutex
	runners map[string]Runner
	list    []*State
	picked  []string // networks large items may use; with none picked, any that Windows does not count
	stop    map[*State]context.CancelFunc
	wake    chan struct{}
	looping bool
	loaded  bool
}

type saved struct {
	Items  []*State `json:"items"`
	Picked []string `json:"picked,omitempty"`
}

func id(kind, key string) func(*State) bool {
	return func(s *State) bool { return s.Kind == kind && s.Key == key }
}

// Register says who does a kind. Do this for every kind before Start.
func (q *Queue) Register(kind string, run Runner) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.runners == nil {
		q.runners = map[string]Runner{}
	}
	q.runners[kind] = run
}

func (q *Queue) load() { // locked
	if q.loaded {
		return
	}
	q.loaded = true
	var s saved
	b, err := os.ReadFile(q.File)
	if err != nil || json.Unmarshal(b, &s) != nil {
		return
	}
	q.picked = s.Picked
	for _, it := range s.Items {
		it.Running, it.Done, it.Total, it.Why = false, 0, 0, ""
		q.list = append(q.list, it)
	}
}

func (q *Queue) save() { // locked
	b, _ := json.Marshal(saved{q.list, q.picked})
	if os.WriteFile(q.File+".new", b, 0o600) == nil {
		os.Rename(q.File+".new", q.File)
	}
}

// Start carries on with what was left from before. An installer that was cut off is not run again by itself.
func (q *Queue) Start() {
	q.mu.Lock()
	q.load()
	var cut []Item
	q.list = slices.DeleteFunc(q.list, func(s *State) bool {
		if s.Started && !s.Pausable {
			cut = append(cut, s.Item)
			return true
		}
		s.Started = false
		return false
	})
	q.save()
	q.kick()
	q.mu.Unlock()
	for _, it := range cut {
		if q.Ended != nil {
			q.Ended(it, "", errors.New(it.Title+" was cut off when the PC or Duskgrass stopped. Ask for it again"))
		}
	}
	q.changed()
}

// Add puts an item at the end. One with the kind and key of an item that is there already does nothing.
func (q *Queue) Add(it Item) error {
	q.mu.Lock()
	q.load()
	if it.Kind == "" || it.Key == "" || q.runners[it.Kind] == nil {
		q.mu.Unlock()
		return errors.New("Duskgrass does not know how to do that")
	}
	if !slices.ContainsFunc(q.list, id(it.Kind, it.Key)) {
		q.list = append(q.list, &State{Item: it})
		q.save()
		q.kick()
	}
	q.mu.Unlock()
	q.changed()
	return nil
}

// List is everything waiting or running, in order.
func (q *Queue) List() []State {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.load()
	out := make([]State, len(q.list))
	for i, s := range q.list {
		out[i] = *s
	}
	return out
}

// Get finds one item that is waiting or running.
func (q *Queue) Get(kind, key string) (State, bool) {
	for _, s := range q.List() {
		if s.Kind == kind && s.Key == key {
			return s, true
		}
	}
	return State{}, false
}

// Remove takes an item out. One that is running is stopped if it can be; an installer is left to finish, and false says so.
func (q *Queue) Remove(kind, key string) bool {
	q.mu.Lock()
	i := slices.IndexFunc(q.list, id(kind, key))
	if i < 0 {
		q.mu.Unlock()
		return true
	}
	s := q.list[i]
	if s.Running && !s.Pausable {
		q.mu.Unlock()
		return false
	}
	if stop := q.stop[s]; stop != nil {
		stop()
	}
	q.list = slices.Delete(q.list, i, i+1)
	q.save()
	q.kick()
	q.mu.Unlock()
	q.changed()
	return true
}

// Now lets one item run on whatever connection there is.
func (q *Queue) Now(kind, key string) {
	q.mu.Lock()
	if i := slices.IndexFunc(q.list, id(kind, key)); i >= 0 {
		q.list[i].Now = true
		q.save()
		q.kick()
	}
	q.mu.Unlock()
}

// Pick sets the networks large items may use, by name. None means any connection Windows does not count.
func (q *Queue) Pick(names []string) {
	q.mu.Lock()
	q.load()
	q.picked = slices.Clone(names)
	q.save()
	q.kick()
	q.mu.Unlock()
}

func (q *Queue) Picked() []string {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.load()
	return slices.Clone(q.picked)
}

// Held says why something of this size may not run now, or "". Downloads that don't go through the queue can ask too.
func (q *Queue) Held(size int64) string {
	return q.held(size, false, q.Picked())
}

func (q *Queue) held(size int64, now bool, picked []string) string {
	if q.Playing != nil && q.Playing() {
		return "Waiting until the game closes"
	}
	if now || q.Network == nil || size > 0 && size < Large {
		return ""
	}
	n := q.Network()
	switch {
	case n.Name == "":
		return "Waiting for a connection"
	case len(picked) > 0 && !slices.Contains(picked, n.Name):
		return "Waiting for your connection"
	case len(picked) == 0 && n.Metered:
		return "Waiting for your connection"
	}
	return ""
}

func (q *Queue) changed() {
	if q.Changed == nil {
		return
	}
	q.tell.Lock() // in order, so that the page never ends on an older list
	defer q.tell.Unlock()
	q.Changed(q.List())
}

// kick wakes the one goroutine that looks after the list, or starts it. Locked.
func (q *Queue) kick() {
	if q.wake == nil {
		q.wake = make(chan struct{}, 1)
	}
	select {
	case q.wake <- struct{}{}:
	default:
	}
	if !q.looping && len(q.list) > 0 {
		q.looping = true
		go q.loop()
	}
}

func (q *Queue) loop() {
	every := q.Every
	if every == 0 {
		every = 15 * time.Second
	}
	tick := time.NewTicker(every)
	defer tick.Stop()
	for {
		if q.step() {
			return
		}
		select {
		case <-tick.C:
		case <-q.wake:
		}
	}
}

// step holds or starts items as the gates say. It reports true when there is nothing left to look after.
func (q *Queue) step() (done bool) {
	// the gates ask Windows, so they are not asked with the list locked
	items := q.List()
	picked := q.Picked()
	why := make([]string, len(items))
	for i, s := range items {
		why[i] = q.held(s.Size, s.Now, picked)
		if why[i] == "" && !s.Now && q.Waits != nil {
			why[i] = q.Waits(s.Item)
		}
		if s.Running && !s.Pausable {
			why[i] = ""
		}
	}
	changed := false
	q.mu.Lock()
	running := slices.ContainsFunc(q.list, func(s *State) bool { return s.Running })
	for i, was := range items {
		k := slices.IndexFunc(q.list, id(was.Kind, was.Key))
		if k < 0 {
			continue
		}
		s := q.list[k]
		switch {
		case s.Running && why[i] != "" && s.Pausable:
			if stop := q.stop[s]; stop != nil {
				s.Why = why[i] // the runner's end is read as a pause when there is a reason
				stop()
			}
		case s.Running:
		case why[i] != s.Why:
			s.Why, changed = why[i], true
			fallthrough
		default:
			if s.Why == "" && !running && q.runners[s.Kind] != nil {
				running, changed = true, true
				q.begin(s)
			}
		}
	}
	if changed {
		q.save()
	}
	done = len(q.list) == 0
	if done {
		q.looping = false
	}
	q.mu.Unlock()
	if changed {
		q.changed()
	}
	return done
}

func (q *Queue) begin(s *State) { // locked
	ctx, stop := context.WithCancel(context.Background())
	if q.stop == nil {
		q.stop = map[*State]context.CancelFunc{}
	}
	q.stop[s] = stop
	s.Running, s.Started = true, true
	run, args := q.runners[s.Kind], s.Args
	go func() {
		defer stop()
		last := time.Time{}
		note, err := run(ctx, args, func(done, total int64) {
			q.mu.Lock()
			s.Done, s.Total = done, total
			tell := time.Since(last) > 300*time.Millisecond
			if tell {
				last = time.Now()
			}
			q.mu.Unlock()
			if tell {
				q.changed()
			}
		})
		q.mu.Lock()
		delete(q.stop, s)
		i := slices.Index(q.list, s)
		paused := i >= 0 && ctx.Err() != nil && s.Why != "" && err != nil
		if paused {
			s.Running, s.Started = false, false
		} else if i >= 0 {
			q.list = slices.Delete(q.list, i, i+1)
		}
		q.save()
		it := s.Item
		q.kick()
		q.mu.Unlock()
		if i >= 0 && !paused && q.Ended != nil {
			q.Ended(it, note, err)
		}
		q.changed()
	}()
}
