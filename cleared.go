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

	"field/inbox"
	"field/yes"
)

/* Seeing cleared notifications again (inbox.History). Off until the person turns it on. It stays in data\cleared.json on
   this PC: not in a backup, and never given to an AI. What is cleared while Duskgrass is not running is not seen. */

var cleared struct {
	sync.Mutex
	inbox.History
	read bool
}

func loadCleared() { // with cleared locked
	if cleared.read {
		return
	}
	cleared.read = true
	if apart == "" { // a test keeps its own in memory only
		json.Unmarshal(small(data("cleared.json")), &cleared.History)
	}
	if cleared.Off == nil {
		cleared.Off = map[string]string{}
	}
}

func saveCleared() error { // with cleared locked
	if apart != "" {
		return nil
	}
	b, _ := json.Marshal(cleared.History)
	return writeFile(data("cleared.json"), b)
}

func keepingCleared() bool {
	cleared.Lock()
	defer cleared.Unlock()
	loadCleared()
	return cleared.On
}

func keptLines() int {
	cleared.Lock()
	defer cleared.Unlock()
	loadCleared()
	return len(cleared.Lines)
}

// sawNotices is told each whole reading of Windows' list, and the one before it.
func sawNotices(before, now []inbox.Entry) {
	cleared.Lock()
	defer cleared.Unlock()
	loadCleared()
	if cleared.See(before, now, time.Now()) {
		saveCleared()
	}
}

// setCleared takes "on", "off", "skip <sender>" or "keep <sender>". None of them removes a line.
func setCleared(words string) error {
	what, key, _ := strings.Cut(words, " ")
	name := key
	notices.Lock()
	if i := slices.IndexFunc(notices.list, func(n Notice) bool { return n.app == key }); i >= 0 {
		name = notices.list[i].App
	}
	notices.Unlock()
	cleared.Lock()
	defer cleared.Unlock()
	loadCleared()
	switch {
	case what == "on" || what == "off":
		cleared.On = what == "on"
	case what == "skip" && key != "" && len(key) <= 300:
		cleared.Off[key] = name
	case what == "keep" && key != "":
		delete(cleared.Off, key)
	default:
		return errUnknown
	}
	if saveCleared() != nil {
		return errors.New("That choice could not be kept")
	}
	lookAtNotices()
	return nil
}

func forgetClearedPlan(*hub, string) (yes.Question, func() error, error) {
	q := yes.Question{Title: "Clear the kept notifications?", Lines: []string{"They can't be brought back"}, Yes: "Clear them", Grave: true}
	return q, func() error {
		cleared.Lock()
		defer cleared.Unlock()
		loadCleared()
		cleared.Lines = nil
		defer lookAtNotices()
		return saveCleared()
	}, nil
}

func clearedRoutes(mux *http.ServeMux, hidden func(http.ResponseWriter) bool, give func(http.ResponseWriter, any, error)) {
	mux.HandleFunc("GET /cleared", func(w http.ResponseWriter, r *http.Request) {
		if hidden(w) {
			return
		}
		cleared.Lock()
		defer cleared.Unlock()
		loadCleared()
		if cleared.Prune(time.Now()) {
			saveCleared()
		}
		l := append([]inbox.Gone{}, cleared.Lines...)
		slices.Reverse(l) // the last cleared first
		give(w, inbox.History{On: cleared.On, Off: cleared.Off, Lines: l}, nil)
	})
}
