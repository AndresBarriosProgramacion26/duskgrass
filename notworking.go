//go:build windows

package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"
	"unsafe"

	"field/faults"
	"field/providers"

	"golang.org/x/sys/windows"
)

/* The one list of what isn't working (package faults): what is out, what still works, and where the fix is. When all is well
   there is nothing to see. It looks twice a minute, asks no AI, sends nothing, and looks at nothing while a game is up. */

var broken struct {
	sync.Mutex
	faults.Kept
	// what was seen working, so that its going is a fault and never having had it is not
	Drive  string // the letter Google Drive was at
	AI     bool   // the AI on this PC has answered
	list   []faults.Fault
	loaded bool
}

type brokenFile struct {
	faults.Kept
	Drive string `json:"drive,omitempty"`
	AI    bool   `json:"ai,omitempty"`
}

func saveBroken() { // with broken locked
	if apart != "" { // a test leaves the person's list alone
		return
	}
	b, _ := json.Marshal(brokenFile{broken.Kept, broken.Drive, broken.AI})
	writeFile(data("faults.json"), b)
}

func loadBroken() { // with broken locked
	if broken.loaded {
		return
	}
	broken.loaded = true
	var f brokenFile
	if apart == "" && json.Unmarshal(small(data("faults.json")), &f) == nil {
		broken.Kept, broken.Drive, broken.AI = f.Kept, f.Drive, f.AI
	}
}

// reach is how far the network goes, as Windows says: 0 not known, 1 none, 2 this network only, 3 the internet.
func reach() int32 {
	var hint [8]int32
	get := windows.NewLazySystemDLL("iphlpapi.dll").NewProc("GetNetworkConnectivityHint")
	if get.Find() != nil {
		return 0
	}
	if r, _, _ := get.Call(uintptr(unsafe.Pointer(&hint))); r != 0 {
		return 0
	}
	return hint[0]
}

// findBroken looks at what can be seen cheaply.
func findBroken() (l []faults.Fault) {
	for _, p := range []struct {
		id          uintptr
		name, still string
	}{{4, "Antivirus", "Everything runs, but new files are not checked for viruses"}, {1, "Firewall", "Everything runs, but other devices on the network can reach this PC more easily"}} {
		if state, level := health(p.id); level == "needs_you" {
			l = append(l, faults.Fault{ID: "protection " + p.name, Title: p.name + ": " + strings.ToLower(state), Still: p.still, Fix: "Privacy and protection", Area: "privacy", Security: true})
		}
	}
	if n := reach(); n == 1 || n == 2 {
		l = append(l, faults.Fault{ID: "internet", Title: "No internet", Still: "Your files, programs and the AI on this PC still work. The web, Claude and updates don’t", Fix: "Wi-Fi", Area: "wifi"})
	}
	cloud := cloudDrive(drives())
	var provider providers.Provider
	if a, err := ais(); err == nil {
		provider = a.For(providers.Box)
	}
	local := provider.Name != "" && !provider.Cloud()
	answered := local && answers(provider)

	broken.Lock()
	defer broken.Unlock()
	switch {
	case cloud != nil:
		broken.Drive = cloud.Letter
	case broken.Drive != "" && !exists(broken.Drive+`:\My Drive`):
		l = append(l, faults.Fault{ID: "drive", Title: "Google Drive isn’t there", Still: "Files on this PC still open. What is only in Drive does not"})
	}
	switch {
	case answered:
		broken.AI = true
	case local && broken.AI:
		l = append(l, faults.Fault{ID: "local-ai", Title: "The AI on this PC isn’t answering", Still: "Finding, opening and fixed commands still work. Start " + provider.Name + " or switch with “use claude”", Fix: "AI access", Area: "ais"})
	}
	notices.Lock()
	denied := notices.denied
	notices.Unlock()
	if denied {
		l = append(l, faults.Fault{ID: "notices", Title: "Windows does not let Duskgrass read notifications", Still: "They still show in Windows’ own list (Win + N)"})
	}
	return l
}

func (h *hub) lookBroken() {
	found := findBroken()
	broken.Lock()
	defer broken.Unlock()
	loadBroken()
	l, changed := broken.List(found, time.Now())
	if changed {
		saveBroken()
	}
	broken.list = l
	h.send("faults", l)
}

func (h *hub) watchBroken() {
	time.Sleep(time.Minute) // after a start, things are still coming up
	for {
		if !playing() {
			h.lookBroken()
		}
		time.Sleep(30 * time.Second)
	}
}

// unprotected says whether the list holds that Windows' protection is off.
func unprotected() bool {
	broken.Lock()
	defer broken.Unlock()
	return slices.ContainsFunc(broken.list, func(f faults.Fault) bool { return f.Security })
}

// setAside takes "later <id>" or "again <id>".
func (h *hub) setAside(words string) error {
	what, id, ok := strings.Cut(words, " ")
	if !ok || what != "later" && what != "again" {
		return errUnknown
	}
	broken.Lock()
	loadBroken()
	found := false
	for i, f := range broken.list {
		if f.ID == id && !f.Security {
			broken.list[i].Later, found = what == "later", true
		}
	}
	if found {
		broken.Set(id, what == "later")
		saveBroken()
		h.send("faults", broken.list)
	}
	broken.Unlock()
	if !found {
		return errors.New("That is not on the list any more")
	}
	return nil
}

func faultRoutes(mux *http.ServeMux, hidden func(http.ResponseWriter) bool, give func(http.ResponseWriter, any, error)) {
	mux.HandleFunc("GET /faults", func(w http.ResponseWriter, r *http.Request) {
		if hidden(w) {
			return
		}
		broken.Lock()
		l := append([]faults.Fault{}, broken.list...)
		broken.Unlock()
		give(w, l, nil)
	})
}
