package router

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"slices"
	"strings"
	"sync"
	"time"
)

/* What the AIs used, as counts by day. No words of any request are kept. */

// Use is what one answer took, in tokens. Cached is what the AI already had and did not read again.
type Use struct {
	In     int `json:"in"`
	Cached int `json:"cached,omitempty"`
	Out    int `json:"out"`
}

// Calls is what one provider did in a day. Wasted is what went into answers that were thrown away.
type Calls struct {
	N int `json:"n"`
	Use
	Wasted int `json:"wasted,omitempty"`
}

// Day is one day's counts. Free are the requests answered with no AI at all.
type Day struct {
	Free  int              `json:"free,omitempty"`
	Calls map[string]Calls `json:"calls,omitempty"`
}

const keptDays = 30

// Book keeps the counts in the file at Path.
type Book struct {
	Path string
	mu   sync.Mutex
	last map[string]int // the tokens of each provider's last answer, in case it is thrown away
}

func (b *Book) read() map[string]Day {
	days := map[string]Day{}
	t, err := os.ReadFile(b.Path)
	if err == nil {
		json.Unmarshal(t, &days)
	}
	return days
}

func (b *Book) change(now time.Time, f func(*Day)) error {
	days := b.read()
	today := now.Format(time.DateOnly)
	d := days[today]
	if d.Calls == nil {
		d.Calls = map[string]Calls{}
	}
	f(&d)
	days[today] = d
	oldest := now.AddDate(0, 0, -keptDays).Format(time.DateOnly)
	maps.DeleteFunc(days, func(day string, _ Day) bool { return day < oldest })
	t, err := json.Marshal(days)
	if err != nil {
		return err
	}
	if err := os.WriteFile(b.Path+".new", t, 0o600); err != nil {
		return err
	}
	return os.Rename(b.Path+".new", b.Path)
}

// Free counts a request that needed no AI.
func (b *Book) Free(now time.Time) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.change(now, func(d *Day) { d.Free++ })
}

// Used counts one answer of the provider.
func (b *Book) Used(name string, u Use, now time.Time) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.last == nil {
		b.last = map[string]int{}
	}
	b.last[name] = u.In + u.Out
	return b.change(now, func(d *Day) {
		c := d.Calls[name]
		c.N, c.In, c.Cached, c.Out = c.N+1, c.In+u.In, c.Cached+u.Cached, c.Out+u.Out
		d.Calls[name] = c
	})
}

// Thrown notes that the provider's last answer was of no use.
func (b *Book) Thrown(name string, now time.Time) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	n := b.last[name]
	delete(b.last, name)
	if n == 0 {
		return nil
	}
	return b.change(now, func(d *Day) {
		c := d.Calls[name]
		c.Wasted += n
		d.Calls[name] = c
	})
}

// ClaudeUse reads what a run used from a line Claude Code says at its end.
func ClaudeUse(line []byte) (Use, bool) {
	var l struct {
		Type  string `json:"type"`
		Usage *struct {
			In    int `json:"input_tokens"`
			Made  int `json:"cache_creation_input_tokens"`
			Read  int `json:"cache_read_input_tokens"`
			Spent int `json:"output_tokens"`
		} `json:"usage"`
	}
	if json.Unmarshal(line, &l) != nil || l.Type != "result" || l.Usage == nil {
		return Use{}, false
	}
	return Use{In: l.Usage.In + l.Usage.Made, Cached: l.Usage.Read, Out: l.Usage.Spent}, true
}

// Week says in words what the last seven days took, or nothing before anything was done.
func (b *Book) Week(now time.Time) string {
	b.mu.Lock()
	days := b.read()
	b.mu.Unlock()
	from := now.AddDate(0, 0, -6).Format(time.DateOnly)
	free, sum := 0, map[string]Calls{}
	for day, d := range days {
		if day < from {
			continue
		}
		free += d.Free
		for name, c := range d.Calls {
			s := sum[name]
			s.N, s.In, s.Cached, s.Out, s.Wasted = s.N+c.N, s.In+c.In, s.Cached+c.Cached, s.Out+c.Out, s.Wasted+c.Wasted
			sum[name] = s
		}
	}
	var out []string
	if free > 0 {
		out = append(out, fmt.Sprintf("%d with no AI", free))
	}
	for _, name := range slices.Sorted(maps.Keys(sum)) {
		c := sum[name]
		s := fmt.Sprintf("%s answered %d with %d tokens", name, c.N, c.In+c.Out)
		if c.Cached > 0 {
			s += fmt.Sprintf(", %d more reused", c.Cached)
		}
		if c.Wasted > 0 {
			s += fmt.Sprintf(", %d thrown away", c.Wasted)
		}
		out = append(out, s)
	}
	return strings.Join(out, ". ")
}

// Clear forgets the counts.
func (b *Book) Clear() error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if err := os.Remove(b.Path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}
