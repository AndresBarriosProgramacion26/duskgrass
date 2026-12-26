// Package rules is "when this, do that": the person says it once in plain words, and Duskgrass does it from then on.
// The idea is the Frappe framework's automation flows (a trigger, steps and a record of each run); the code is our own.
// A rule holds only steps that never ask a question (the caller decides which those are), so it can never send, buy,
// delete, install or change security. Only the person makes one.
package rules

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Step is one thing Duskgrass can do.
type Step struct {
	Action string `json:"action"`
	Name   string `json:"name"`
}

// Rule is what was asked for. When is "time", "start" or "mode".
type Rule struct {
	ID    int            `json:"id"`
	Said  string         `json:"said"` // as the person typed it
	When  string         `json:"when"`
	Days  []time.Weekday `json:"days,omitempty"`
	Hour  int            `json:"hour,omitempty"`
	Min   int            `json:"min,omitempty"`
	Mode  string         `json:"mode,omitempty"`
	Steps []Step         `json:"steps"`
	Made  time.Time      `json:"made"`
	Ran   time.Time      `json:"ran,omitzero"`
	How   string         `json:"how,omitempty"` // how the last run went
}

const (
	most      = 30
	mostSteps = 5
	apart     = 10 * time.Minute // one rule runs no more often than this, so two can't chase each other
	late      = time.Hour        // a time that was missed, by a game or a sleeping PC, is still done this long after
)

var (
	head  = regexp.MustCompile(`(?i)^(?:every\s+(.+?)|daily)\s+at\s+(\d{1,2})(?:[:.](\d\d))?\s*(am|pm)?\s*(?:,\s*|\s+then\s+|\s+)(.+)$`)
	start = regexp.MustCompile(`(?i)^(?:at (?:start|startup|sign[- ]in)|when (?:duskgrass|the pc) starts)\s*(?:,\s*|\s+then\s+|\s+)(.+)$`)
	mode  = regexp.MustCompile(`(?i)^when (?:the )?(.+?) mode (?:starts|is on|comes on)\s*(?:,\s*|\s+then\s+|\s+)(.+)$`)
	also  = regexp.MustCompile(`(?i)\s*(?:,\s*(?:and\s+|then\s+)?|\s+and then\s+|\s+then\s+|\s+and\s+)`)
)

var dayNames = map[string]time.Weekday{"sunday": 0, "monday": 1, "tuesday": 2, "wednesday": 3, "thursday": 4, "friday": 5, "saturday": 6}

func days(s string) ([]time.Weekday, bool) {
	var out []time.Weekday
	for _, w := range strings.Fields(strings.NewReplacer(",", " ", " and ", " ").Replace(strings.ToLower(s))) {
		switch d, ok := dayNames[strings.TrimSuffix(w, "s")]; {
		case w == "day":
			out = append(out, 0, 1, 2, 3, 4, 5, 6)
		case w == "weekday" || w == "weekdays":
			out = append(out, 1, 2, 3, 4, 5)
		case w == "weekend" || w == "weekends":
			out = append(out, 6, 0)
		case ok:
			out = append(out, d)
		default:
			return nil, false
		}
	}
	slices.Sort(out)
	return slices.Compact(out), len(out) > 0
}

// Parse reads a rule. ours is false when the words are not a rule at all. step reads one thing to do, and says no to
// anything it does not know or that would ask a question first.
func Parse(said string, step func(string) (Step, bool)) (r Rule, ours bool, err error) {
	said = strings.TrimRight(strings.Join(strings.Fields(said), " "), ".!")
	if len(said) > 400 {
		return r, false, nil
	}
	r.Said = said
	rest := ""
	if m := head.FindStringSubmatch(said); m != nil {
		r.When = "time"
		ok := true
		if m[1] == "" {
			m[1] = "day"
		}
		if r.Days, ok = days(m[1]); !ok {
			return r, false, nil
		}
		r.Hour, _ = strconv.Atoi(m[2])
		r.Min, _ = strconv.Atoi(m[3])
		switch ap := strings.ToLower(m[4]); {
		case ap != "" && (r.Hour < 1 || r.Hour > 12):
			return r, true, errors.New("That is not a time")
		case ap == "pm":
			r.Hour = r.Hour%12 + 12
		case ap == "am":
			r.Hour %= 12
		}
		if r.Hour > 23 || r.Min > 59 {
			return r, true, errors.New("That is not a time")
		}
		rest = m[5]
	} else if m := start.FindStringSubmatch(said); m != nil {
		r.When, rest = "start", m[1]
	} else if m := mode.FindStringSubmatch(said); m != nil {
		r.When, r.Mode, rest = "mode", m[1], m[2]
	} else {
		return r, false, nil
	}
	// a reminder is not a rule: it has its own words and its own list
	if strings.HasPrefix(strings.ToLower(rest), "remind ") {
		return r, false, nil
	}
	for _, words := range also.Split(rest, -1) {
		s, ok := step(words)
		if !ok {
			return r, true, errors.New("A rule can open, switch and set things. It can't do “" + words + "”")
		}
		r.Steps = append(r.Steps, s)
	}
	if len(r.Steps) > mostSteps {
		return r, true, errors.New("A rule takes five steps at most")
	}
	return r, true, nil
}

// When says the trigger in words.
func (r Rule) Trigger() string {
	switch r.When {
	case "start":
		return "When Duskgrass starts"
	case "mode":
		return "When " + r.Mode + " mode starts"
	}
	d := "Every day"
	switch {
	case slices.Equal(r.Days, []time.Weekday{1, 2, 3, 4, 5}):
		d = "Every weekday"
	case slices.Equal(r.Days, []time.Weekday{0, 6}):
		d = "Every weekend"
	case len(r.Days) < 7:
		l := []string{}
		for _, x := range r.Days {
			l = append(l, x.String())
		}
		d = "Every " + strings.Join(l, ", ")
	}
	return d + " at " + time.Date(2000, 1, 1, r.Hour, r.Min, 0, 0, time.UTC).Format("15:04")
}

// Now is what has just happened.
type Now struct {
	At      time.Time
	Started bool   // Duskgrass has just started
	Mode    string // the mode that has just come on, or nothing
}

// Due says whether r should run now.
func (r Rule) Due(n Now) bool {
	if !r.Ran.IsZero() && n.At.Sub(r.Ran) < apart && n.At.After(r.Ran.Add(-apart)) {
		return false
	}
	switch r.When {
	case "start":
		return n.Started
	case "mode":
		return n.Mode != "" && strings.EqualFold(n.Mode, r.Mode)
	case "time":
		at := time.Date(n.At.Year(), n.At.Month(), n.At.Day(), r.Hour, r.Min, 0, 0, n.At.Location())
		if at.After(n.At) { // late in the evening, the time that was missed may be yesterday's
			at = at.AddDate(0, 0, -1)
		}
		return slices.Contains(r.Days, at.Weekday()) && n.At.Sub(at) < late && r.Ran.Before(at) && r.Made.Before(at)
	}
	return false
}

// Book keeps the rules in one file. Its zero value with a Path is ready.
type Book struct {
	Path string
	mu   sync.Mutex
}

func (b *Book) read() (l []Rule, err error) {
	raw, err := os.ReadFile(b.Path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err == nil {
		err = json.Unmarshal(raw, &l)
	}
	if err != nil {
		return nil, errors.New("The rules could not be read, so none were changed")
	}
	return l, nil
}

func (b *Book) write(l []Rule) error {
	raw, err := json.MarshalIndent(l, "", " ")
	if err != nil {
		return err
	}
	os.MkdirAll(filepath.Dir(b.Path), 0o700)
	if err := os.WriteFile(b.Path+".new", raw, 0o600); err != nil {
		return err
	}
	return os.Rename(b.Path+".new", b.Path)
}

// List gives the rules, oldest first.
func (b *Book) List() ([]Rule, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.read()
}

func (b *Book) change(f func([]Rule) ([]Rule, error)) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	l, err := b.read()
	if err == nil {
		l, err = f(l)
	}
	if err != nil {
		return err
	}
	return b.write(l)
}

// Add keeps a rule and gives it the lowest number that is free.
func (b *Book) Add(r Rule, now time.Time) error {
	return b.change(func(l []Rule) ([]Rule, error) {
		if len(l) >= most {
			return nil, errors.New("There are too many rules already")
		}
		for r.ID = 1; slices.ContainsFunc(l, func(x Rule) bool { return x.ID == r.ID }); r.ID++ {
		}
		r.Made = now
		return append(l, r), nil
	})
}

// Remove takes a rule away.
func (b *Book) Remove(id int) error {
	return b.change(func(l []Rule) ([]Rule, error) {
		i := slices.IndexFunc(l, func(x Rule) bool { return x.ID == id })
		if i < 0 {
			return nil, errors.New("There is no rule with that number")
		}
		return slices.Delete(l, i, i+1), nil
	})
}

// Ran writes down when a rule ran and how it went.
func (b *Book) Ran(id int, at time.Time, how string) error {
	return b.change(func(l []Rule) ([]Rule, error) {
		for i := range l {
			if l[i].ID == id {
				l[i].Ran, l[i].How = at, how
			}
		}
		return l, nil
	})
}
