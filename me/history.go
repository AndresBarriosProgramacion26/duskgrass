package me

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// Window is what is kept of an open window: its title and program, nothing from inside it.
type Window struct {
	Title string `json:"title"`
	App   string `json:"app"`
}
type visit struct {
	At      time.Time `json:"at"`    // last time the card was opened
	Since   time.Time `json:"since"` // the visit before that
	Left    time.Time `json:"left"`  // when the windows were last written down
	Windows []Window  `json:"windows"`
}

// History is when each area was last opened and what was on the screen then, kept for a week.
type History struct {
	path   string
	Now    string           `json:"now"` // the area the person is in
	Visits map[string]visit `json:"visits"`
}

const kept = 7 * 24 * time.Hour

func ReadHistory(dir string, now time.Time) *History {
	h := &History{path: filepath.Join(dir, "history.json")}
	if b, err := os.ReadFile(h.path); err != nil || json.Unmarshal(b, h) != nil {
		h.Now, h.Visits = "", nil
	}
	if h.Visits == nil {
		h.Visits = map[string]visit{}
	}
	for k, v := range h.Visits { // the times stay, the titles go
		if now.Sub(v.Left) > kept {
			v.Windows = nil
			h.Visits[k] = v
		}
	}
	return h
}

// Enter notes that an area's card was opened, and gives the time of the visit before it. Opening it again within half an hour is the same visit.
func (h *History) Enter(id string, now time.Time) time.Time {
	v := h.Visits[id]
	if now.Sub(v.At) > 30*time.Minute {
		v.Since = v.At
	}
	v.At = now
	h.Visits[id], h.Now = v, id
	if v.Since.IsZero() || now.Sub(v.Since) > 30*24*time.Hour {
		return now.Add(-3 * 24 * time.Hour) // the first visit shows the last days
	}
	return v.Since
}

// Keep writes down what is open in the area the person is in. It says whether anything changed.
func (h *History) Keep(l []Window, now time.Time) bool {
	v, ok := h.Visits[h.Now]
	if !ok || now.Sub(v.At) > 12*time.Hour { // by then the person is doing something else
		return false
	}
	l = slices.DeleteFunc(slices.Clone(l), func(w Window) bool { return w.Title == "Private window" || strings.TrimSpace(w.Title) == "" })
	if len(l) > 12 {
		l = l[:12]
	}
	if len(l) == 0 || slices.Equal(l, v.Windows) {
		return false
	}
	v.Windows, v.Left = l, now
	h.Visits[h.Now] = v
	return true
}

func (h *History) Windows(id string) []Window { return h.Visits[id].Windows }

func (h *History) Save() error {
	b, err := json.Marshal(h)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(h.path), 0o700); err != nil {
		return err
	}
	if err := os.WriteFile(h.path+".new", b, 0o600); err != nil {
		return err
	}
	return os.Rename(h.path+".new", h.path)
}
