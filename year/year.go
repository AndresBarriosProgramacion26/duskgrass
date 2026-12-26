// Package year keeps one short line for each day: how long the person was at the PC, and what they finished.
//
// It holds the last year and nothing older, and never what was open or typed. The caller looks, stores and shows.
package year

import (
	"cmp"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
)

const (
	Keeps   = 365 // days, with today
	form    = "2006-01-02"
	longest = 120 // letters of what was finished
	most    = 40  // finished things in one day
	fullest = 14 * time.Hour
)

// Did is one thing that was finished.
type Did struct {
	ID   string `json:"id"`
	Text string `json:"text"`
	At   int64  `json:"at"`
}

// Day is all that is kept of one day.
type Day struct {
	Here  int   `json:"here,omitempty"`  // seconds at the PC
	Rough bool  `json:"rough,omitempty"` // from Windows' own record: how long the PC was on, not how long somebody was there
	Did   []Did `json:"did,omitempty"`
}

// Line is a day with its date, as the page gets it.
type Line struct {
	On string `json:"day"`
	Day
}

type kept struct {
	Days map[string]*Day `json:"days"`
}

// Book is the file with all of it. Its zero value with a Path is ready; without one it only remembers.
type Book struct {
	Path string
	mu   sync.Mutex
	kept
	read, fresh, bad bool
}

var ErrDamaged = errors.New("The record of your year can't be read, so nothing was changed")

// load is called with the lock held. A damaged file is left as it is: nothing is written over it.
func (b *Book) load() error {
	if b.bad {
		return ErrDamaged
	}
	if b.read {
		return nil
	}
	b.Days = map[string]*Day{}
	if b.Path != "" {
		t, err := os.ReadFile(b.Path)
		if err != nil && !errors.Is(err, fs.ErrNotExist) || err == nil && json.Unmarshal(t, &b.kept) != nil {
			b.bad = true
			return ErrDamaged
		}
	}
	for d, v := range b.Days {
		if _, err := time.Parse(form, d); err != nil || v == nil {
			delete(b.Days, d)
		}
	}
	if b.Days == nil {
		b.Days = map[string]*Day{}
	}
	b.read = true
	return nil
}

func (b *Book) day(t time.Time) *Day {
	k := t.Format(form)
	if b.Days[k] == nil {
		b.Days[k] = &Day{}
	}
	return b.Days[k]
}

// New says whether there was never a record, so the days before can be filled in. An emptied one is not new.
func (b *Book) New() bool {
	_, err := os.Stat(b.Path)
	return b.Path != "" && errors.Is(err, fs.ErrNotExist)
}

// Here adds a short time at the PC, which ends now.
func (b *Book) Here(now time.Time, d time.Duration) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if d <= 0 || b.load() != nil {
		return
	}
	v := b.day(now)
	v.Here, b.fresh = min(v.Here+int(d.Seconds()), 86400), true
}

// Finished puts a flower into the day. The same thing twice on one day is one flower.
func (b *Book) Finished(id, text string, now time.Time) error {
	text = strings.Join(strings.Fields(text), " ")
	if r := []rune(text); len(r) > longest {
		text = strings.TrimSpace(string(r[:longest-1])) + "…"
	}
	if id == "" || text == "" {
		return errors.New("There is nothing to write down")
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if err := b.load(); err != nil {
		return err
	}
	v := b.day(now)
	if slices.ContainsFunc(v.Did, func(d Did) bool { return d.ID == id }) {
		return nil
	}
	if len(v.Did) >= most {
		return errors.New("That is a lot for one day. Nothing more fits into it")
	}
	v.Did, b.fresh = append(v.Did, Did{id, text, now.UnixMilli()}), true
	return nil
}

// Newest gives the id of the flower for these words written in the last few seconds, or nothing.
func (b *Book) Newest(text string, now time.Time) string {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.load() != nil {
		return ""
	}
	for _, v := range b.Days {
		for _, d := range v.Did {
			if d.Text == text && now.UnixMilli()-d.At < 5000 {
				return d.ID
			}
		}
	}
	return ""
}

// NotFinished takes the newest flower with that id away again. It says whether there was one.
func (b *Book) NotFinished(id string) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.load() != nil {
		return false
	}
	newest := ""
	for k, v := range b.Days {
		if k > newest && slices.ContainsFunc(v.Did, func(d Did) bool { return d.ID == id }) {
			newest = k
		}
	}
	if newest == "" {
		return false
	}
	v := b.Days[newest]
	v.Did, b.fresh = slices.DeleteFunc(v.Did, func(d Did) bool { return d.ID == id }), true
	return true
}

// Save writes down what is new.
func (b *Book) Save(now time.Time) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if !b.fresh || b.Path == "" || b.bad {
		return nil
	}
	first := now.AddDate(0, 0, 1-Keeps).Format(form)
	for d := range b.Days {
		if d < first {
			delete(b.Days, d)
		}
	}
	t, _ := json.Marshal(b.kept)
	err := b.write(t)
	b.fresh = err != nil
	return err
}

// Forget empties it. The empty file stays, so that a new start doesn't fill in again what the person wanted gone.
func (b *Book) Forget() error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.Path != "" {
		if err := b.write([]byte(`{"days":{}}`)); err != nil {
			return errors.New("Windows did not let Duskgrass empty the record")
		}
	}
	b.kept, b.read, b.fresh, b.bad = kept{Days: map[string]*Day{}}, true, false, false
	return nil
}

func (b *Book) write(t []byte) error {
	err := os.MkdirAll(filepath.Dir(b.Path), 0o700)
	if err == nil {
		err = os.WriteFile(b.Path+".new", t, 0o600)
	}
	if err == nil {
		err = os.Rename(b.Path+".new", b.Path)
	}
	return err
}

// Lines gives the days of the last year that have something in them, oldest first.
func (b *Book) Lines(now time.Time) ([]Line, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if err := b.load(); err != nil {
		return nil, err
	}
	first, last, out := now.AddDate(0, 0, 1-Keeps).Format(form), now.Format(form), []Line{}
	for d, v := range b.Days {
		if d < first || d > last || v.Here == 0 && len(v.Did) == 0 {
			continue
		}
		c := *v
		c.Did = slices.Clone(v.Did)
		out = append(out, Line{d, c})
	}
	slices.SortFunc(out, func(a, b Line) int { return cmp.Compare(a.On, b.On) })
	return out, nil
}

/* ---------- the days before: Windows writes down when the PC was on ---------- */

// Query finds in Windows' System log when the PC started, slept, woke and stopped. It holds nothing about what was done.
const Query = "*[System[(Provider[@Name='Microsoft-Windows-Kernel-General'] and (EventID=12 or EventID=13))" +
	" or (Provider[@Name='Microsoft-Windows-Kernel-Power'] and (EventID=42 or EventID=107 or EventID=506 or EventID=507))" +
	" or (Provider[@Name='EventLog'] and (EventID=6005 or EventID=6006))]]"

var (
	event = regexp.MustCompile(`(?s)<Event[ >].*?</Event>`)
	which = regexp.MustCompile(`<EventID[^>]*>(\d+)</EventID>`)
	when  = regexp.MustCompile(`<TimeCreated SystemTime=['"]([^'"]+)['"]`)
	comes = map[string]bool{"12": true, "107": true, "507": true, "6005": true, "13": false, "42": false, "506": false, "6006": false}
)

// Before fills in the days before today from that log. A day that has something already stays as it is.
func (b *Book) Before(log string, now time.Time) error {
	type turn struct {
		at time.Time
		on bool
	}
	var l []turn
	for _, e := range event.FindAllString(log, -1) {
		id, at := which.FindStringSubmatch(e), when.FindStringSubmatch(e)
		if id == nil || at == nil {
			continue
		}
		on, known := comes[id[1]]
		if t, err := time.Parse(time.RFC3339Nano, at[1]); err == nil && known && t.Before(now) {
			l = append(l, turn{t.In(now.Location()), on})
		}
	}
	slices.SortStableFunc(l, func(a, b turn) int { return a.at.Compare(b.at) })
	on := map[string]time.Duration{}
	var from time.Time
	for _, t := range l {
		switch {
		case t.on && !from.IsZero() && t.at.Sub(from) < 5*time.Minute: // one start is written down more than once
		case t.on:
			from = t.at // when it went off without a word, nobody knows how long it was on
			on[from.Format(form)] += 0
		case !from.IsZero():
			for from.Before(t.at) { // over midnight it belongs to both days
				y, m, d := from.Date()
				end := time.Date(y, m, d+1, 0, 0, 0, 0, from.Location())
				if t.at.Before(end) {
					end = t.at
				}
				on[from.Format(form)] += end.Sub(from)
				from = end
			}
			from = time.Time{}
		}
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if err := b.load(); err != nil {
		return err
	}
	today, first := now.Format(form), now.AddDate(0, 0, 1-Keeps).Format(form)
	for d, v := range on {
		if d >= first && d < today && b.Days[d] == nil {
			b.Days[d] = &Day{Here: int(min(max(v, 10*time.Minute), fullest).Seconds()), Rough: true}
			b.fresh = true
		}
	}
	return nil
}
