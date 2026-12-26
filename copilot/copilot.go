// Package copilot notices what is wrong on the PC and offers help. It only offers: a line in the list of what waits, which
// opens the page where the person can act. It never acts, asks no AI and sends nothing anywhere.
package copilot

import (
	"fmt"
	"sync"
	"time"
)

// Disk is one disk of this PC.
type Disk struct {
	Name       string
	Free, Size uint64
}

// Seen is one look at the PC.
type Seen struct {
	Stuck  []string // programs that don't answer
	Memory float64  // how full, in percent
	Disks  []Disk
}

// Offer is one line of help.
type Offer struct{ Title, Note, Area string }

const (
	stuckFor = 2 * time.Minute  // shorter than this, a program is only busy
	fullFor  = 10 * time.Minute // memory this full for this long
	full     = 92               // percent
	lowDisk  = 5                // percent free
	sounds   = 3                // a day, at most
)

// Watch remembers how long each thing has been wrong. Its zero value is ready.
type Watch struct {
	mu     sync.Mutex
	since  map[string]time.Time
	rang   map[string]bool // what made a sound and is still wrong
	day    string
	today  int
	offers []Offer
}

// Offers are the lines to show now.
func (w *Watch) Offers() []Offer {
	w.mu.Lock()
	defer w.mu.Unlock()
	return append([]Offer(nil), w.offers...)
}

// Look takes in one look. ring says that something broken is new, so a sound is due. While hushed, such as in a game or a
// quiet time, nothing sounds; what is still wrong afterwards may sound then. changed says the lines are not the same.
func (w *Watch) Look(now time.Time, s Seen, hushed bool) (ring, changed bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.since == nil {
		w.since, w.rang = map[string]time.Time{}, map[string]bool{}
	}
	if d := now.Format(time.DateOnly); d != w.day {
		w.day, w.today = d, 0
	}
	there, offers, broken := map[string]bool{}, []Offer{}, []string{}
	wrong := func(key string, after time.Duration, serious bool, o Offer) {
		there[key] = true
		if _, ok := w.since[key]; !ok {
			w.since[key] = now
		}
		if now.Sub(w.since[key]) < after {
			return
		}
		offers = append(offers, o)
		if serious && !w.rang[key] {
			broken = append(broken, key)
		}
	}
	for _, p := range s.Stuck {
		wrong("stuck "+p, stuckFor, true, Offer{p + " is not answering", "See what runs, and close or end it", "running"})
	}
	if s.Memory >= full {
		wrong("memory", fullFor, false, Offer{"Memory is nearly full", "See which programs use it", "running"})
	}
	for _, d := range s.Disks {
		if d.Size >= 4<<30 && d.Free < d.Size/100*lowDisk {
			wrong("disk "+d.Name, 0, true, Offer{"Disk " + d.Name + " is nearly full", fmt.Sprintf("%d GB of %d GB left", d.Free>>30, d.Size>>30), "drive"})
		}
	}
	for k := range w.since {
		if !there[k] {
			delete(w.since, k)
			delete(w.rang, k)
		}
	}
	if len(broken) > 0 && !hushed && w.today < sounds {
		w.today++
		ring = true
		for _, k := range broken {
			w.rang[k] = true
		}
	}
	changed = fmt.Sprint(offers) != fmt.Sprint(w.offers)
	w.offers = offers
	return ring, changed
}
