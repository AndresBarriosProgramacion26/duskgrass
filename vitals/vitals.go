// Package vitals keeps how long things took and what went wrong, by day, in a file on the PC. It holds counts and names
// from Duskgrass's own code only, so nothing about the person can end up in it: no titles, paths, words or messages.
package vitals

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sync"
	"time"

	"field/eta"
)

const (
	Days  = 14  // how long a day is kept
	Names = 200 // the most names one day takes
	Slow  = 500 // from this many milliseconds on, a time counts as slow
	Last  = 20  // the runs of one kind of work that are kept, for saying how long the next one has
)

// Seen is one thing on one day: how often, and for times their sum, the longest and how many were slow.
type Seen struct {
	N     int   `json:"n"`
	Total int64 `json:"totalMs,omitempty"`
	Max   int64 `json:"maxMs,omitempty"`
	Slow  int   `json:"slow,omitempty"`
}

// Day is what was seen on one day.
type Day struct {
	Times  map[string]Seen `json:"times,omitempty"`
	Errors map[string]Seen `json:"errors,omitempty"`
}

type file struct {
	Days map[string]*Day `json:"days"`
	// Runs is the last few finished pieces of each kind of work. It is kept by number, not by day, so that something done
	// once a month still has a past. It never goes into a usage summary.
	Runs map[string][]eta.Run `json:"runs,omitempty"`
}

var (
	mu      sync.Mutex
	waiting = empty() // not yet written
	name    = regexp.MustCompile(`^[a-z0-9][a-z0-9.:_-]{0,59}$`)
)

func day(f *file, on string) *Day {
	d := f.Days[on]
	if d == nil {
		d = &Day{Times: map[string]Seen{}, Errors: map[string]Seen{}}
		f.Days[on] = d
	}
	if d.Times == nil {
		d.Times = map[string]Seen{}
	}
	if d.Errors == nil {
		d.Errors = map[string]Seen{}
	}
	return d
}

func add(m map[string]Seen, k string, x Seen) {
	s, had := m[k]
	if !had && len(m) >= Names {
		return
	}
	s.N, s.Total, s.Max, s.Slow = s.N+x.N, s.Total+x.Total, max(s.Max, x.Max), s.Slow+x.Slow
	m[k] = s
}

func empty() file { return file{Days: map[string]*Day{}, Runs: map[string][]eta.Run{}} }

func addRuns(f *file, kind string, l []eta.Run) {
	if _, had := f.Runs[kind]; !had && len(f.Runs) >= Names {
		return
	}
	all := append(f.Runs[kind], l...)
	f.Runs[kind] = all[max(0, len(all)-Last):]
}

// Ran notes one finished piece of work of a kind. The kind is a plain code name, never a title.
func Ran(kind string, r eta.Run) {
	if !name.MatchString(kind) || !(r.Secs > 0) || r.Units < 0 {
		return
	}
	mu.Lock()
	defer mu.Unlock()
	addRuns(&waiting, kind, []eta.Run{r})
}

// Runs gives the finished pieces of a kind of work, oldest first.
func Runs(path, kind string) []eta.Run {
	mu.Lock()
	defer mu.Unlock()
	f := read(path)
	addRuns(&f, kind, waiting.Runs[kind])
	return f.Runs[kind]
}

// Took notes how long something took. A name that is not a plain code name is left out.
func Took(what string, d time.Duration) {
	if !name.MatchString(what) || d < 0 {
		return
	}
	ms := d.Milliseconds()
	x := Seen{N: 1, Total: ms, Max: ms}
	if ms >= Slow {
		x.Slow = 1
	}
	mu.Lock()
	defer mu.Unlock()
	add(day(&waiting, time.Now().Format(time.DateOnly)).Times, what, x)
}

// Failed counts that something went wrong. Only where it happened is kept, never the message.
func Failed(where string) {
	if !name.MatchString(where) {
		return
	}
	mu.Lock()
	defer mu.Unlock()
	add(day(&waiting, time.Now().Format(time.DateOnly)).Errors, where, Seen{N: 1})
}

func read(path string) file {
	f := empty()
	if b, err := os.ReadFile(path); err == nil && json.Unmarshal(b, &f) != nil || f.Days == nil {
		f = empty() // a damaged one starts again
	}
	if f.Runs == nil {
		f.Runs = map[string][]eta.Run{}
	}
	return f
}

// Save adds what is waiting to the file and drops days that are too old. With keep false, what is waiting is dropped.
func Save(path string, keep bool) error {
	mu.Lock()
	defer mu.Unlock()
	new := waiting
	waiting = empty()
	if !keep || len(new.Days) == 0 && len(new.Runs) == 0 {
		return nil
	}
	f := read(path)
	for k, l := range new.Runs {
		addRuns(&f, k, l)
	}
	for on, d := range new.Days {
		to := day(&f, on)
		for k, x := range d.Times {
			add(to.Times, k, x)
		}
		for k, x := range d.Errors {
			add(to.Errors, k, x)
		}
	}
	var days []string
	for on := range f.Days {
		days = append(days, on)
	}
	slices.Sort(days)
	for _, on := range days[:max(0, len(days)-Days)] {
		delete(f.Days, on)
	}
	b, err := json.MarshalIndent(f, "", " ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	if err := os.WriteFile(path+".new", b, 0o600); err != nil {
		return err
	}
	return os.Rename(path+".new", path)
}

// Clear removes the file and what is waiting.
func Clear(path string) error {
	mu.Lock()
	defer mu.Unlock()
	waiting = empty()
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// Read gives the days kept in the file, and what is waiting to be written, by date.
func Read(path string) map[string]*Day {
	mu.Lock()
	defer mu.Unlock()
	f := read(path)
	for on, d := range waiting.Days {
		to := day(&f, on)
		for k, x := range d.Times {
			add(to.Times, k, x)
		}
		for k, x := range d.Errors {
			add(to.Errors, k, x)
		}
	}
	return f.Days
}
