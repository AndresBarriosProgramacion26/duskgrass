package flow

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

type Reminder struct {
	ID    string    `json:"id"`
	Text  string    `json:"text"`
	At    time.Time `json:"at,omitzero"` // zero: whenever there is time
	Every string    `json:"every,omitempty"`
	Clock string    `json:"clock,omitempty"` // of a repeated one: the time on the clock that was asked for, as 02:30
	Set   time.Time `json:"set"`
	Done  time.Time `json:"done,omitzero"`
	Was   time.Time `json:"was,omitzero"` // of a repeated one: the time that was done last, for Undo
	Note  string    `json:"-"`            // what of the time said could not be kept, to be told once
}

// mark is what the person said about something from the morning brief.
type mark struct {
	Done  bool      `json:"done,omitempty"`
	Until time.Time `json:"until"` // it stays away until then
}

type Window struct {
	Title string `json:"title"`
	App   string `json:"app"`
}

// Session is one thing for a set time, and what was there before it.
type Session struct {
	Kind    string    `json:"kind"`
	ID      string    `json:"id"`
	Name    string    `json:"name"`
	From    time.Time `json:"from"`
	Until   time.Time `json:"until"`
	Mode    string    `json:"mode"` // before it
	Windows []Window  `json:"windows"`
}

type kept struct {
	Reminders []*Reminder     `json:"reminders"`
	Marks     map[string]mark `json:"marks"`
	Session   *Session        `json:"session,omitempty"`
}

// Book is the file with all of it. Its zero value with a Path is ready.
type Book struct {
	Path string
	mu   sync.Mutex
	kept
	read bool
	last int64
}

var (
	ErrGone    = errors.New("That is not on the list any more")
	errDamaged = errors.New("The list of what waits can't be read, so nothing was changed")
)

const (
	doneFor = 14 * 24 * time.Hour // the brief may go on naming something that is done
	most    = 200
)

// load is called with the lock held.
func (b *Book) load() error {
	if b.read {
		return nil
	}
	t, err := os.ReadFile(b.Path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return errDamaged
	}
	var k kept
	if err == nil && json.Unmarshal(t, &k) != nil {
		return errDamaged
	}
	k.Reminders = slices.DeleteFunc(k.Reminders, func(r *Reminder) bool { return r == nil })
	if k.Marks == nil {
		k.Marks = map[string]mark{}
	}
	b.kept, b.read = k, true
	return nil
}

// Clear removes everything on the list, and the file with it.
func (b *Book) Clear() error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if err := os.Remove(b.Path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return errors.New("The list of what waits could not be removed")
	}
	b.kept, b.read = kept{}, false
	return nil
}

// change runs f on what is kept and writes it down. When that fails, nothing has changed.
func (b *Book) change(now time.Time, f func() error) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if err := b.load(); err != nil {
		return err
	}
	undo := func() { b.kept, b.read = kept{}, false } // the file still has the old state
	if err := f(); err != nil {
		undo()
		return err
	}
	b.Reminders = slices.DeleteFunc(b.Reminders, func(r *Reminder) bool { return !r.Done.IsZero() && now.Sub(r.Done) > 24*time.Hour })
	for id, m := range b.Marks {
		if !m.Until.After(now) {
			delete(b.Marks, id)
		}
	}
	t, _ := json.Marshal(b.kept)
	err := os.MkdirAll(filepath.Dir(b.Path), 0o700)
	if err == nil {
		err = os.WriteFile(b.Path+".new", t, 0o600)
	}
	if err == nil {
		err = os.Rename(b.Path+".new", b.Path)
	}
	if err != nil {
		undo()
		return errors.New("It could not be written down")
	}
	return nil
}

func (b *Book) Add(r Reminder, now time.Time) error {
	return b.change(now, func() error {
		if len(b.Reminders) >= most {
			return errors.New("There are too many reminders already")
		}
		b.last = max(b.last+1, now.UnixNano())
		r.ID = "r" + strconv.FormatInt(b.last, 36)
		b.Reminders = append(b.Reminders, &r)
		return nil
	})
}

// IDs names every reminder on the list.
func (b *Book) IDs() []string {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.load() != nil {
		return nil
	}
	l := []string{}
	for _, r := range b.Reminders {
		l = append(l, r.ID)
	}
	return l
}

// Remove takes reminders off the list, as if they had never been added.
func (b *Book) Remove(ids []string, now time.Time) error {
	return b.change(now, func() error {
		b.Reminders = slices.DeleteFunc(b.Reminders, func(r *Reminder) bool { return slices.Contains(ids, r.ID) })
		return nil
	})
}

func (b *Book) find(id string) *Reminder {
	if i := slices.IndexFunc(b.Reminders, func(r *Reminder) bool { return r.ID == id }); i >= 0 {
		return b.Reminders[i]
	}
	return nil
}

var fromBrief = "n" // ids of things from the brief start with it

// Done takes something off the list. A repeated reminder comes again at its next time.
func (b *Book) Done(id string, now time.Time) error {
	return b.change(now, func() error {
		if r := b.find(id); r != nil {
			if r.Every != "" {
				r.Was = r.At
				from := r.At
				// the day the clocks go forward has no 2:30, and the time kept from it would stay an hour off
				if t, err := time.Parse("15:04", r.Clock); err == nil {
					from = t // only its hour and minute are used
				}
				if strings.HasPrefix(r.Every, "days ") { // the count goes on from the day it was due
					from = time.Date(r.At.Year(), r.At.Month(), r.At.Day(), from.Hour(), from.Minute(), 0, 0, now.Location())
				}
				r.At = Next(r.Every, from, later(now, r.At))
			} else {
				r.Done = now
			}
			return nil
		}
		if !strings.HasPrefix(id, fromBrief) {
			return ErrGone
		}
		b.Marks[id] = mark{true, now.Add(doneFor)}
		return nil
	})
}

func later(a, b time.Time) time.Time {
	if b.After(a) {
		return b
	}
	return a
}

// Later puts something off until then.
func (b *Book) Later(id string, until, now time.Time) error {
	return b.change(now, func() error {
		if r := b.find(id); r != nil {
			r.At = until
			return nil
		}
		if !strings.HasPrefix(id, fromBrief) {
			return ErrGone
		}
		b.Marks[id] = mark{false, until}
		return nil
	})
}

// Undo brings back what was just done or put off.
func (b *Book) Undo(id string, now time.Time) error {
	return b.change(now, func() error {
		if r := b.find(id); r != nil {
			r.Done = time.Time{}
			if !r.Was.IsZero() {
				r.At, r.Was = r.Was, time.Time{}
			}
			return nil
		}
		if _, ok := b.Marks[id]; !ok {
			return ErrGone
		}
		delete(b.Marks, id)
		return nil
	})
}

// Begin starts a session. When one is on already, what was there before that one is what comes back.
func (b *Book) Begin(s Session, now time.Time) error {
	return b.change(now, func() error {
		if b.Session != nil && now.Sub(b.Session.Until) < 12*time.Hour {
			s.Mode, s.Windows = b.Session.Mode, b.Session.Windows
		}
		s.Windows = slices.DeleteFunc(slices.Clone(s.Windows), func(w Window) bool { return w.Title == "Private window" || w.Title+w.App == "" }) // an app from the Store has only a title
		s.Windows = s.Windows[:min(12, len(s.Windows))]
		b.Session = &s
		return nil
	})
}

// More makes the session longer, counted from now when its time is up already.
func (b *Book) More(d time.Duration, now time.Time) (until time.Time, err error) {
	err = b.change(now, func() error {
		if b.Session == nil {
			return ErrGone
		}
		b.Session.Until = later(b.Session.Until, now).Add(d)
		until = b.Session.Until
		return nil
	})
	return
}

// End closes the session and gives back what was there before it.
func (b *Book) End(now time.Time) (s *Session, err error) {
	err = b.change(now, func() error {
		if s = b.Session; s == nil {
			return ErrGone
		}
		b.Session = nil
		return nil
	})
	return
}

func (b *Book) Now() *Session {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.load() != nil || b.Session == nil {
		return nil
	}
	s := *b.Session
	return &s
}

/* ---------- the day, with all of this in it ---------- */

type need struct {
	Area   string `json:"area"`
	Title  string `json:"title"`
	Note   string `json:"note,omitempty"`
	Detail string `json:"detail,omitempty"`
	Until  string `json:"until_restart,omitempty"`
	ID     string `json:"id,omitempty"`
	Due    bool   `json:"due,omitempty"` // it came up by itself, so the bar names it
}
type event struct {
	Area  string    `json:"area"`
	Title string    `json:"title"`
	Start time.Time `json:"start"`
	End   time.Time `json:"end"`
}
type date struct {
	Area  string    `json:"area"`
	Title string    `json:"title"`
	On    time.Time `json:"on"`
}

func (n need) id() string {
	h := sha256.Sum256([]byte(n.Area + "\n" + n.Title + "\n" + n.Note)) // when its note changes, it is news
	return fromBrief + hex.EncodeToString(h[:6])
}

// Due are the reminders whose time has come and the session that is over, newest first.
func (b *Book) due(now time.Time) (l []need) {
	for _, r := range b.Reminders {
		if r.Done.IsZero() && !r.At.IsZero() && !r.At.After(now) {
			l = append(l, need{Area: "waiting", Title: r.Text, Note: "You asked for " + clock(r.At, now), ID: r.ID, Due: true})
		}
	}
	slices.Reverse(l)
	if s := b.Session; s != nil && !s.Until.After(now) && now.Sub(s.Until) < 12*time.Hour {
		l = append([]need{{Area: "waiting", Title: s.Name + ": time is up", Note: "Bring your work back, or go on", ID: "session", Due: true}}, l...)
	}
	return l
}

// Day is the day's file with what is done or put off left out, and with reminders that are due and the running session put in.
func (b *Book) Day(raw json.RawMessage, now time.Time, also ...Item) json.RawMessage {
	b.mu.Lock()
	defer b.mu.Unlock()
	d := map[string]json.RawMessage{}
	if b.load() != nil || len(raw) > 0 && json.Unmarshal(raw, &d) != nil {
		return raw
	}
	var needs, events []json.RawMessage
	json.Unmarshal(d["needs"], &needs)
	json.Unmarshal(d["events"], &events)
	put := func(v any) json.RawMessage { t, _ := json.Marshal(v); return t }
	out := []json.RawMessage{}
	for _, n := range b.due(now) {
		out = append(out, put(n))
	}
	for _, i := range also { // what came up elsewhere on this PC
		out = append(out, put(need{Area: i.Area, Title: i.Title, Note: i.Note, ID: i.ID, Due: true}))
	}
	for _, t := range needs {
		var n need
		if json.Unmarshal(t, &n) != nil {
			continue
		}
		if m, ok := b.Marks[n.id()]; ok && m.Until.After(now) {
			continue
		}
		if with := map[string]json.RawMessage{}; json.Unmarshal(t, &with) == nil { // the page can then say which one is done
			with["id"] = put(n.id())
			t = put(with)
		}
		out = append(out, t)
	}
	if s := b.Session; s != nil && s.Until.After(now) {
		area := map[string]string{"game": "games"}[s.Kind]
		if area == "" {
			area = "waiting"
		}
		events = append(events, put(event{area, s.Name, s.From, s.Until}))
	}
	if s := b.Session; s != nil && now.Sub(s.Until) < 12*time.Hour {
		d["session"] = put(map[string]any{"name": s.Name, "until": s.Until})
	}
	if raw == nil && len(out) == 0 && len(events) == 0 {
		return nil
	}
	if d["needs"] = put(out); events != nil {
		d["events"] = put(events)
	}
	return put(d)
}

// Item is one line of the list of what waits.
type Item struct {
	ID    string `json:"id"`
	Kind  string `json:"kind"` // need, reminder, event, date, account
	Title string `json:"title"`
	Note  string `json:"note"`
	Area  string `json:"area,omitempty"`
	At    int64  `json:"at,omitempty"`
	Every string `json:"every,omitempty"`
}
type List struct {
	Now     []Item   `json:"now"`
	Today   []Item   `json:"today"`
	Soon    []Item   `json:"soon"`
	Time    []Item   `json:"whenever"`
	Off     []Item   `json:"off"` // put off, and when it comes back
	Session *Session `json:"session"`
	Over    bool     `json:"over"`
	Written string   `json:"written"`
}

// Waiting sorts everything that waits by when it does. extra comes from elsewhere on this PC.
func (b *Book) Waiting(raw json.RawMessage, boot time.Time, extra []Item, now time.Time) (*List, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if err := b.load(); err != nil {
		return nil, err
	}
	l := &List{Now: []Item{}, Today: []Item{}, Soon: []Item{}, Time: []Item{}, Off: []Item{}}
	var d struct {
		Written string            `json:"written"`
		Needs   []json.RawMessage `json:"needs"`
		Events  []json.RawMessage `json:"events"`
		Dates   []json.RawMessage `json:"dates"`
		Days    []json.RawMessage `json:"days"` // whole days from the person's calendars
	}
	json.Unmarshal(raw, &d)
	l.Written = d.Written
	end := time.Date(now.Year(), now.Month(), now.Day()+1, 0, 0, 0, 0, now.Location())
	week := end.AddDate(0, 0, 7)
	place := func(i Item, at time.Time) {
		i.At = at.UnixMilli()
		switch {
		case at.Before(end):
			l.Today = append(l.Today, i)
		case at.Before(week) || i.Kind == "reminder":
			l.Soon = append(l.Soon, i)
		}
	}
	for _, r := range b.Reminders {
		i := Item{ID: r.ID, Kind: "reminder", Title: r.Text, Every: everyWords(r.Every)}
		switch {
		case !r.Done.IsZero():
		case r.At.IsZero():
			l.Time = append(l.Time, i)
		case !r.At.After(now):
			i.At = r.At.UnixMilli()
			l.Now = append(l.Now, i)
		default:
			place(i, r.At)
		}
	}
	for _, t := range d.Needs {
		var n need
		if json.Unmarshal(t, &n) != nil || n.Title == "" {
			continue
		}
		if u, err := time.Parse(time.RFC3339, n.Until); err == nil && !boot.IsZero() && !boot.Before(u) {
			continue // the restart it waited for has happened
		}
		i := Item{ID: n.id(), Kind: "need", Title: n.Title, Note: n.Note, Area: n.Area}
		if n.Detail != "" {
			i.Note = n.Detail
		}
		if m, ok := b.Marks[i.ID]; ok && m.Until.After(now) {
			if !m.Done {
				i.At = m.Until.UnixMilli()
				l.Off = append(l.Off, i)
			}
			continue
		}
		l.Now = append(l.Now, i)
	}
	l.Now = append(l.Now, extra...)
	for _, t := range d.Events {
		var e event
		if json.Unmarshal(t, &e) == nil && e.End.After(now) && e.Start.Before(end) {
			i := Item{Kind: "event", Title: e.Title, Area: e.Area}
			if !e.Start.After(now) {
				i.Note = "Now, until " + clock(e.End, now)
			}
			place(i, e.Start)
		}
	}
	for _, t := range d.Dates {
		var x date
		if json.Unmarshal(t, &x) == nil && !x.On.Before(end.AddDate(0, 0, -1)) {
			place(Item{Kind: "date", Title: x.Title, Area: x.Area}, x.On)
		}
	}
	for _, t := range d.Days {
		var e event
		if json.Unmarshal(t, &e) == nil && e.End.After(now) {
			place(Item{Kind: "date", Title: e.Title, Area: e.Area}, later(e.Start, end.AddDate(0, 0, -1)))
		}
	}
	for _, x := range []*[]Item{&l.Today, &l.Soon, &l.Off} {
		slices.SortStableFunc(*x, func(a, b Item) int { return int(min(1, max(-1, a.At-b.At))) })
	}
	if s := b.Session; s != nil {
		c := *s
		l.Session, l.Over = &c, !s.Until.After(now)
	}
	return l, nil
}

// Rings is how many things have come up since then: the moment for a sound.
func (b *Book) Rings(since, now time.Time) (n int) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.load() != nil {
		return 0
	}
	in := func(t time.Time) bool { return t.After(since) && !t.After(now) }
	for _, r := range b.Reminders {
		if r.Done.IsZero() && in(r.At) {
			n++
		}
	}
	if b.Session != nil && in(b.Session.Until) {
		n++
	}
	return n
}

// clock says a time as the rest of Duskgrass does.
func clock(t, now time.Time) string {
	t = t.In(now.Location())
	s := t.Format("3:04 PM")
	if t.Minute() == 0 {
		s = t.Format("3 PM")
	}
	y, m, d := now.Date()
	day := func(add int) bool {
		a, b, c := time.Date(y, m, d+add, 0, 0, 0, 0, now.Location()).Date()
		e, f, g := t.Date()
		return a == e && b == f && c == g
	}
	switch {
	case day(0):
		return s
	case day(1):
		return "tomorrow at " + s
	case day(-1):
		return "yesterday at " + s
	case t.After(now) && t.Sub(now) < 7*24*time.Hour:
		return t.Format("Monday") + " at " + s
	}
	return t.Format("Monday 2 January") + " at " + s
}

// Say is a reminder in words, to read before and after it is set.
func (r Reminder) Say(now time.Time) string {
	if r.At.IsZero() {
		return "Whenever you have time"
	}
	c := clock(r.At, now)
	if r.Every != "" {
		e := everyWords(r.Every)
		return "Every " + e + " at " + clock(r.At, r.At) + ", first " + c
	}
	return strings.ToUpper(c[:1]) + c[1:]
}

func Clock(t, now time.Time) string { return clock(t, now) }
