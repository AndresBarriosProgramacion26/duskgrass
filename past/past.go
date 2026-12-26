// Package past remembers for a short time what slowed the PC, and which programs were behind it.
//
// It keeps only the slow spells, never what ran while all was calm. The caller measures and stores.
package past

import (
	"cmp"
	"slices"
	"time"
)

const (
	Keeps  = 48 * time.Hour   // older ones are forgotten
	Every  = 15 * time.Second // how often to look
	pause  = time.Minute      // calm for this long ends a spell
	most   = 200
	naming = 3 // programs named in one spell
)

// What can be slow. From the first number a spell begins; below the second it is calm again.
var limits = map[string][2]float64{"processor": {85, 70}, "memory": {92, 88}, "disk": {95, 80}}

const Stuck = "stuck"

// Who is a program behind a spell, and how much of it: percent of the processor, bytes of memory, or bytes a second on the disk.
type Who struct {
	Title string  `json:"title"`
	Much  float64 `json:"much"`
}

// Spell is a time in which something was slow.
type Spell struct {
	What string `json:"what"` // processor, memory, disk or stuck
	From int64  `json:"from"`
	To   int64  `json:"to"`
	Peak int    `json:"peak,omitempty"` // percent
	Who  []Who  `json:"who"`
	Now  bool   `json:"now,omitempty"` // it still goes on
}

// Load is one look at the PC, in percent.
type Load struct {
	Processor, Memory, Disk float64
	Stuck                   []string // programs that don't answer
}

type open struct {
	what  string
	from  time.Time
	last  time.Time
	peak  float64
	looks int
	named int
	who   map[string]float64
}

// Log is what is remembered. The zero value is ready.
type Log struct {
	Done []Spell
	open map[string]*open
	at   time.Time
}

func (v Load) of(what string) float64 {
	switch what {
	case "processor":
		return v.Processor
	case "memory":
		return v.Memory
	}
	return v.Disk
}

// Slow says if v needs a look at the programs.
func (l *Log) Slow(v Load) bool {
	for what, lim := range limits {
		if x := v.of(what); x >= lim[0] || l.open[what] != nil && x >= lim[1] {
			return true
		}
	}
	return false
}

// Add takes one look. who names the programs that used most of something; it is asked only while that is slow.
// It tells if a spell has ended and is worth storing.
func (l *Log) Add(now time.Time, v Load, who func(what string) []Who) (ended bool) {
	if l.open == nil {
		l.open = map[string]*open{}
	}
	if !l.at.IsZero() && (now.Sub(l.at) > pause || now.Before(l.at)) { // the PC slept: nobody knows what was in between
		ended = l.End()
	}
	l.at = now
	slow := func(key, what string, much float64, by []Who) {
		o := l.open[key]
		if o == nil {
			o = &open{what: what, from: now, who: map[string]float64{}}
			l.open[key] = o
		}
		o.last, o.peak = now, max(o.peak, much)
		o.looks++
		if len(by) > 0 {
			o.named++
		}
		for _, w := range by {
			if len(o.who) < 60 || o.who[w.Title] > 0 {
				o.who[w.Title] += w.Much
			}
		}
	}
	for what, lim := range limits {
		if x := v.of(what); x >= lim[0] || l.open[what] != nil && x >= lim[1] {
			slow(what, what, x, who(what))
		}
	}
	for _, name := range v.Stuck {
		slow(Stuck+name, Stuck, 0, []Who{{name, 1}})
	}
	for key, o := range l.open {
		if now.Sub(o.last) >= pause {
			ended = l.close(key) || ended
		}
	}
	old := now.Add(-Keeps).UnixMilli()
	l.Done = slices.DeleteFunc(l.Done, func(s Spell) bool { return s.To < old || s.From > now.UnixMilli() })
	return ended
}

func (o *open) spell() Spell {
	s := Spell{What: o.what, From: o.from.UnixMilli(), To: o.last.UnixMilli(), Peak: int(o.peak + .5), Who: []Who{}}
	for t, m := range o.who {
		s.Who = append(s.Who, Who{t, m / float64(max(o.named, 1))})
	}
	slices.SortFunc(s.Who, func(a, b Who) int { return cmp.Or(cmp.Compare(b.Much, a.Much), cmp.Compare(a.Title, b.Title)) })
	top := 0.0
	if len(s.Who) > 0 {
		top = s.Who[0].Much
	}
	s.Who = slices.DeleteFunc(s.Who, func(w Who) bool { return w.Much < top/5 }) // the small ones slowed nothing
	s.Who = s.Who[:min(len(s.Who), naming)]
	return s
}

func (l *Log) close(key string) bool {
	o := l.open[key]
	delete(l.open, key)
	if o.looks < 2 { // over before anybody would have noticed
		return false
	}
	l.Done = append(l.Done, o.spell())
	l.Done = l.Done[max(0, len(l.Done)-most):]
	return true
}

// End closes what is still going on, because Duskgrass stops looking.
func (l *Log) End() (ended bool) {
	for key := range l.open {
		ended = l.close(key) || ended
	}
	return ended
}

// All gives the spells, the newest first.
func (l *Log) All() []Spell {
	out := append([]Spell{}, l.Done...)
	for _, o := range l.open {
		if o.looks > 1 {
			s := o.spell()
			s.Now = true
			out = append(out, s)
		}
	}
	slices.SortStableFunc(out, func(a, b Spell) int { return cmp.Or(cmp.Compare(b.To, a.To), cmp.Compare(a.What, b.What)) })
	return out
}
