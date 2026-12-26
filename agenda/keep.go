package agenda

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"sync"
	"time"

	"field/yes"
)

/* The calendars the person added, and what they hold. Each address is a secret that lets anyone read that calendar, so it
   is written down only sealed, and is never given back: not to the page, not to an AI, not in an error. What the calendars
   hold is kept in memory only and read afresh. */

const (
	mostCalendars = 10
	mostShown     = 300
	ahead         = 90 // days
)

// Store is the file with the added calendars. Set all four fields.
type Store struct {
	Path         string
	Seal, Unseal func([]byte) ([]byte, error) // only this person on this PC can unseal
	Get          func(ctx context.Context, address string) ([]byte, error)

	mu     sync.Mutex
	loaded bool
	list   []calendar
	held   map[string]*held
	last   int64
}

type calendar struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Area    string `json:"area"`
	Address []byte `json:"address"` // sealed
}

type held struct {
	Read
	read, tried time.Time
	problem     string
}

// Info is what may be shown of a calendar.
type Info struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Area    string `json:"area"`
	Read    int64  `json:"read"`    // when it was last read, in milliseconds; 0 when not yet
	Count   int    `json:"count"`   // what is coming in the next three months
	Left    int    `json:"left"`    // entries that could not be worked out
	Problem string `json:"problem"` // of the last try
}

var errDamaged = errors.New("The list of calendars can't be read, so nothing was changed")

// load is called with the lock held.
func (s *Store) load() error {
	if s.loaded {
		return nil
	}
	b, err := os.ReadFile(s.Path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return errDamaged
	}
	var l []calendar
	if err == nil && json.Unmarshal(b, &l) != nil {
		return errDamaged
	}
	s.list, s.loaded, s.held = l, true, map[string]*held{}
	return nil
}

func (s *Store) save(l []calendar) error {
	b, _ := json.Marshal(l)
	err := os.MkdirAll(filepath.Dir(s.Path), 0o700)
	if err == nil {
		err = os.WriteFile(s.Path+".new", b, 0o600)
	}
	if err == nil {
		err = os.Rename(s.Path+".new", s.Path)
	}
	if err != nil {
		return errors.New("It could not be written down")
	}
	s.list = l
	return nil
}

func (s *Store) get(ctx context.Context, address string, now time.Time) (Read, error) {
	b, err := s.Get(ctx, address)
	if err != nil {
		return Read{}, err
	}
	from := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location())
	return Between(b, from, now.AddDate(0, 0, ahead), now.Location())
}

// Add reads a calendar once, and keeps it only when that worked.
func (s *Store) Add(ctx context.Context, address, name, area string, now time.Time) error {
	address, err := Address(address)
	if err != nil {
		return err
	}
	if area != "business" {
		area = "personal"
	}
	if r := []rune(yes.Clean(name)); len(r) > 40 {
		name = string(r[:40])
	} else if name = string(r); name == "" {
		name = "Calendar"
	}
	check := func() error {
		if err := s.load(); err != nil {
			return err
		}
		if len(s.list) >= mostCalendars {
			return errors.New("There are ten calendars already")
		}
		for _, c := range s.list {
			if a, err := s.Unseal(c.Address); err == nil && string(a) == address {
				return errors.New("That calendar is already added, as " + c.Name)
			}
		}
		return nil
	}
	s.mu.Lock()
	err = check()
	s.mu.Unlock()
	if err != nil {
		return err
	}
	r, err := s.get(ctx, address, now)
	if err != nil {
		return err
	}
	sealed, err := s.Seal([]byte(address))
	if err != nil {
		return errors.New("The address could not be locked away, so the calendar was not added")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := check(); err != nil { // it may have been added meanwhile
		return err
	}
	s.last = max(s.last+1, now.UnixNano())
	id := "c" + strconv.FormatInt(s.last, 36)
	if err := s.save(append(slices.Clone(s.list), calendar{id, name, area, sealed})); err != nil {
		return err
	}
	s.held[id] = &held{Read: r, read: now, tried: now}
	return nil
}

// Remove forgets a calendar, its address included. Adding it again takes the address again.
func (s *Store) Remove(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.load(); err != nil {
		return err
	}
	l := slices.DeleteFunc(slices.Clone(s.list), func(c calendar) bool { return c.ID == id })
	if len(l) == len(s.list) {
		return errors.New("That calendar is not on the list any more")
	}
	if err := s.save(l); err != nil {
		return err
	}
	delete(s.held, id)
	return nil
}

// Refresh reads again the calendars last tried longer ago than every.
func (s *Store) Refresh(ctx context.Context, now time.Time, every time.Duration) {
	s.mu.Lock()
	if s.load() != nil {
		s.mu.Unlock()
		return
	}
	var due []calendar
	for _, c := range s.list {
		if h := s.held[c.ID]; h == nil || now.Sub(h.tried) >= every {
			due = append(due, c)
		}
	}
	s.mu.Unlock()
	for _, c := range due {
		address, err := s.Unseal(c.Address)
		var r Read
		if err != nil {
			err = errors.New("Its address can't be unlocked on this PC. Remove it and add it again")
		} else {
			r, err = s.get(ctx, string(address), now)
		}
		s.mu.Lock()
		if slices.ContainsFunc(s.list, func(x calendar) bool { return x.ID == c.ID }) { // not removed meanwhile
			h := s.held[c.ID]
			if h == nil {
				h = &held{}
				s.held[c.ID] = h
			}
			h.tried, h.problem = now, ""
			if err != nil {
				h.problem = err.Error() // what was read before stays
			} else {
				h.Read, h.read = r, now
			}
		}
		s.mu.Unlock()
	}
}

// Forget drops what was read, so the next Refresh reads everything anew.
func (s *Store) Forget() {
	s.mu.Lock()
	defer s.mu.Unlock()
	clear(s.held)
}

// List is the added calendars.
func (s *Store) List(now time.Time) ([]Info, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.load(); err != nil {
		return nil, err
	}
	l := []Info{}
	for _, c := range s.list {
		i := Info{ID: c.ID, Name: c.Name, Area: c.Area}
		if h := s.held[c.ID]; h != nil {
			i.Problem, i.Left = h.problem, h.Left
			if !h.read.IsZero() {
				i.Read = h.read.UnixMilli()
			}
			for _, e := range h.Events {
				if e.End.After(now) {
					i.Count++
				}
			}
		}
		l = append(l, i)
	}
	return l, nil
}

// Day puts what is still to come into the day: timed entries with its "events", and whole days under "days", so that
// they are not drawn as something that lasts from midnight to midnight.
func (s *Store) Day(raw json.RawMessage, now time.Time) json.RawMessage {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.load() != nil {
		return raw
	}
	type entry struct {
		Area  string    `json:"area"`
		Title string    `json:"title"`
		Start time.Time `json:"start"`
		End   time.Time `json:"end"`
		days  bool
	}
	var all []entry
	for _, c := range s.list {
		if h := s.held[c.ID]; h != nil {
			for _, e := range h.Events {
				if e.End.After(now) {
					all = append(all, entry{c.Area, e.Title, e.Start.In(now.Location()), e.End.In(now.Location()), e.Days})
				}
			}
		}
	}
	if len(all) == 0 {
		return raw
	}
	slices.SortStableFunc(all, func(a, b entry) int { return a.Start.Compare(b.Start) })
	d := map[string]json.RawMessage{}
	if len(raw) > 0 && json.Unmarshal(raw, &d) != nil {
		return raw
	}
	if d == nil {
		d = map[string]json.RawMessage{}
	}
	var events, days []json.RawMessage
	json.Unmarshal(d["events"], &events)
	for _, e := range all[:min(len(all), mostShown)] {
		b, _ := json.Marshal(e)
		if e.days {
			days = append(days, b)
		} else {
			events = append(events, b)
		}
	}
	if events != nil {
		d["events"], _ = json.Marshal(events)
	}
	if days != nil {
		d["days"], _ = json.Marshal(days)
	}
	b, err := json.Marshal(d)
	if err != nil {
		return raw
	}
	return b
}
