//go:build windows

package main

// A correction can be kept as a test: the words and what was done wrongly, on this PC and only after a yes. Until then
// it is held in memory, and "go run ./test/toolcalls -kept <file>" replays what was kept.

import (
	"encoding/json"
	"errors"
	"net/http"
	"path/filepath"
	"strconv"
	"sync"
	"time"

	"field/chain"
	"field/correct"
	"field/yes"
)

func correctionsPath() string { return filepath.Join(mine(), "corrections"+apart+".jsonl") }

var toKeep struct {
	sync.Mutex
	last  int
	cases map[string]correct.Case // offered, not yet kept
}

// offerTest puts a line with "Keep it" on the page. Nothing is written until that is pressed.
func (h *hub) offerTest(c *correct.Case, how string) {
	if c == nil || !h.keeps("tests") {
		return
	}
	n := *c
	n.How = how
	toKeep.Lock()
	toKeep.last++
	id := "t" + strconv.Itoa(toKeep.last)
	if toKeep.cases == nil || len(toKeep.cases) >= 20 {
		toKeep.cases = map[string]correct.Case{}
	}
	toKeep.cases[id] = n
	toKeep.Unlock()
	h.send("keeptest", map[string]string{"id": id, "say": n.Say})
}

func keepTest(id string) error {
	toKeep.Lock()
	defer toKeep.Unlock()
	c, ok := toKeep.cases[id]
	if !ok {
		return errors.New("That is no longer at hand, so nothing was kept")
	}
	if err := correct.Keep(correctionsPath(), c, time.Now()); err != nil {
		return err
	}
	delete(toKeep.cases, id)
	return nil
}

// stepsSaid is the request whose several steps are running, for when one is stopped or taken back.
var stepsSaid struct {
	sync.Mutex
	c *correct.Case
}

func setStepsSaid(c *correct.Case) {
	stepsSaid.Lock()
	defer stepsSaid.Unlock()
	stepsSaid.c = c
}

func theStepsSaid() *correct.Case {
	stepsSaid.Lock()
	defer stepsSaid.Unlock()
	return stepsSaid.c
}

func corrected(q string, before, list []chain.Step) *correct.Case {
	return &correct.Case{Say: q, Before: correct.Steps(before), Wrong: correct.Steps(list)}
}

func forgetTestsPlan(*hub, string) (yes.Question, func() error, error) {
	return yes.Question{Title: "Clear the requests kept as tests?", Lines: []string{"Every request you corrected and kept is removed from this PC"}, Yes: "Clear them", Grave: true},
		andSetAside(func() error { return correct.Clear(correctionsPath()) }), nil
}

func (h *hub) testRoutes(mux *http.ServeMux, hidden func(http.ResponseWriter) bool, give func(http.ResponseWriter, any, error)) {
	mux.HandleFunc("POST /asked/keep", func(w http.ResponseWriter, r *http.Request) {
		if hidden(w) {
			return
		}
		var b struct{ ID string }
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&b) != nil {
			http.Error(w, "bad request", 400)
			return
		}
		give(w, map[string]bool{"ok": true}, keepTest(b.ID))
	})
}
