//go:build windows

package main

import (
	"encoding/json"
	"errors"
	"maps"
	"net/http"
	"slices"
	"strings"
	"sync"

	"field/lighter"
	"field/tune"
)

/* One place that lists what Duskgrass has changed on this PC, each with its way back. It reads how things are now, not
   a log of what was done, so it can't fall out of step. It is not a part, because a way back is never switched off. */

// change is one line of the page.
type change struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	Now     string `json:"now"`     // what is different
	Button  string `json:"button"`  // the way back, in words
	Removal bool   `json:"removal"` // removing Duskgrass puts it back too
	back    func(h *hub) error
}

// startNote is how a program that Duskgrass switched at sign-in was before.
type startNote struct {
	Title string `json:"title"`
	Was   bool   `json:"was"`
}

var startsMu sync.Mutex

func startsFile() string { return data("starts.json") }

func startKeyOf(s *Start) string {
	hive := "user"
	if s.All {
		hive = "all"
	}
	return hive + "|" + s.key + "|" + s.value
}

func startNotes() map[string]startNote {
	m := map[string]startNote{}
	json.Unmarshal(small(startsFile()), &m)
	return m
}

// noteStart keeps the first way it was. Switched back to that, there is nothing left to take back.
func noteStart(s *Start, was, on bool) {
	if apart != "" {
		return
	}
	startsMu.Lock()
	defer startsMu.Unlock()
	m, k := startNotes(), startKeyOf(s)
	if n, ok := m[k]; ok {
		if n.Was == on {
			delete(m, k)
		}
	} else {
		m[k] = startNote{s.Title, was}
	}
	b, _ := json.Marshal(m)
	writeFile(startsFile(), b)
}

func (h *hub) turnOff(bar, key bool) error {
	h.mu.Lock()
	if bar {
		h.set.Bar = false
	}
	if key {
		h.set.StartKey = false
	}
	s := h.set
	h.mu.Unlock()
	if bar {
		ask(wmBarOff)
	}
	keepStart.Store(!s.StartKey)
	h.poke()
	return s.save()
}

func (h *hub) changesMade() (l []change, unsure []string) {
	h.mu.Lock()
	set := h.set
	h.mu.Unlock()
	o := options(set)
	add := func(id, title, now, button string, removal bool, back func(*hub) error) {
		l = append(l, change{id, title, now, button, removal, back})
	}
	if o.Start {
		add("start", "Starts with Windows", "Duskgrass comes up when you sign in, and Windows no longer waits before it starts programs", "Stop", true,
			func(*hub) error { return setOption("start", "off") })
	}
	if set.Bar {
		add("bar", "Duskgrass bar", "It stands in for the Windows taskbar", "Bring back the taskbar", true, func(h *hub) error { return h.turnOff(true, false) })
	}
	if set.StartKey {
		add("startkey", "Start key", "It opens Duskgrass, not the Start menu", "Give it back to Windows", true, func(h *hub) error { return h.turnOff(false, true) })
	}
	if o.Files {
		add("files", "Open with", "Duskgrass is offered for opening files", "Take it off the list", true, func(*hub) error { return setOption("files", "off") })
	}
	if browserListed() {
		add("browser", "List of browsers", "Duskgrass is offered as a browser", "Take it off the list", true, func(*hub) error { return listBrowser(false) })
	}
	if was, err := readWas(); err != nil {
		unsure = append(unsure, "Which parts of Windows are switched off can't be read")
	} else {
		for _, id := range slices.Sorted(maps.Keys(was)) {
			if p := lighter.Find(id); p != nil {
				add("lighter:"+id, p.Title, "Switched off in Windows", "Bring back", true, func(h *hub) error { return h.do("lighter-back", id) })
			}
		}
	}
	if len(protectNote()) > 0 {
		add("protect", "Windows' protection", "Some of it was turned on, which makes this PC safer", "Put it back as it was", false,
			func(h *hub) error { return h.do("protect-back", "") })
	}
	if notes := startNotes(); len(notes) > 0 {
		now := starts()
		for _, k := range slices.Sorted(maps.Keys(notes)) {
			n := notes[k]
			i := slices.IndexFunc(now, func(s Start) bool { return startKeyOf(&s) == k })
			if i < 0 || now[i].On == n.Was {
				continue // gone, or put back another way
			}
			does, action := "No longer starts with Windows", "startup-on"
			if !n.Was {
				does, action = "Now starts with Windows", "startup-off"
			}
			title := now[i].Title
			add("starts:"+k, title, does, "Put it back", false, func(h *hub) error { return h.do(action, title) })
		}
	}
	for i := range tune.All {
		s := &tune.All[i]
		was, noted := tuneNote()[s.ID]
		if raw, ok := rawOf(s); noted && ok && len(was) == len(raw) && !slices.Equal(was, raw) {
			add("tune:"+s.ID, s.Title, "Now: "+s.Words(s.Value(raw))+". Before: "+s.Words(s.Value(was)), "Put it back", false, func(*hub) error { return tuneBack(s.ID) })
		}
	}
	return l, unsure
}

// what no button here takes back, said so that nobody counts on one
var noWayBack = []string{
	"Removing a program, updating one, emptying the Recycle Bin and clearing a record. Each question says so before your yes",
	"Volume, brightness, Wi-Fi, Bluetooth, sleep, the time zone, who may use the camera or microphone, and other Windows settings you change from its pages. Change them back on the same page",
	"Files you move or rename have their own Undo, at the bottom right and with Ctrl+Z",
}

func (h *hub) putBackRoutes(mux *http.ServeMux, hidden func(http.ResponseWriter) bool, give func(http.ResponseWriter, any, error)) {
	mux.HandleFunc("GET /putback", func(w http.ResponseWriter, r *http.Request) {
		if hidden(w) {
			return
		}
		l, unsure := h.changesMade()
		give(w, map[string]any{"list": append([]change{}, l...), "unsure": unsure, "not": noWayBack}, nil)
	})
	mux.HandleFunc("POST /putback", func(w http.ResponseWriter, r *http.Request) {
		if hidden(w) {
			return
		}
		var b struct{ ID string }
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&b) != nil || strings.TrimSpace(b.ID) == "" {
			http.Error(w, "bad request", 400)
			return
		}
		l, _ := h.changesMade()
		i := slices.IndexFunc(l, func(c change) bool { return c.ID == b.ID })
		if i < 0 {
			give(w, nil, errors.New("That is back already"))
			return
		}
		if apart != "" {
			give(w, nil, errTest)
			return
		}
		give(w, map[string]any{}, l[i].back(h))
	})
}
