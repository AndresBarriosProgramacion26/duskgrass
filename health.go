//go:build windows

package main

import (
	"encoding/json"
	"net/http"
	"slices"
	"time"

	"field/vitals"
)

/* Duskgrass's own timings and errors, see package vitals, so that faults show without the person testing for them. */

func healthPath() string { return data("health" + apart + ".json") }

var started = time.Now()

// healthRoutes takes what a page saw of itself: stretches in which it could not answer, and where its script failed.
func (h *hub) healthRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /health", func(w http.ResponseWriter, r *http.Request) {
		var b struct {
			Where  string   `json:"where"`
			Slow   []int    `json:"slow"`
			Errors []string `json:"errors"`
			Opened []string `json:"opened"`
		}
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&b) != nil || b.Where != "page" && b.Where != "bar" {
			http.Error(w, "bad request", 400)
			return
		}
		for _, ms := range b.Slow[:min(len(b.Slow), 50)] {
			vitals.Took(b.Where+".stall", time.Duration(min(max(ms, 0), 600000))*time.Millisecond)
		}
		for _, e := range b.Errors[:min(len(b.Errors), 10)] {
			vitals.Failed(b.Where + ":" + e)
		}
		countOpened(b.Opened)
		w.WriteHeader(204)
	})
}

// saveHealth writes what was seen, unless the person has switched the record off.
func (h *hub) saveHealth() { vitals.Save(healthPath(), h.keeps("health")) }

// timed runs one action and notes how long it took, and that it failed when it did.
func timed(a action, h *hub, name string) error {
	began := time.Now()
	err := a.do(h, name)
	if i := slices.IndexFunc(actions, func(x action) bool { return x.id == a.id }); i >= 0 { // an id from the code, never a name
		vitals.Took("do."+a.id, time.Since(began))
		if err != nil {
			vitals.Failed("do." + a.id)
		}
	}
	return err
}

// faulted writes down, at once, that Duskgrass is about to stop because it cannot run.
func faulted() {
	vitals.Failed("fail")
	vitals.Save(healthPath(), !readSettings().NoHealth)
}
