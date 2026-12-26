package inbox

import (
	"slices"
	"time"
)

// Keep is how long a cleared notification can be seen again, and Most how many are kept at all.
const (
	Keep = 7 * 24 * time.Hour
	Most = 500
)

// Gone is a notification that has left Windows' list.
type Gone struct {
	Key     string `json:"key"`
	App     string `json:"app"`
	Title   string `json:"title"`
	Text    string `json:"text"`
	Time    int64  `json:"time"`    // when it came
	Cleared int64  `json:"cleared"` // when it was first seen to be gone
}

// History is what was cleared lately, for seeing it again. It holds nothing until the person turns it on.
type History struct {
	On    bool              `json:"on"`
	Off   map[string]string `json:"off,omitempty"` // senders whose notifications are not kept: identity, then name
	Lines []Gone            `json:"lines,omitempty"`
}

// See adds what was in the list before and is no longer in it, and says whether anything changed. Both lists must be whole.
func (h *History) See(before, now []Entry, at time.Time) (changed bool) {
	changed = h.Prune(at)
	if !h.On {
		return changed
	}
	type one struct {
		id   uint32
		time int64
	}
	still := map[one]bool{}
	for _, e := range now {
		still[one{e.ID, e.Time}] = true
	}
	for _, e := range before {
		key := e.Key
		if key == "" {
			key = e.App
		}
		if _, off := h.Off[key]; off || still[one{e.ID, e.Time}] {
			continue
		}
		h.Lines = append(h.Lines, Gone{Key: key, App: e.App, Title: e.Title, Text: e.Text, Time: e.Time, Cleared: at.UnixMilli()})
		changed = true
	}
	if n := len(h.Lines) - Most; n > 0 {
		h.Lines = h.Lines[n:]
	}
	return changed
}

// Prune drops what was cleared longer ago than Keep, and says whether anything was.
func (h *History) Prune(at time.Time) bool {
	n := len(h.Lines)
	h.Lines = slices.DeleteFunc(h.Lines, func(g Gone) bool { return g.Cleared <= at.Add(-Keep).UnixMilli() })
	return len(h.Lines) != n
}
