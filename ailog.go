//go:build windows

package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"time"

	"field/audit"
	"field/plug"
	"field/vitals"
	"field/yes"
)

/* What AIs did, in a list that shows when something else has changed it, and the way to stop one that was let in. */

var aiLog = &audit.Log{Path: data("ai.log")}

// noteAI writes one line: who, which tool or "job", and how it went. Never what was asked, found or said.
func noteAI(who, what, how string) {
	if apart != "" {
		return
	}
	if err := aiLog.Add(who, what, how, time.Now()); err != nil {
		vitals.Failed("ai.log: " + err.Error())
	}
}

type aiSeen struct {
	Let   []aiLet       `json:"let"`
	Did   []audit.Entry `json:"did"` // newest first
	Whole bool          `json:"whole"`
}

type aiLet struct {
	Name  string `json:"name"`
	Until string `json:"until"`
}

func (h *hub) aiSeenRoutes(mux *http.ServeMux, hidden func(http.ResponseWriter) bool, give func(http.ResponseWriter, any, error)) {
	mux.HandleFunc("GET /ais", func(w http.ResponseWriter, r *http.Request) {
		if hidden(w) {
			return
		}
		v := aiSeen{Let: []aiLet{}}
		for _, s := range h.sessions() {
			v.Let = append(v.Let, aiLet{s.Name, s.Until.Format(time.RFC3339)})
		}
		list, whole := aiLog.Read()
		slices.Reverse(list)
		v.Did, v.Whole = append([]audit.Entry{}, list[:min(len(list), 100)]...), whole
		give(w, v, nil)
	})
	mux.HandleFunc("POST /ais/stop", func(w http.ResponseWriter, r *http.Request) { // also while details are hidden
		var b body
		json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&b)
		if h.aiHub == nil || !h.aiHub.Stop(b.Name) {
			give(w, nil, errors.New("That AI is not connected"))
			return
		}
		noteCheck("stop")
		give(w, map[string]any{}, nil)
	})
	mux.HandleFunc("POST /ais/clear", func(w http.ResponseWriter, r *http.Request) {
		if hidden(w) {
			return
		}
		_, err := questions.Ask(yes.Question{Title: "Clear the list of what AIs did?", Lines: []string{"The list is removed from this PC, and a new one is started"}, Yes: "Clear it", Grave: true}, aiLog.Clear)
		give(w, map[string]any{"asked": err == nil}, err)
	})
}

func (h *hub) sessions() []plug.Session {
	if h.aiHub == nil {
		return nil
	}
	return h.aiHub.Sessions()
}
