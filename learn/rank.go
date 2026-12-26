package learn

import (
	"cmp"
	"math"
	"slices"
	"time"
)

/* A very small neural network guesses what is done next: one neuron, with a weight for each of the signs below. The rule
   it replaced weighed two signs (the time of day, and what followed what) by fixed amounts. This one starts from sensible
   weights and changes them each time something is done, to fit this person. It is built anew from their own list of what
   was done each time, so nothing of it is kept, and clearing that list clears it too. Hidden layers were tried and added
   nothing. TestRankReal compares it with simpler ways on real use. */

type thing struct {
	key          Key
	uses         float64
	day, month   float64 // uses that fade: half in a day, half in two weeks
	dayAt, monAt time.Time
	lastAt       time.Time
	lastStep     int
	hours        [24]float64
	ends         [2]float64 // weekdays, weekends
	starts       float64    // uses that came first after a break
	after        map[int]float64
	afterTwo     map[[2]int]float64
}

type guesser struct {
	ids         []int // room for one look, used again each time
	x           [][signs]float64
	p           []float64
	things      []*thing
	index       map[Key]int
	weights     [signs]float64
	step        int
	prev, prev2 int // what was done last and before that, or -1
	prevAt      time.Time
	starts      float64
	follows     map[int]float64 // how often anything followed this one
	followsTwo  map[[2]int]float64
}

const (
	signs = 17
	rate  = 0.4
)

func newGuesser() *guesser {
	g := &guesser{index: map[Key]int{}, prev: -1, prev2: -1, follows: map[int]float64{}, followsTwo: map[[2]int]float64{}}
	g.weights[0], g.weights[1], g.weights[3], g.weights[5] = 1, 1, 1, 2
	return g
}

func faded(v float64, since, now time.Time, half time.Duration) float64 {
	return v * math.Exp2(-float64(now.Sub(since))/float64(half))
}

// look gives the things that could come next and the signs for each.
func (g *guesser) look(now time.Time) ([]int, [][signs]float64) {
	ids, x := g.ids[:0], g.x[:0]
	last := -1
	if g.prev >= 0 && now.Sub(g.prevAt) <= next {
		last = g.prev
	}
	var days, months, all float64
	for _, t := range g.things {
		days += faded(t.day, t.dayAt, now, 24*time.Hour)
		months += faded(t.month, t.monAt, now, half)
		all += t.uses
	}
	h := now.Hour()
	end := 0
	if weekend(now) {
		end = 1
	}
	for id, t := range g.things {
		if id == g.prev && now.Sub(g.prevAt) <= next || now.Sub(t.lastAt) > far {
			continue
		}
		var f [signs]float64
		f[0] = faded(t.day, t.dayAt, now, 24*time.Hour) / max(days, 1)
		f[1] = faded(t.month, t.monAt, now, half) / max(months, 1)
		f[2] = t.uses / max(all, 1)
		f[3] = 1 / (1 + math.Log1p(float64(g.step-t.lastStep-1)))
		f[4] = math.Exp(-now.Sub(t.lastAt).Minutes() / 60)
		if last >= 0 {
			f[5] = t.after[last] / (g.follows[last] + 1)
			if g.prev2 >= 0 {
				k := [2]int{g.prev2, last}
				f[6] = t.afterTwo[k] / (g.followsTwo[k] + 1)
			}
		}
		f[7] = (t.hours[(h+23)%24]/2 + t.hours[h] + t.hours[(h+1)%24]/2) / (t.uses + 2)
		f[8] = t.ends[end] / (t.uses + 2)
		if id == g.prev2 {
			f[9] = 1
		}
		if id == g.prev {
			f[10] = 1 // the same thing again, after a pause
		}
		f[11] = math.Min(1, math.Log1p(t.uses)/6)
		if last < 0 {
			f[14] = t.starts / max(g.starts, 1) // what a fresh start usually begins with
			f[15] = f[4]
			f[16] = f[7]
		}
		f[12] = math.Sqrt(f[5])
		f[13] = math.Sqrt(f[1])
		ids, x = append(ids, id), append(x, f)
	}
	g.ids, g.x = ids, x
	return ids, x
}

func (g *guesser) score(x [signs]float64) (s float64) {
	for i, v := range x {
		s += g.weights[i] * v
	}
	return s
}

// guess gives what is likeliest next, best first: nothing done only once, and nothing turned down.
func (g *guesser) guess(now time.Time, never []Key) []Key {
	return g.rank(now, again, shown, never)
}

func (g *guesser) rank(now time.Time, atLeast float64, n int, never []Key) []Key {
	ids, x := g.look(now)
	type one struct {
		key   Key
		score float64
	}
	var l []one
	for i, id := range ids {
		if t := g.things[id]; t.uses >= atLeast && !slices.Contains(never, t.key) {
			l = append(l, one{t.key, g.score(x[i])})
		}
	}
	slices.SortStableFunc(l, func(a, b one) int { return cmp.Compare(b.score, a.score) })
	var out []Key
	for _, o := range l[:min(n, len(l))] {
		out = append(out, o.key)
	}
	return out
}

// teach moves the weights a little towards having put the thing that was done first.
func (g *guesser) teach(x [][signs]float64, taken int) {
	if taken < 0 || len(x) < 2 {
		return
	}
	g.p = append(g.p[:0], make([]float64, len(x))...)
	s := g.p
	top := math.Inf(-1)
	for i := range x {
		s[i] = g.score(x[i])
		top = max(top, s[i])
	}
	sum := 0.0
	for i := range s {
		s[i] = math.Exp(s[i] - top)
		sum += s[i]
	}
	var step [signs]float64
	for c := range x {
		p := s[c] / sum
		if c == taken {
			p--
		}
		for i := range step {
			step[i] += p * x[c][i]
		}
	}
	for i := range step {
		g.weights[i] -= rate * step[i]
	}
}

// learn takes in one thing done, first learning from whether it could have been guessed. Times of day are read in zone.
func (g *guesser) learn(e Event, zone *time.Location) {
	e.At = e.At.In(zone)
	k := e.key()
	id, known := g.index[k]
	if known {
		ids, x := g.look(e.At)
		g.teach(x, slices.Index(ids, id))
	} else {
		id = len(g.things)
		g.index[k] = id
		g.things = append(g.things, &thing{key: k, after: map[int]float64{}, afterTwo: map[[2]int]float64{}})
	}
	t := g.things[id]
	if g.prev >= 0 && e.At.Sub(g.prevAt) <= next {
		t.after[g.prev]++
		g.follows[g.prev]++
		if g.prev2 >= 0 {
			p := [2]int{g.prev2, g.prev}
			t.afterTwo[p]++
			g.followsTwo[p]++
		}
	}
	if g.prev < 0 || e.At.Sub(g.prevAt) > next {
		t.starts++
		g.starts++
	}
	t.uses++
	t.day, t.dayAt = faded(t.day, t.dayAt, e.At, 24*time.Hour)+1, e.At
	t.month, t.monAt = faded(t.month, t.monAt, e.At, half)+1, e.At
	t.lastAt, t.lastStep = e.At, g.step
	t.hours[e.At.Hour()]++
	if weekend(e.At) {
		t.ends[1]++
	} else {
		t.ends[0]++
	}
	g.step++
	g.prev2, g.prev, g.prevAt = g.prev, id, e.At
}
