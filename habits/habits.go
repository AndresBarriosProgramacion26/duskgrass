// Package habits looks through the list of what was done for something that keeps happening the same way, so that it
// can be offered as a rule. It is plain counting: no AI, nothing leaves the PC, and nothing here acts or saves.
package habits

import (
	"cmp"
	"slices"
	"time"

	"field/learn"
	"field/rules"
)

const (
	far     = 28 * 24 * time.Hour // older says nothing about now
	recent  = 7 * 24 * time.Hour  // a habit that has stopped is not offered
	used    = 7                   // days the PC was used before anything is a habit
	days    = 3                   // never a habit from one or two days
	rate    = .7                  // of the days, or of the mode's starts, on which it happened
	mostly  = .5                  // of all the times it was done, this share fits the pattern
	window  = 30                  // minutes either side of the usual time
	follows = 10 * time.Minute
)

// Offer is a rule that would do what was done by hand, and how often it was.
type Offer struct {
	Rule    rules.Rule
	Times   int // days, or starts of the mode, on which it was done
	Out     int // of this many
	Minutes int // the usual time, for a rule by the clock
}

// Key names what is offered, so that a no to it holds whatever the time or days would be next.
func (o Offer) Key() string { return o.Rule.Steps[0].Action + "|" + o.Rule.Steps[0].Name }

func day(t time.Time) string { return t.Format("2006-01-02") }
func minute(t time.Time) int { return t.Hour()*60 + t.Minute() }
func apart(a, b int) int     { d := max(a-b, b-a); return min(d, 24*60-d) }
func share(a, b int) float64 { return float64(a) / float64(max(b, 1)) }

// Find gives what could be a rule, the surest first. past is what the person did, oldest first.
func Find(past []learn.Event, now time.Time) (out []Offer) {
	var l []learn.Event
	worked := map[string]time.Weekday{}
	for _, e := range past {
		if age := now.Sub(e.At); age >= 0 && age <= far {
			e.At = e.At.In(now.Location())
			worked[day(e.At)] = e.At.Weekday()
			// a game is never started by a clock or by itself
			if (e.Action == "app" || e.Action == "mode") && e.Name != "" {
				l = append(l, e)
			}
		}
	}
	if len(worked) < used {
		return nil
	}
	by := map[learn.Key][]learn.Event{}
	for _, e := range l {
		k := learn.Key{Action: e.Action, Name: e.Name}
		by[k] = append(by[k], e)
	}
	for k, done := range by {
		o, ok := after(k, done, by, now)
		if !ok {
			o, ok = clock(k, done, worked, now)
		}
		if ok {
			o.Rule.Steps = []rules.Step{{Action: k.Action, Name: k.Name}}
			out = append(out, o)
		}
	}
	slices.SortFunc(out, func(a, b Offer) int {
		return cmp.Or(cmp.Compare(share(b.Times, b.Out), share(a.Times, a.Out)), cmp.Compare(b.Times, a.Times), cmp.Compare(a.Key(), b.Key()))
	})
	return out
}

// after finds a program that is opened each time a mode comes on.
func after(k learn.Key, done []learn.Event, by map[learn.Key][]learn.Event, now time.Time) (best Offer, ok bool) {
	if k.Action != "app" {
		return best, false
	}
	for m, starts := range by {
		if m.Action != "mode" {
			continue
		}
		hit, on, last := 0, map[string]bool{}, time.Time{}
		for _, s := range starts {
			if slices.ContainsFunc(done, func(e learn.Event) bool { d := e.At.Sub(s.At); return d >= 0 && d <= follows }) {
				hit++
				on[day(s.At)] = true
				last = s.At
			}
		}
		if len(on) >= days && share(hit, len(starts)) >= rate && share(hit, len(done)) >= mostly && now.Sub(last) <= recent &&
			(!ok || share(hit, len(starts)) > share(best.Times, best.Out)) {
			best, ok = Offer{Rule: rules.Rule{When: "mode", Mode: m.Name}, Times: hit, Out: len(starts)}, true
		}
	}
	return best, ok
}

// clock finds something done at about the same time on the same days.
func clock(k learn.Key, done []learn.Event, worked map[string]time.Weekday, now time.Time) (Offer, bool) {
	var near []learn.Event
	most := 0
	for _, c := range done {
		var in []learn.Event
		on := map[string]bool{}
		for _, e := range done {
			if apart(minute(e.At), minute(c.At)) <= window {
				in = append(in, e)
				on[day(e.At)] = true
			}
		}
		if len(on) > most {
			most, near = len(on), in
		}
	}
	if most < days || share(len(near), len(done)) < mostly || now.Sub(near[len(near)-1].At) > recent {
		return Offer{}, false
	}
	on := map[string]bool{}
	for _, e := range near {
		on[day(e.At)] = true
	}
	var hit, all [7]int
	for d, w := range worked {
		all[w]++
		if on[d] {
			hit[w]++
		}
	}
	sum := func(set []time.Weekday) (h, a int) {
		for _, w := range set {
			h, a = h+hit[w], a+all[w]
		}
		return h, a
	}
	fits := func(set []time.Weekday) bool { h, a := sum(set); return h >= days && share(h, a) >= rate }
	work, end := []time.Weekday{1, 2, 3, 4, 5}, []time.Weekday{0, 6}
	var set []time.Weekday
	switch {
	case fits(work) && fits(end):
		set = []time.Weekday{0, 1, 2, 3, 4, 5, 6}
	case fits(work):
		set = work
	case fits(end):
		set = end
	default:
		for w := time.Sunday; w <= time.Saturday; w++ {
			if hit[w] >= 2 && share(hit[w], all[w]) >= rate {
				set = append(set, w)
			}
		}
	}
	h, a := sum(set)
	// what was done mostly on other days than these is not this habit
	if h < days || share(h, len(on)) < rate {
		return Offer{}, false
	}
	// the usual time is the middle one, counted from the first so that midnight does not split it
	from := minute(near[0].At)
	offs := []int{}
	for _, e := range near {
		offs = append(offs, (minute(e.At)-from+36*60)%(24*60)-12*60)
	}
	slices.Sort(offs)
	at := (from + offs[len(offs)/2] + 24*60) % (24 * 60)
	at -= at % 5
	return Offer{Rule: rules.Rule{When: "time", Days: set, Hour: at / 60, Min: at % 60}, Times: h, Out: a, Minutes: at}, true
}

// Has says whether a rule already does what an offer would.
func Has(list []rules.Rule, o Offer) bool {
	for _, r := range list {
		for _, s := range r.Steps {
			if s.Action+"|"+s.Name != o.Key() || r.When != o.Rule.When {
				continue
			}
			if r.When == "mode" && r.Mode == o.Rule.Mode || r.When == "time" && apart(r.Hour*60+r.Min, o.Minutes) <= 60 {
				return true
			}
		}
	}
	return false
}
