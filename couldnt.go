//go:build windows

package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"field/missed"
)

/* What was asked for in the box and could not be done. The list is in the package missed; it stays on this PC and the
   person sees it and clears it from Settings. No AI is given it. */

func missedPath() string {
	if apart != "" { // a test has a list of its own
		return filepath.Join(mine(), "couldnt-test.json")
	}
	return filepath.Join(mine(), "couldnt.json")
}

// couldNot puts a request on the list. A list that can't be written never gets in the way of the answer.
func (h *hub) couldNot(asked, why string) {
	if h.keeps("misses") {
		missed.Add(missedPath(), asked, why, time.Now())
	}
}

// keepMissed looks at how a request from the box ended. That the AI was not running or did not answer is no lack of
// something Duskgrass can do, so it is not kept.
func (h *hub) keepMissed(asked string, a *answer, err error) {
	switch {
	case a != nil && err != nil: // the action was chosen and did not work
		h.couldNot(asked, err.Error())
	case errors.Is(err, errUnknown):
		h.couldNot(asked, "Nothing here does that")
	case a != nil && a.Action == "none":
		h.couldNot(asked, "Nothing here does that")
	}
}

func (h *hub) missedRoutes(mux *http.ServeMux, hidden func(http.ResponseWriter) bool, give func(http.ResponseWriter, any, error)) {
	mux.HandleFunc("GET /missed", func(w http.ResponseWriter, r *http.Request) {
		if !hidden(w) {
			l, err := missed.List(missedPath(), time.Now())
			give(w, map[string]any{"list": l}, err)
		}
	})
	for path, change := range map[string]func(string) error{
		"POST /missed/snag": func(words string) error {
			if !h.keeps("misses") {
				return errMissesOff
			}
			return missed.Snag(missedPath(), words, time.Now())
		},
		"POST /missed/drop": func(words string) error { return missed.Drop(missedPath(), words) },
	} {
		mux.HandleFunc(path, func(w http.ResponseWriter, r *http.Request) {
			var b body
			if json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&b) != nil || strings.TrimSpace(b.Name) == "" {
				http.Error(w, "bad request", 400)
				return
			}
			give(w, map[string]any{}, change(b.Name))
		})
	}
	mux.HandleFunc("POST /missed/clear", func(w http.ResponseWriter, r *http.Request) {
		if hidden(w) {
			return
		}
		k, _ := keptBy("misses")
		err := h.askForget(k)
		give(w, map[string]any{"asked": err == nil}, err)
	})
}
