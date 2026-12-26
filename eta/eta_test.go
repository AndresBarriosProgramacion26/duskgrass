package eta

import (
	"math"
	"slices"
	"testing"
	"time"
)

var start = time.Date(2026, 12, 24, 9, 0, 0, 0, time.UTC)

func after(s float64) time.Time { return start.Add(time.Duration(s * float64(time.Second))) }

// run plays a piece of work of total units at the speed of each second, and gives how far off each shown time was as a
// share of the true time left, and the same for the plain "percent so far" sum.
func run(past []Run, total int64, speed func(sec int) float64) (ours, plain []float64) {
	var at []float64
	for done, s := 0.0, 0; done < float64(total); s++ {
		done += speed(s)
		at = append(at, min(done, float64(total)))
	}
	t := New(past, 0, start)
	t.Seen(0, total, start)
	for s, done := range at {
		now := after(float64(s + 1))
		t.Seen(int64(done), total, now)
		truth := float64(len(at) - s - 1)
		if s < 3 || truth < 5 {
			continue
		}
		l := t.Left(now)
		if !l.Known {
			ours = append(ours, 1)
			continue
		}
		ours = append(ours, math.Abs(l.Mid.Seconds()-truth)/truth)
		share := done / float64(total)
		plain = append(plain, math.Abs(float64(s+1)*(1-share)/share-truth)/truth)
	}
	return
}

func median(l []float64) float64 { slices.Sort(l); return l[len(l)/2] }

// The pass line, set before the first measurement: the median error of what is shown is at most 20% of the true time
// left, and no worse than working it out from the percent so far.
func TestPassLine(t *testing.T) {
	past := []Run{{Secs: 100, Units: 1000}, {Secs: 50, Units: 500}, {Secs: 210, Units: 2000}}
	flat := func(v float64) func(int) float64 { return func(int) float64 { return v } }
	for name, speed := range map[string]func(int) float64{
		"steady":          flat(10),
		"wanders":         func(s int) float64 { return 10 + 4*math.Sin(float64(s)/3) },
		"slow to start":   func(s int) float64 { return min(10, 1+float64(s)/2) },
		"halves part way": func(s int) float64 { return map[bool]float64{true: 14, false: 7}[s < 20] },
		"a slow day":      flat(4),
	} {
		ours, plain := run(past, 1000, speed)
		a, b := median(ours), median(plain)
		t.Logf("%-16s median error %2.0f%%, from the percent %2.0f%%", name, 100*a, 100*b)
		if a > .2 {
			t.Errorf("%s: median error %.0f%% is over the line", name, 100*a)
		}
		if a > b+.02 {
			t.Errorf("%s: worse than the percent sum, %.0f%% against %.0f%%", name, 100*a, 100*b)
		}
	}
}

func TestFromTheFirstMoment(t *testing.T) {
	past := []Run{{Secs: 40, Units: 400}, {Secs: 44, Units: 400}}
	l := New(past, 800, start).Left(after(1))
	if !l.Known || l.Mid < 70*time.Second || l.Mid > 90*time.Second {
		t.Errorf("twice as much at the same speed should be about 80 s, got %+v", l)
	}
	if l := New(nil, 0, start).Left(after(10)); l.Known || l.Late {
		t.Errorf("with nothing to go by, nothing is said, got %+v", l)
	}
}

func TestNoProgress(t *testing.T) {
	past := []Run{{Secs: 60}, {Secs: 62}, {Secs: 66}}
	trip := New(past, 0, start)
	if l := trip.Left(after(10)); !l.Known || l.Mid != 52*time.Second || l.High != l.Low {
		t.Errorf("an installer at 10 s of about 62: %+v", l)
	}
	if l := New(past, 0, start).Left(after(90)); !l.Late || l.Known {
		t.Errorf("past every earlier run is late, got %+v", l)
	}
	// runs that differ a lot are given as a span
	l := New([]Run{{Secs: 30}, {Secs: 60}, {Secs: 300}, {Secs: 600}}, 0, start).Left(start)
	if !l.Known || l.High < 2*l.Low {
		t.Errorf("want a span, got %+v", l)
	}
}

func TestStalledAndCarriedOn(t *testing.T) {
	trip := New(nil, 0, start)
	trip.Seen(500, 1000, start) // a download carried on from half
	for s := 1; s <= 10; s++ {
		trip.Seen(500+int64(s)*10, 1000, after(float64(s)))
	}
	if l := trip.Left(after(10)); !l.Known || l.Mid < 38*time.Second || l.Mid > 42*time.Second {
		t.Errorf("400 left at 10 a second: %+v", l)
	}
	if l := trip.Left(after(60)); !l.Late {
		t.Errorf("nothing moved for 50 s: %+v", l)
	}
	if r := trip.Ran(after(20)); r.Units != 500 || r.Secs != 20 {
		t.Errorf("what was there before this run is not counted: %+v", r)
	}
}

func TestArrivalHoldsStill(t *testing.T) {
	trip := New(nil, 0, start)
	trip.Seen(0, 10000, start)
	var arrivals []time.Time
	for s := 1; s <= 60; s++ {
		done := int64(s*100 + (s%2)*15) // a little jitter
		trip.Seen(done, 10000, after(float64(s)))
		if l := trip.Left(after(float64(s))); l.Known && s > 10 {
			arrivals = append(arrivals, after(float64(s)).Add(l.Mid).Round(time.Second))
		}
	}
	moved := len(slices.Compact(arrivals))
	if moved > 3 {
		t.Errorf("the arrival time moved %d times for jitter alone", moved)
	}
}

// A conversion of several files reports once for each: a long silence inside one is not a stall.
func TestSilenceFromACoarseReporter(t *testing.T) {
	trip := New([]Run{{Secs: 300, Units: 3000}}, 3000, start)
	trip.Seen(0, 3000, start)
	trip.Seen(1000, 3000, after(100))
	if l := trip.Left(after(160)); !l.Known || l.Late {
		t.Errorf("want the earlier runs' word for it, got %+v", l)
	}
}
