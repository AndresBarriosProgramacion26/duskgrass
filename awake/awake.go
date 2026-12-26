// Package awake keeps whether the PC may sleep by itself: held awake for a while or until turned off, and always while
// Duskgrass is working on something.
//
// It only decides. Telling Windows is the caller's work.
package awake

import (
	"errors"
	"strconv"
	"strings"
	"time"
)

// Always is the Until of a hold that lasts until it is turned off.
const Always = -1

// Plan is what the person chose. It is not kept: a PC that was held awake may sleep again once Duskgrass is closed.
type Plan struct {
	Until  int64 `json:"until"`  // milliseconds since 1970; 0 when the person holds nothing
	Screen bool  `json:"screen"` // while held, the screen stays lit too
}

// ErrWords is for words that could not be understood, so nothing was changed.
var ErrWords = errors.New("Say for how many minutes, until when, on or off")

// Held says if the person's own choice holds the PC awake now.
func (p Plan) Held(now time.Time) bool { return p.Until == Always || p.Until > now.UnixMilli() }

// Want says what to ask of Windows: that the PC doesn't sleep, and that the screen doesn't go dark.
func (p Plan) Want(now time.Time, working bool) (system, screen bool) {
	held := p.Held(now)
	return held || working, held && p.Screen
}

// Take changes the plan: on, off, a number of minutes, "until 18:00", "screen on" or "screen off".
func (p *Plan) Take(words string, now time.Time) error {
	w := strings.ToLower(strings.TrimSpace(words))
	w = strings.TrimPrefix(strings.TrimPrefix(w, "on "), "for ") // small models write "on for 30 minutes"
	switch w {
	case "on":
		p.Until = Always
		return nil
	case "off":
		p.Until = 0
		return nil
	case "screen on":
		p.Screen = true
		if !p.Held(now) {
			p.Until = Always
		}
		return nil
	case "screen off":
		p.Screen = false
		return nil
	}
	if n, err := strconv.Atoi(strings.TrimSuffix(strings.TrimSuffix(w, " minutes"), " min")); err == nil {
		if n < 1 || n > 24*60 {
			return errors.New("It can be held awake for up to 24 hours at a time")
		}
		p.Until = now.Add(time.Duration(n) * time.Minute).UnixMilli()
		return nil
	}
	if s, ok := strings.CutPrefix(w, "until "); ok {
		s = strings.ToUpper(strings.TrimSpace(s))
		for _, form := range []string{"15:04", "3:04 PM", "3:04PM", "3 PM", "3PM"} {
			t, err := time.Parse(form, s)
			if err != nil {
				continue
			}
			end := time.Date(now.Year(), now.Month(), now.Day(), t.Hour(), t.Minute(), 0, 0, now.Location())
			if !end.After(now) {
				end = end.AddDate(0, 0, 1)
			}
			p.Until = end.UnixMilli()
			return nil
		}
	}
	return ErrWords
}
