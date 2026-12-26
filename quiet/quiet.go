// Package quiet keeps when notifications make no sound and show no banner: now, for a while, or every day between two times.
//
// It only decides. Telling Windows, and putting back what was there before, is the caller's work.
package quiet

import (
	"errors"
	"strconv"
	"strings"
	"time"
)

// Always is the Until of a quiet time that lasts until it is turned off.
const Always = -1

// Plan is what the person chose. Times are in milliseconds since 1970, as the page counts them.
type Plan struct {
	Until int64  `json:"until"` // the one that runs now; 0 when none was started
	Daily bool   `json:"daily"`
	From  string `json:"from"` // 22:00
	To    string `json:"to"`
	Skip  int64  `json:"skip,omitempty"` // turned off during the daily time: that one is over until then
	On    bool   `json:"on"`             // Windows was told
	Was   string `json:"was,omitempty"`  // what Windows had before
}

// ErrWords is for words that could not be understood, so nothing was changed.
var ErrWords = errors.New("Say for how many minutes, until when, or daily from when to when")

// clock reads a time of the day, and gives it as minutes since midnight.
func clock(s string) (int, bool) {
	s = strings.ToUpper(strings.TrimSpace(s))
	for _, form := range []string{"15:04", "3:04 PM", "3:04PM", "3 PM", "3PM"} {
		if t, err := time.Parse(form, s); err == nil {
			return t.Hour()*60 + t.Minute(), true
		}
	}
	return 0, false
}

func at(day time.Time, minutes int) time.Time {
	return time.Date(day.Year(), day.Month(), day.Day(), 0, minutes, 0, 0, day.Location())
}

// today gives the daily time that now lies in.
func (p Plan) today(now time.Time) (end time.Time, in bool) {
	from, ok := clock(p.From)
	to, ok2 := clock(p.To)
	if !p.Daily || !ok || !ok2 || from == to {
		return end, false
	}
	for _, day := range []time.Time{now, now.AddDate(0, 0, -1)} { // one that began yesterday can still run
		start, end := at(day, from), at(day, to)
		if to < from {
			end = at(day.AddDate(0, 0, 1), to)
		}
		if !now.Before(start) && now.Before(end) {
			return end, true
		}
	}
	return end, false
}

// Now says if it should be quiet, and until when. The time is zero when it lasts until it is turned off.
func (p Plan) Now(now time.Time) (on bool, until time.Time) {
	if p.Until == Always {
		return true, until
	}
	if t := time.UnixMilli(p.Until); p.Until > 0 && now.Before(t) {
		on, until = true, t
	}
	if end, in := p.today(now); in && now.UnixMilli() >= p.Skip && (!on || end.After(until)) {
		on, until = true, end
	}
	return on, until
}

// Take changes the plan: on, off, a number of minutes, "until 18:00", "daily 22:00-07:00" or "daily off".
func (p *Plan) Take(words string, now time.Time) error {
	w := strings.ToLower(strings.TrimSpace(words))
	w = strings.TrimPrefix(strings.TrimPrefix(w, "on "), "for ") // small models write "on for 30 minutes"
	if w == "on" {
		p.Until, p.Skip = Always, 0
		return nil
	}
	if w == "off" {
		p.Until = 0
		if end, in := p.today(now); in {
			p.Skip = end.UnixMilli()
		}
		return nil
	}
	if n, err := strconv.Atoi(strings.TrimSuffix(strings.TrimSuffix(w, " minutes"), " min")); err == nil {
		if n < 1 || n > 24*60 {
			return errors.New("A quiet time can last up to 24 hours")
		}
		p.Until, p.Skip = now.Add(time.Duration(n)*time.Minute).UnixMilli(), 0
		return nil
	}
	if s, ok := strings.CutPrefix(w, "until "); ok {
		m, ok := clock(s)
		if !ok {
			return ErrWords
		}
		t := at(now, m)
		if !t.After(now) {
			t = at(now.AddDate(0, 0, 1), m)
		}
		p.Until, p.Skip = t.UnixMilli(), 0
		return nil
	}
	if s, ok := strings.CutPrefix(w, "daily "); ok {
		if s = strings.TrimSpace(s); s == "off" {
			p.Daily, p.Skip = false, 0
			return nil
		}
		if s == "on" {
			p.Daily, p.Skip = true, 0
			return nil
		}
		a, b, _ := strings.Cut(strings.ReplaceAll(s, " to ", "-"), "-")
		from, ok := clock(a)
		to, ok2 := clock(b)
		if !ok || !ok2 {
			return ErrWords
		}
		if from == to {
			return errors.New("The two times are the same")
		}
		form := func(m int) string { return time.Date(2000, 1, 1, 0, m, 0, 0, time.UTC).Format("15:04") }
		p.Daily, p.From, p.To, p.Skip = true, form(from), form(to), 0
		return nil
	}
	return ErrWords
}
