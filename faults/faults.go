// Package faults keeps the one list of what isn't working: since when, and which the person has set aside for later.
//
// It only keeps the list. Finding out what is broken is the caller's work.
package faults

import (
	"maps"
	"slices"
	"time"
)

// Fault is one thing that isn't working.
type Fault struct {
	ID       string `json:"id"` // stays the same for as long as it is the same fault
	Title    string `json:"title"`
	Still    string `json:"still,omitempty"`    // what still works
	Fix      string `json:"fix,omitempty"`      // the button that leads to the fix
	Area     string `json:"area,omitempty"`     // the page it leads to
	Security bool   `json:"security,omitempty"` // it can't be set aside
	Since    int64  `json:"since"`              // milliseconds since 1970
	Later    bool   `json:"later,omitempty"`    // set aside: listed, and no longer pointed out
}

// Kept is what lasts over a restart. A fault that is gone is forgotten, so that it is news when it comes back.
type Kept struct {
	Since map[string]int64 `json:"since,omitempty"`
	Later map[string]bool  `json:"later,omitempty"`
}

// List takes everything found broken now and gives it in order: protection first, then the newest, then what was set aside.
// It reports whether what has to be kept changed.
func (k *Kept) List(found []Fault, at time.Time) (l []Fault, changed bool) {
	since, later := map[string]int64{}, map[string]bool{}
	for _, f := range found {
		if _, twice := since[f.ID]; twice {
			continue
		}
		f.Since = k.Since[f.ID]
		if f.Since == 0 {
			f.Since = at.UnixMilli()
		}
		f.Later = !f.Security && k.Later[f.ID]
		since[f.ID] = f.Since
		if f.Later {
			later[f.ID] = true
		}
		l = append(l, f)
	}
	changed = !maps.Equal(since, k.Since) || !maps.Equal(later, k.Later)
	k.Since, k.Later = since, later
	rank := func(f Fault) int {
		switch {
		case f.Security:
			return 0
		case f.Later:
			return 2
		}
		return 1
	}
	slices.SortStableFunc(l, func(a, b Fault) int {
		if d := rank(a) - rank(b); d != 0 {
			return d
		}
		return int(min(1, max(-1, b.Since-a.Since)))
	})
	return l, changed
}

// Set puts one aside for later, or takes it up again.
func (k *Kept) Set(id string, later bool) {
	if k.Later == nil {
		k.Later = map[string]bool{}
	}
	if later {
		k.Later[id] = true
	} else {
		delete(k.Later, id)
	}
}
