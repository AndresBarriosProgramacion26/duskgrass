//go:build windows

package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"sync/atomic"

	"field/details"
)

/* Fill in missing details: the one lookup every page uses (package details). Off until the person turns it on, because a
   title or a game's number sent to a site tells it what is on this PC. Turned off, what was fetched is removed. */

var detailsSeq atomic.Int64 // goes up when more has arrived, so that a page asks again

func (h *hub) lookups() *details.Service {
	h.lookOnce.Do(func() {
		agent := "Duskgrass"
		if version != "" {
			agent += "/" + version
		}
		if releaseRepo != "" { // the sites ask who is calling; this names the program, never the person
			agent += " (+https://github.com/" + releaseRepo + ")"
		}
		h.look = &details.Service{Dir: data("details" + apart), Agent: agent, Busy: playing,
			On:      func() bool { h.mu.Lock(); defer h.mu.Unlock(); return h.set.Details && !h.set.Hide },
			Changed: func() { detailsSeq.Add(1); h.poke() }}
	})
	return h.look
}

func (h *hub) setDetails(on bool) error {
	h.mu.Lock()
	h.set.Details = on
	s := h.set
	h.mu.Unlock()
	h.poke()
	if err := s.save(); err != nil || on {
		return err
	}
	return errors.Join(h.lookups().Forget(), library().UnfillAll())
}

func (h *hub) detailRoutes(mux *http.ServeMux, hidden func(http.ResponseWriter) bool, give func(http.ResponseWriter, any, error)) {
	mux.HandleFunc("POST /details", func(w http.ResponseWriter, r *http.Request) {
		if hidden(w) {
			return
		}
		var b struct {
			Items []details.Item `json:"items"`
		}
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 256<<10)).Decode(&b) != nil {
			http.Error(w, "bad request", 400)
			return
		}
		give(w, h.lookups().Get(b.Items), nil)
	})
	mux.HandleFunc("POST /details/source", func(w http.ResponseWriter, r *http.Request) { // the page a value came from
		if hidden(w) {
			return
		}
		var b struct{ Link string }
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 2048)).Decode(&b) != nil || !details.Source(b.Link) {
			http.Error(w, "bad request", 400)
			return
		}
		give(w, map[string]any{}, openPage(b.Link))
	})
	mux.HandleFunc("GET /details/picture", func(w http.ResponseWriter, r *http.Request) {
		if hidden(w) {
			return
		}
		p, ok := h.lookups().Picture(r.URL.Query().Get("name"))
		if !ok {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Cache-Control", "private, max-age=600")
		http.ServeFile(w, r, p)
	})
}
