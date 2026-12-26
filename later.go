//go:build windows

package main

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unsafe"

	"field/eta"
	"field/queue"
	"field/vitals"

	"golang.org/x/sys/windows"
)

/* Work that waits its turn (package queue): large downloads and updates, held while a game runs or until the connection
   the person picked. It shows in the same strip as other work, with why it waits. */

// later is the one queue. A part that has work for it registers its kind, then calls later.Add once the person said yes.
var later = &queue.Queue{}

func startLater() {
	later.File, later.Playing, later.Network = data("queue"+apart+".json"), playing, networkNow
	later.Waits = func(it queue.Item) string {
		if it.Kind == "download" { // the person asked for this file now
			return ""
		}
		return waitsFor()
	}
	later.Changed = func(l []queue.State) { jobs.mirror(l) }
	later.Ended = func(it queue.Item, note string, err error) {
		if err == nil {
			jobs.ended(it.Kind, it.Key)
		}
		dir := map[string]string{"winget": "programs", "windows-update": "programs", "go-back": "programs"}[it.Kind] // so that the list is read again
		jobs.start(it.Title, dir, onlyWords(func(context.Context, func(int64, int64)) (string, error) { return note, err }))
	}
	later.Register("download", downloadLater)
	later.Register("winget", creditedWork(wingetLater, "Program", "Store app"))
	later.Register("windows-update", creditedWork(windowsUpdateLater, "Windows", "Driver", "Graphics driver"))
	later.Register("go-back", creditedWork(goBackLater, "Program", "Driver", "Graphics driver"))
	later.Start()
}

// creditedWork has what an update changes put down to the person, who said yes to it. A program is named, so that one
// that updates itself meanwhile is not.
func creditedWork(f func(context.Context, json.RawMessage, func(int64, int64)) (string, error), kinds ...string) func(context.Context, json.RawMessage, func(int64, int64)) (string, error) {
	return func(ctx context.Context, raw json.RawMessage, done func(int64, int64)) (note string, err error) {
		var named struct {
			Title string `json:"title"`
		}
		json.Unmarshal(raw, &named)
		duskgrassDid(named.Title, kinds, func() error {
			note, err = f(ctx, raw, done)
			return err
		})
		return note, err
	}
}

// networkNow is the connection in use and whether Windows counts its data, as it does a phone's hotspot.
func networkNow() (n queue.Network) {
	var hint [8]int32 // NL_NETWORK_CONNECTIVITY_HINT: how far it reaches, then what it costs
	get := windows.NewLazySystemDLL("iphlpapi.dll").NewProc("GetNetworkConnectivityHint")
	if get.Find() == nil {
		if r, _, _ := get.Call(uintptr(unsafe.Pointer(&hint))); r == 0 {
			n.Metered = hint[1] == 2 || hint[1] == 3
		}
	}
	if l, has, _ := wifi(); has {
		if i := slices.IndexFunc(l, func(w Wifi) bool { return w.On }); i >= 0 {
			n.Name = l[i].Name
			return n
		}
	}
	// by cable, or a phone on its cable: the name Windows gives that connection
	size := uint32(32 << 10)
	for range 3 {
		buf := make([]byte, size)
		first := (*windows.IpAdapterAddresses)(unsafe.Pointer(&buf[0]))
		err := windows.GetAdaptersAddresses(windows.AF_UNSPEC, windows.GAA_FLAG_INCLUDE_GATEWAYS, 0, first, &size)
		if err == windows.ERROR_BUFFER_OVERFLOW {
			continue
		}
		if err != nil {
			break
		}
		for a := first; a != nil; a = a.Next {
			if a.OperStatus == windows.IfOperStatusUp && a.FirstGatewayAddress != nil {
				n.Name = windows.UTF16PtrToString(a.FriendlyName)
				return n
			}
		}
		break
	}
	return n
}

// paceOf names the kind of work an item is, for its record of times. Data that Windows counts, as a phone's hotspot, is
// kept apart: it is as different a road as there is.
func paceOf(it queue.Item, metered bool) string {
	what := it.Kind
	if it.Kind == "winget" {
		if verb, _, _ := strings.Cut(it.Key, " "); verb == "install" || verb == "upgrade" {
			what += "." + verb
		}
	}
	if metered && it.Kind != "go-back" {
		what += ".metered"
	}
	return what
}

// pastOf is the record of a kind of work, read from disk at most once a minute: the queue reports several times a second.
func (l *jobList) pastOf(pace string) []eta.Run {
	pasts.Lock()
	defer pasts.Unlock()
	if time.Since(pasts.read[pace]) > time.Minute {
		pasts.runs[pace], pasts.read[pace] = vitals.Runs(healthPath(), pace), time.Now()
	}
	return pasts.runs[pace]
}

var pasts = struct {
	sync.Mutex
	runs map[string][]eta.Run
	read map[string]time.Time
}{runs: map[string][]eta.Run{}, read: map[string]time.Time{}}

// ended writes down how long an item of the queue took.
func (l *jobList) ended(kind, key string) {
	l.Lock()
	defer l.Unlock()
	for _, j := range l.list {
		if j.kind == kind && j.key == key {
			pasts.Lock()
			delete(pasts.read, j.pace) // it has a new run
			pasts.Unlock()
			j.done(time.Now())
		}
	}
}

// mirror shows the queue in the strip of jobs.
func (l *jobList) mirror(items []queue.State) {
	// the connection and the record are read before the list is locked
	metered := networkNow().Metered
	past := map[string][]eta.Run{}
	for _, s := range items {
		p := paceOf(s.Item, metered)
		past[p] = l.pastOf(p)
	}
	l.Lock()
	defer l.Unlock()
	old := map[string]*job{}
	l.list = slices.DeleteFunc(l.list, func(j *job) bool {
		if j.kind == "" {
			return false
		}
		old[j.kind+"\x00"+j.key] = j
		return true
	})
	for _, s := range items {
		j := old[s.Kind+"\x00"+s.Key]
		if j == nil {
			l.n++
			j = &job{ID: strconv.Itoa(l.n), Title: s.Title, kind: s.Kind, key: s.Key}
			j.stop = func() { go later.Remove(j.kind, j.key) } // not while the list is locked
		}
		j.State, j.Note, j.Done, j.Total, j.Takes = "waits", s.Why, s.Done, s.Total, 0
		// an installer reports no bytes of its own, so its download's size is what its time is measured against
		size := s.Size
		if s.Kind == "download" {
			size = 0
		}
		p := paceOf(s.Item, metered)
		if s.Running {
			j.State, j.Note, j.Stays = "runs", "", !s.Pausable
			if j.trip == nil {
				j.pace, j.trip = p, eta.New(past[p], size, time.Now())
				l.watch()
			}
			if s.Total > 0 {
				j.trip.Seen(s.Done, s.Total, time.Now())
			}
		} else {
			j.trip = nil // a pause is not part of how long it takes
			if u := eta.Usual(past[p], s.Size); u.Known {
				j.Takes = int(u.Mid.Seconds())
			}
		}
		j.guess(time.Now())
		l.list = append(l.list, j)
	}
	l.tell(true)
}

// downloadArgs is what a download keeps while it waits.
type downloadArgs struct {
	URL  string `json:"url"`
	Then string `json:"then,omitempty"` // what to do with the file, in words
}

func downloadLater(ctx context.Context, raw json.RawMessage, progress func(int64, int64)) (string, error) {
	var a downloadArgs
	if json.Unmarshal(raw, &a) != nil {
		return "", errors.New("That download could not be carried on")
	}
	m, err := downloader()
	if err != nil {
		return "", err
	}
	out, err := getFile(ctx, m, a.URL, a.Then, progress)
	return out.note, err
}
