package learn

import (
	"archive/tar"
	"bufio"
	"compress/gzip"
	"os"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"
)

// lsapp reads LSApp (github.com/aliannejadi/LSApp, real phone app use of 292 people) as one list of opens a person.
func lsapp(t *testing.T, path string) map[int][]Event {
	f, err := os.Open(path)
	if err != nil {
		t.Skip(err)
	}
	defer f.Close()
	z, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	r := tar.NewReader(z)
	if _, err := r.Next(); err != nil {
		t.Fatal(err)
	}
	all := map[int][]Event{}
	for s := bufio.NewScanner(r); s.Scan(); {
		p := strings.Split(s.Text(), "\t")
		if len(p) != 5 || p[4] != "Opened" {
			continue
		}
		u, err := strconv.Atoi(p[0])
		at, err2 := time.Parse("2006-01-02 15:04:05", p[2])
		if err != nil || err2 != nil {
			continue
		}
		all[u] = append(all[u], Event{At: at, Action: "app", Name: p[3], OK: true})
	}
	for u, l := range all {
		slices.SortStableFunc(l, func(a, b Event) int { return a.At.Compare(b.At) })
		all[u] = slices.CompactFunc(l, func(a, b Event) bool { return a.Name == b.Name })
	}
	return all
}

type score struct{ n, one, three int }

func (s *score) add(p []Key, k Key) {
	s.n++
	if len(p) > 0 {
		if p[0] == k {
			s.one++
		}
		if slices.Contains(p[:min(3, len(p))], k) {
			s.three++
		}
	}
}

// TestRankReal compares the guesses on real use: LSAPP=path go test ./learn -run RankReal -v
// HALF=0 (the default) is the half the model's settings were chosen on; HALF=1 is people it had never seen.
func TestRankReal(t *testing.T) {
	path := os.Getenv("LSAPP")
	if path == "" {
		t.Skip("set LSAPP to lsapp.tsv.gz")
	}
	all := lsapp(t, path)
	var users []int
	for u, l := range all {
		if len(l) >= 300 {
			users = append(users, u)
		}
	}
	sort.Ints(users)
	half, _ := strconv.Atoi(os.Getenv("HALF"))
	var took []int
	for i, u := range users {
		if i%2 == half {
			took = append(took, u)
		}
	}
	most := 3000
	if m, _ := strconv.Atoi(os.Getenv("MOST")); m > 0 {
		most = m
	}
	names := []string{"most used", "last used", "old rule", "small network", "as offered"}
	moments := []string{"every open", "after a break of 10 minutes or more", "where the old rule offers something"}
	sum := map[string]*[2]float64{}
	people := map[string]int{}
	for _, u := range took {
		l := all[u][:min(most, len(all[u]))]
		got := map[string]*score{}
		count := map[Key]int{}
		var order []Key
		r := newGuesser()
		for i, e := range l {
			k := e.key()
			var last Key
			if i > 0 {
				last = l[i-1].key()
			}
			net, usual := r.rank(e.At, 1, 3, nil), r.guess(e.At, nil)
			if i >= 100 { // every method is judged on the same opens, after the same start
				var mru []Key
				for j := len(order) - 1; j >= 0 && len(mru) < 3; j-- {
					if order[j] != last {
						mru = append(mru, order[j])
					}
				}
				var mfu []Key
				for c := range count {
					if c != last {
						mfu = append(mfu, c)
					}
				}
				slices.SortFunc(mfu, func(a, b Key) int {
					if count[a] != count[b] {
						return count[b] - count[a]
					}
					return strings.Compare(a.Name, b.Name)
				})
				rule := oldRule(l[:i], e.At)
				guesses := [][]Key{mfu[:min(3, len(mfu))], mru, rule, net, usual}
				for m, is := range []bool{true, e.At.Sub(l[i-1].At) > next, len(rule) > 0} {
					if !is {
						continue
					}
					for j, n := range names {
						id := moments[m] + "|" + n
						if got[id] == nil {
							got[id] = &score{}
						}
						got[id].add(guesses[j], k)
					}
				}
			}
			r.learn(e, time.UTC)
			count[k]++
			if at := slices.Index(order, k); at >= 0 {
				order = slices.Delete(order, at, at+1)
			}
			order = append(order, k)
		}
		for id, g := range got {
			if g.n < 20 {
				continue
			}
			if sum[id] == nil {
				sum[id] = &[2]float64{}
			}
			people[id]++
			sum[id][0] += float64(g.one) / float64(g.n)
			sum[id][1] += float64(g.three) / float64(g.n)
		}
	}
	for _, m := range moments {
		t.Logf("%s (%d people, up to %d opens each):", m, people[m+"|"+names[0]], most)
		for _, n := range names {
			id := m + "|" + n
			if people[id] > 0 {
				t.Logf("  %-20s first guess right %.1f%%, one of three right %.1f%%", n, 100*sum[id][0]/float64(people[id]), 100*sum[id][1]/float64(people[id]))
			}
		}
	}
}

// oldRule is how offers were picked until the network: the same time of day and what followed what, by fixed amounts.
func oldRule(past []Event, now time.Time) []Key {
	const days = 3 // never a habit from one or two days
	var last Key
	if n := len(past); n > 0 && now.Sub(past[n-1].At) <= next {
		last = past[n-1].key()
	}
	score, on := map[Key]float64{}, map[Key]map[int]bool{}
	for i := len(past) - 1; i >= 0; i-- {
		e := past[i]
		age := now.Sub(e.At)
		if age > far {
			break
		}
		k := e.key()
		if age <= next || k == last {
			continue
		}
		at := e.At.In(now.Location())
		off := (clock(at) - clock(now)).Abs()
		off = min(off, 24*time.Hour-off) // 23:30 is near 00:30
		w := 0.0
		if off <= 90*time.Minute {
			w = 1
			if weekend(at) != weekend(now) {
				w = .5
			}
		}
		if last != (Key{}) && i > 0 && past[i-1].key() == last && e.At.Sub(past[i-1].At) <= next {
			w++
		}
		if w == 0 {
			continue
		}
		for a := half; a <= age; a += half {
			w /= 2
		}
		score[k] += w
		if on[k] == nil {
			on[k] = map[int]bool{}
		}
		on[k][at.Year()*1000+at.YearDay()] = true
	}
	var l []Key
	for k := range score {
		if len(on[k]) >= days {
			l = append(l, k)
		}
	}
	slices.SortFunc(l, func(a, b Key) int {
		switch {
		case score[a] > score[b]:
			return -1
		case score[a] < score[b]:
			return 1
		case a.Action+a.Name < b.Action+b.Name:
			return -1
		}
		return 1
	})
	return l[:min(shown, len(l))]
}
