// Package eta says how much longer a piece of work has, the way a map says when you will arrive: from how long the same
// kind of work took before on this PC, and from how fast it is going right now. The longer it is watched, the more the
// present counts. Code works it out; no AI has a part in it.
package eta

import (
	"math"
	"slices"
	"time"
)

// Run is one finished piece of work: how long it took and how much there was to do, in bytes, or 0 when not known.
type Run struct {
	Secs  float64 `json:"s"`
	Units int64   `json:"u,omitempty"`
}

// Left is what is said. Low and High differ only when earlier runs differed so much that one number would mislead.
type Left struct {
	Known          bool
	Late           bool // longer than any run before, or nothing has moved for a while
	Low, Mid, High time.Duration
}

const (
	window  = 10 * time.Second       // "right now" is this long
	settle  = 15 * time.Second       // watched this long, the present is all that counts
	warm    = 3 * time.Second        // less watching than this says nothing about speed
	stall   = 15 * time.Second       // nothing moving for this long is said
	steady  = 5                      // from this many moves on, silence means something
	gap     = 500 * time.Millisecond // samples closer together than this are one
	wide    = 2.0                    // from this much between a slower and a quicker run on, both ends are said
	changed = 1.3
)

type sample struct {
	at   time.Time
	done int64
}

// Trip is one piece of work while it runs. It is not safe for use from two places at once.
type Trip struct {
	past     []Run
	size     int64 // bytes of work when the caller knows them, else taken from the progress
	began    time.Time
	seen     []sample // the first one, then those of the last window
	first    sample
	last     sample
	total    int64
	movedAt  time.Time // when the progress last went up
	moves    int       // how often it has: work that reports only now and then can be silent without being stuck
	finishes time.Time // the arrival time on show, held still unless it moves by enough to matter
}

// New starts to watch work of a kind with these earlier runs.
func New(past []Run, size int64, now time.Time) *Trip {
	return &Trip{past: past, size: size, began: now}
}

// Seen takes the progress as it is reported. total is 0 when it can't be known.
func (t *Trip) Seen(done, total int64, now time.Time) {
	x := sample{now, done}
	if t.first.at.IsZero() || done < t.last.done { // a download that had to start again
		t.first, t.seen, t.movedAt, t.moves = x, nil, now, 0
	} else if done > t.last.done {
		t.movedAt = now
		t.moves++
	}
	t.total, t.last = total, x
	if n := len(t.seen); n > 1 && now.Sub(t.seen[n-2].at) < gap {
		t.seen[n-1] = x
	} else {
		t.seen = append(t.seen, x)
	}
	// keep one sample from before the window, so that the whole window is covered
	for len(t.seen) > 2 && now.Sub(t.seen[1].at) >= window {
		t.seen = t.seen[1:]
	}
}

// Ran is what to remember once the work has ended well.
func (t *Trip) Ran(now time.Time) Run {
	r := Run{Secs: now.Sub(t.began).Seconds(), Units: t.size}
	if r.Units == 0 && t.total > 0 {
		r.Units = t.total - t.first.done // what was carried on from before took no time now
	}
	return r
}

// quartiles gives the lower quarter, the middle and the upper quarter.
func quartiles(l []float64) (a, b, c float64) {
	slices.Sort(l)
	at := func(p float64) float64 {
		i := p * float64(len(l)-1)
		lo, hi := int(math.Floor(i)), int(math.Ceil(i))
		return l[lo] + (l[hi]-l[lo])*(i-float64(lo))
	}
	return at(.25), at(.5), at(.75)
}

// before is what earlier runs say is left, in seconds.
func (t *Trip) before(now time.Time) (low, mid, high float64, ok, late bool) {
	if len(t.past) == 0 {
		return
	}
	size, share := t.size, 0.0 // share of the work that is done
	if t.total > 0 {
		share = min(1, float64(t.last.done)/float64(t.total))
		if size == 0 {
			size = t.total
		}
	}
	// by speed, where both this run and the earlier ones have a size
	var rates, secs []float64
	for _, r := range t.past {
		if r.Units > 0 && r.Secs > 0 {
			rates = append(rates, float64(r.Units)/r.Secs)
		}
		secs = append(secs, r.Secs)
	}
	if size > 0 && len(rates) > 0 {
		slow, usual, quick := quartiles(rates)
		todo := float64(size) * (1 - share)
		if t.total == 0 { // no progress to go by: the clock is all there is
			gone := now.Sub(t.began).Seconds()
			low, mid, high = float64(size)/quick-gone, float64(size)/usual-gone, float64(size)/slow-gone
			if high <= 0 {
				return 0, 0, 0, false, true
			}
			return max(low, 0), max(mid, 1), max(high, 1), true, false
		}
		return todo / quick, todo / usual, todo / slow, true, false
	}
	if t.total > 0 {
		a, b, c := quartiles(secs)
		return a * (1 - share), b * (1 - share), c * (1 - share), true, false
	}
	// no progress and no size: of the runs that took longer than this one has so far, how much longer did they take
	gone := now.Sub(t.began).Seconds()
	var more []float64
	for _, s := range secs {
		if s > gone {
			more = append(more, s-gone)
		}
	}
	if len(more) == 0 {
		return 0, 0, 0, false, true
	}
	low, mid, high = quartiles(more)
	return low, mid, high, true, false
}

// live is what the speed of the last while says is left, in seconds. stalled says that nothing moved through all of it.
func (t *Trip) live(now time.Time) (left float64, ok, stalled bool) {
	if t.total <= 0 || len(t.seen) == 0 || now.Sub(t.first.at) < warm {
		return
	}
	from := t.seen[0]
	for _, s := range t.seen[1:] {
		if now.Sub(s.at) < window {
			break
		}
		from = s
	}
	moved, over := t.last.done-from.done, now.Sub(from.at).Seconds()
	if t.moves >= steady && now.Sub(t.movedAt) >= stall {
		return 0, false, true
	}
	if moved <= 0 {
		return
	}
	// the whole of this run sits out wobbles and hiccups; once the last while differs from it by much, something has
	// changed, and only the last while counts
	rate := float64(t.last.done-t.first.done) / now.Sub(t.first.at).Seconds()
	if recent := float64(moved) / over; recent > rate*changed || recent < rate/changed {
		rate = recent
	}
	return float64(t.total-t.last.done) / rate, true, false
}

// Left is how much longer it has, as of now.
func (t *Trip) Left(now time.Time) Left {
	low, mid, high, had, late := t.before(now)
	speed, moving, stalled := t.live(now)
	switch {
	case stalled:
		t.finishes = time.Time{}
		return Left{Late: true}
	case moving:
		w := 1.0
		if had { // trust the present more the longer and the further it has been watched
			w = now.Sub(t.first.at).Seconds() / settle.Seconds()
			if all := t.total - t.first.done; all > 0 {
				w = max(w, 2*float64(t.last.done-t.first.done)/float64(all))
			}
			w = min(w, 1)
		}
		low, mid, high = (1-w)*low+w*speed, (1-w)*mid+w*speed, (1-w)*high+w*speed
	case !had:
		return Left{Late: late}
	}
	// the arrival time stays put while the new one is close to it
	finish := now.Add(seconds(mid))
	shown := t.finishes.Sub(now).Seconds()
	if shown <= 0 || math.Abs(shown-mid) > max(1, mid/25) {
		t.finishes, shown = finish, mid
	}
	off := shown - mid
	l := Left{Known: true, Low: seconds(shown), Mid: seconds(shown), High: seconds(shown)}
	if low > 0 && high/low >= wide && high-low >= 10 {
		l.Low, l.High = seconds(low+off), seconds(high+off)
	}
	return l
}

func seconds(s float64) time.Duration { return time.Duration(max(s, 0) * float64(time.Second)) }

// Usual is what a kind of work took before, for work that has not started: nothing when there is no record of it.
func Usual(past []Run, size int64) Left {
	t := Trip{past: past, size: size}
	low, mid, high, ok, _ := t.before(time.Time{})
	if size <= 0 || !ok { // without a size, only the times themselves
		if len(past) == 0 {
			return Left{}
		}
		var secs []float64
		for _, r := range past {
			secs = append(secs, r.Secs)
		}
		low, mid, high = quartiles(secs)
	}
	return Left{Known: true, Low: seconds(low), Mid: seconds(mid), High: seconds(high)}
}
