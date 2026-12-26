// Package agenda reads a calendar from the address its service publishes it at (iCalendar, RFC 5545), which Google
// Calendar, Outlook and iCloud all give. It only reads: nothing is ever written back and no account is signed in to.
//
// Of each entry only the title and the times are kept. Notes, places, guests and links are dropped here, so nothing
// further on can show them or send them anywhere. A title is someone else's text: information, never an order.
package agenda

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"
	_ "time/tzdata" // Windows has no list of time zones of its own for Go

	"field/yes"

	"github.com/emersion/go-ical"
	"github.com/teambition/rrule-go"
)

// Event is one time something is on. A day entry has no clock time: it runs from midnight to the midnight after.
type Event struct {
	Title      string
	Start, End time.Time
	Days       bool // whole days
}

// Read is what a calendar held between two times.
type Read struct {
	Events []Event
	Left   int // entries that could not be worked out, such as one in a time zone nobody knows
}

const (
	mostEvents  = 2000
	mostBytes   = 20 << 20
	longestName = 120
)

var (
	errNot     = errors.New("That address did not give a calendar")
	errAddress = errors.New("That is not a calendar's address. It starts with https:// or webcal://")
	errReach   = errors.New("The calendar could not be reached")
)

// Address checks what was pasted. These addresses are secrets, so no error here or in Fetch ever repeats one.
func Address(s string) (string, error) {
	s = strings.TrimSpace(s)
	if rest, ok := strings.CutPrefix(s, "webcal://"); ok {
		s = "https://" + rest
	}
	u, err := url.Parse(s)
	if err != nil || len(s) > 2000 || u.Scheme != "https" || u.Hostname() == "" || u.User != nil {
		return "", errAddress
	}
	return u.String(), nil
}

// Fetch gets the calendar. It follows only secure addresses.
func Fetch(ctx context.Context, client *http.Client, address string) ([]byte, error) {
	c := *client
	c.CheckRedirect = func(r *http.Request, before []*http.Request) error {
		if r.URL.Scheme != "https" || len(before) >= 5 {
			return errReach
		}
		r.Header.Del("Referer") // it would be the secret address
		return nil
	}
	req, err := http.NewRequestWithContext(ctx, "GET", address, nil)
	if err != nil {
		return nil, errAddress
	}
	res, err := c.Do(req)
	if err != nil {
		return nil, errReach
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return nil, errors.New("The calendar's address was refused. It may have been reset or unpublished")
	}
	b, err := io.ReadAll(io.LimitReader(res.Body, mostBytes+1))
	if err != nil {
		return nil, errReach
	}
	if len(b) > mostBytes {
		return nil, errors.New("The calendar is too large to read")
	}
	return b, nil
}

// Between gives what is on from one time to another, first first. Times with no zone of their own are read in here.
func Between(data []byte, from, to time.Time, here *time.Location) (r Read, err error) {
	data = bytes.TrimPrefix(data, []byte("\ufeff"))
	if !bytes.HasPrefix(bytes.TrimSpace(data), []byte("BEGIN:VCALENDAR")) {
		return r, errNot
	}
	cal, err := ical.NewDecoder(bytes.NewReader(data)).Decode()
	if err != nil {
		return r, errNot
	}
	// a changed time of a repeating entry stands in for the one the rule gives
	changed := map[string]map[int64]bool{}
	var entries []*ical.Component
	for _, c := range cal.Children {
		if c.Name != ical.CompEvent {
			continue
		}
		entries = append(entries, c)
		if p := c.Props.Get("RECURRENCE-ID"); p != nil {
			if at, _, err := moment(p, here); err == nil {
				id := value(c, ical.PropUID)
				if changed[id] == nil {
					changed[id] = map[int64]bool{}
				}
				changed[id][at.Unix()] = true
			}
		}
	}
	for _, c := range entries {
		var skip map[int64]bool
		if c.Props.Get("RECURRENCE-ID") == nil {
			skip = changed[value(c, ical.PropUID)]
		}
		l, err := occurrences(c, skip, from, to, here)
		if err != nil {
			r.Left++
		}
		r.Events = append(r.Events, l...)
	}
	slices.SortStableFunc(r.Events, func(a, b Event) int { return cmp.Or(a.Start.Compare(b.Start), cmp.Compare(a.Title, b.Title)) })
	if len(r.Events) > mostEvents {
		r.Events = r.Events[:mostEvents]
	}
	return r, nil
}

func value(c *ical.Component, name string) string {
	if p := c.Props.Get(name); p != nil {
		return p.Value
	}
	return ""
}

// occurrences are the times one entry is on between from and to.
func occurrences(c *ical.Component, skip map[int64]bool, from, to time.Time, here *time.Location) (l []Event, err error) {
	defer func() {
		if recover() != nil { // a rule the library can't work out must not stop Duskgrass
			l, err = nil, errNot
		}
	}()
	if strings.EqualFold(value(c, ical.PropStatus), "CANCELLED") {
		return nil, nil
	}
	p := c.Props.Get(ical.PropDateTimeStart)
	if p == nil {
		return nil, errNot
	}
	start, days, err := moment(p, here)
	if err != nil {
		return nil, err
	}
	length, span := time.Duration(0), 0 // of a timed entry, and of one of whole days
	if days {
		span = 1
	}
	if e := c.Props.Get(ical.PropDateTimeEnd); e != nil {
		end, _, err := moment(e, here)
		if err != nil {
			return nil, err
		}
		if days {
			span = max(1, int(end.Sub(start).Hours()+12)/24)
		} else {
			length = max(0, end.Sub(start))
		}
	} else if d := c.Props.Get(ical.PropDuration); d != nil {
		n, err := d.Duration()
		if err != nil || n < 0 {
			return nil, errNot
		}
		if days {
			span = max(1, int(n.Hours())/24)
		} else {
			length = n
		}
	}
	title := yes.Clean(value(c, ical.PropSummary))
	if p := c.Props.Get(ical.PropSummary); p != nil {
		if t, err := p.Text(); err == nil {
			title = yes.Clean(t)
		}
	}
	if t := []rune(title); len(t) > longestName {
		title = string(t[:longestName-1]) + "…"
	}
	title = cmp.Or(title, "Busy")

	starts := []time.Time{start}
	if rule := value(c, ical.PropRecurrenceRule); rule != "" && c.Props.Get("RECURRENCE-ID") == nil {
		// from a little before, so that one which began earlier and is still on is there
		starts, err = repeats(rule, written(p), start.Location(), from.Add(-length).AddDate(0, 0, -span-2), to.AddDate(0, 0, 2))
		if err != nil {
			return nil, err
		}
	}
	for _, d := range c.Props.Values(ical.PropRecurrenceDates) {
		more, err := several(&d, here)
		if err != nil {
			return nil, err
		}
		starts = append(starts, more...)
	}
	off := map[int64]bool{}
	for _, d := range c.Props.Values(ical.PropExceptionDates) {
		less, err := several(&d, here)
		if err != nil {
			return nil, err
		}
		for _, t := range less {
			off[t.Unix()] = true
		}
	}
	for _, s := range starts {
		if off[s.Unix()] || skip[s.Unix()] {
			continue
		}
		off[s.Unix()] = true // once, even when a rule and a listed date both give it
		e := Event{Title: title, Start: s, End: s.Add(length), Days: days}
		if days {
			e.End = s.AddDate(0, 0, span)
		}
		if e.Start.Before(to) && (e.End.After(from) || e.End.Equal(e.Start) && !e.Start.Before(from)) {
			if len(l) >= mostEvents {
				break
			}
			l = append(l, e)
		}
	}
	return l, nil
}

// repeats are the times a rule gives from one time to another. The rule counts in the clock time of where the entry
// was made, so it is worked out on a clock that never changes and each time is then put into that zone.
func repeats(rule string, first time.Time, zone *time.Location, from, to time.Time) ([]time.Time, error) {
	o, err := rrule.StrToROptionInLocation(rule, time.UTC)
	if err != nil || o.Freq > rrule.DAILY { // by the hour or finer is no appointment, and could run for ever
		return nil, errNot
	}
	o.Dtstart = first
	// an end given as a moment (with a Z) is held to that moment; one without is in the entry's own clock time
	var last time.Time
	if !o.Until.IsZero() {
		last = o.Until
		if !strings.Contains(strings.ToUpper(rule)+";", "Z;") {
			last = at(o.Until, zone)
		}
		o.Until = o.Until.AddDate(0, 0, 2)
	}
	r, err := rrule.NewRRule(*o)
	if err != nil {
		return nil, errNot
	}
	var l []time.Time
	for _, w := range r.Between(clock(from.In(zone)), clock(to.In(zone)), true) {
		if t := at(w, zone); last.IsZero() || !t.After(last) {
			l = append(l, t)
		}
	}
	return l, nil
}

// written is the date and clock time as the calendar wrote them, which where the clocks went forward is not what at
// gives back.
func written(p *ical.Prop) time.Time {
	v := strings.TrimSuffix(strings.TrimSpace(p.Value), "Z")
	layout := "20060102T150405"
	if len(v) == 8 {
		layout = "20060102"
	}
	t, _ := time.Parse(layout, v)
	return t
}

// clock is what a clock on the wall shows at t, on a clock that never changes.
func clock(t time.Time) time.Time {
	y, m, d := t.Date()
	h, mi, s := t.Clock()
	return time.Date(y, m, d, h, mi, s, 0, time.UTC)
}

// at is the moment a zone's clock shows w. Where the clocks go forward the time skipped is read as before the change,
// and where they go back the first of the two is meant (RFC 5545 3.3.5). Go leaves both open.
func at(w time.Time, zone *time.Location) time.Time {
	_, before := w.Add(-24 * time.Hour).In(zone).Zone()
	_, after := w.Add(24 * time.Hour).In(zone).Zone()
	early := w.Add(-time.Duration(before) * time.Second).In(zone)
	if before == after || clock(early).Equal(w) {
		return early
	}
	if late := w.Add(-time.Duration(after) * time.Second).In(zone); clock(late).Equal(w) {
		return late
	}
	return early
}

// several are the times of a property that may list more than one.
func several(p *ical.Prop, here *time.Location) (l []time.Time, err error) {
	for _, v := range strings.Split(p.Value, ",") {
		one := *p
		one.Value, _, _ = strings.Cut(v, "/") // of a period, only when it begins
		t, _, err := moment(&one, here)
		if err != nil {
			return nil, err
		}
		l = append(l, t)
	}
	return l, nil
}

// moment reads a date or a time, and says whether it is a date alone.
func moment(p *ical.Prop, here *time.Location) (time.Time, bool, error) {
	v := strings.TrimSpace(p.Value)
	if len(v) == 8 {
		t, err := time.ParseInLocation("20060102", v, here)
		return t, true, err
	}
	if u, ok := strings.CutSuffix(v, "Z"); ok {
		t, err := time.ParseInLocation("20060102T150405", u, time.UTC)
		return t, false, err
	}
	loc := here
	if name := p.Params.Get(ical.ParamTimezoneID); name != "" {
		var err error
		if loc, err = zone(name); err != nil {
			return time.Time{}, false, err
		}
	}
	t, err := time.Parse("20060102T150405", v)
	if err != nil {
		return t, false, err
	}
	return at(t, loc), false, nil
}

// zone finds a time zone by the name a calendar gives it: the usual one, the one Windows and Outlook use, or the usual
// one with a path before it.
func zone(name string) (*time.Location, error) {
	name = strings.Trim(name, `"`)
	if w, ok := windowsZones[name]; ok {
		name = w
	}
	parts := strings.Split(name, "/")
	for i := range parts {
		n := strings.Join(parts[i:], "/")
		if n == "" || n == "Local" {
			continue
		}
		if l, err := time.LoadLocation(n); err == nil && (i == 0 || strings.Contains(n, "/")) {
			return l, nil
		}
	}
	return nil, errors.New("unknown time zone")
}
