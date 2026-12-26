// Package learn works out what the person is likely to do next, from the list of what was done, and remembers what their
// own short words meant. It is counting and one very small neural network (rank.go): no AI model, nothing leaves the PC,
// and nothing here acts by itself.
package learn

import (
	"bufio"
	"encoding/json"
	"os"
	"slices"
	"time"
)

// Event is one line of the list of what was done.
type Event struct {
	At     time.Time `json:"at"`
	Action string    `json:"action"`
	Name   string    `json:"name"`
	OK     bool      `json:"ok"`
	By     string    `json:"by,omitempty"` // who did it, when that was not the person: it is never taken for their habit
}

// Key is one thing to do: an action and the name it takes.
type Key struct {
	Action string `json:"what"`
	Name   string `json:"name"`
}

const (
	far   = 42 * 24 * time.Hour // older than this says nothing about now
	half  = 14 * 24 * time.Hour // what was done this long ago counts half
	next  = 10 * time.Minute    // one thing following another
	again = 2                   // what was done only once is not offered
	shown = 3
)

// opens are the actions that only open or switch to something, so offering one can do no harm.
var opens = map[string]bool{"mode": true, "app": true, "game": true, "server": true, "folder": true, "capture": true}

// Read gives what was done, oldest first. A line that can't be read is left out, as is a file that isn't there.
func Read(paths ...string) []Event {
	var l []Event
	for _, p := range paths {
		f, err := os.Open(p)
		if err != nil {
			continue
		}
		for s := bufio.NewScanner(f); s.Scan(); {
			var e Event
			if json.Unmarshal(s.Bytes(), &e) == nil && e.OK && e.By == "" && opens[e.Action] && !e.At.IsZero() {
				l = append(l, e)
			}
		}
		f.Close()
	}
	slices.SortStableFunc(l, func(a, b Event) int { return a.At.Compare(b.At) })
	return l
}

func (e Event) key() Key { return Key{e.Action, e.Name} }

func clock(t time.Time) time.Duration {
	return time.Duration(t.Hour())*time.Hour + time.Duration(t.Minute())*time.Minute
}

func weekend(t time.Time) bool { return t.Weekday() == time.Saturday || t.Weekday() == time.Sunday }

// Record is how often the offers would have held what was done next.
type Record struct {
	Offered int `json:"offered"`
	Right   int `json:"right"`
}

const (
	replayed = 100  // the latest things done that the offers are tried against
	enough   = 12   // offers before the record is judged
	recent   = 2000 // the latest things done that are learned from
)

// Poor says that the offers are wrong more than three times in four.
func (r Record) Poor() bool { return r.Offered >= enough && r.Right*4 < r.Offered }

// replay goes through what was done once, teaching a new guesser as it goes. Before each of the latest things done it
// notes what would have been offered from what came before, so nothing has to be stored or watched for the record.
func replay(l []Event, now time.Time, never []Key) (g *guesser, r Record) {
	g = newGuesser()
	l = l[max(0, len(l)-recent):]
	for i, e := range l {
		if i >= len(l)-replayed && now.Sub(e.At) <= far {
			if p := g.guess(e.At.In(now.Location()), never); len(p) > 0 {
				r.Offered++
				if slices.Contains(p, e.key()) {
					r.Right++
				}
			}
		}
		g.learn(e, now.Location())
	}
	return g, r
}

// Check tries the offers on the past and says how often they would have been right.
func Check(l []Event, now time.Time, never []Key) Record {
	_, r := replay(l, now, never)
	return r
}

// Usual gives what to offer now. While the offers have been poor it gives nothing, and it starts again by itself once
// they would have been right again.
func Usual(l []Event, now time.Time, never []Key) []Key {
	g, r := replay(l, now, never)
	if r.Poor() {
		return nil
	}
	return g.guess(now, never)
}
