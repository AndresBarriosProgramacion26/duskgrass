//go:build windows

package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"slices"

	"field/carry"
	"field/changes"
	"field/learn"
	"field/missed"
	"field/plug"
	"field/study"
	"field/vitals"
	"field/yes"
)

// keptRecord is one thing Duskgrass writes down about the person. Its id is also its name in POST /set.
type keptRecord struct {
	id     string
	off    func(*settings) *bool // the switch in settings; on is the default
	forget func(*hub, string) (yes.Question, func() error, error)
}

// The one table of what is kept about the person. Something new that is kept gets a line here.
var keptRecords = []keptRecord{
	{"learn", func(s *settings) *bool { return &s.NoLearn }, forgetLearnedPlan},        // data\learned.json, log.jsonl
	{"year", func(s *settings) *bool { return &s.NoYear }, forgetYearPlan},             // data\year.json
	{"slowed", func(s *settings) *bool { return &s.NoSlowed }, forgetPastPlan},         // data\earlier.json
	{"changed", func(s *settings) *bool { return &s.NoChanged }, forgetChangesPlan},    // data\changes.json
	{"misses", func(s *settings) *bool { return &s.NoMisses }, forgetMissedPlan},       // data\me\couldnt.json
	{"waiting", func(s *settings) *bool { return &s.NoWaiting }, forgetWaitingPlan},    // data\me\flow.json
	{"study", func(s *settings) *bool { return &s.NoStudy }, forgetStudyPlan},          // data\me\study.json
	{"health", func(s *settings) *bool { return &s.NoHealth }, forgetHealthPlan},       // data\health.json
	{"spent", func(s *settings) *bool { return &s.NoSpent }, forgetSpentPlan},          // data\ai-spent.json
	{"history", func(s *settings) *bool { return &s.NoHistory }, forgetHistoryPlan},    // data\history, data\kept
	{"versions", func(s *settings) *bool { return &s.NoVersions }, forgetVersionsPlan}, // data\versions
	// data\ai-spent.json
	{"library", func(s *settings) *bool { return &s.NoLibrary }, forgetLibraryPlan}, // data\me\library.json
	{"tests", func(s *settings) *bool { return &s.NoTests }, forgetTestsPlan},       // data\me\corrections.jsonl
}

func keptBy(id string) (keptRecord, bool) {
	i := slices.IndexFunc(keptRecords, func(r keptRecord) bool { return r.id == id })
	if i < 0 {
		return keptRecord{}, false
	}
	return keptRecords[i], true
}

// keeps says whether the person has this record switched on.
func (h *hub) keeps(id string) bool {
	r, ok := keptBy(id)
	h.mu.Lock()
	defer h.mu.Unlock()
	return ok && !*r.off(&h.set)
}

// keep switches one record on or off. What is already written stays until it is cleared.
func (h *hub) keep(r keptRecord, on bool) error {
	h.mu.Lock()
	*r.off(&h.set) = !on
	s := h.set
	h.mu.Unlock()
	h.poke()
	h.copyFiles()
	return s.save()
}

// andSetAside makes clearing a record reach what a restore set aside too, which still holds it.
func andSetAside(clear func() error) func() error {
	return func() error {
		if err := carry.Forget(carriedDir()); err != nil {
			return err
		}
		return clear()
	}
}

// askForget asks, and on a yes clears one record.
func (h *hub) askForget(r keptRecord) error {
	q, run, err := r.forget(h, "")
	if err == nil {
		_, err = questions.Ask(q, run)
	}
	return err
}

func (h *hub) keptRoutes(mux *http.ServeMux, hidden func(http.ResponseWriter) bool, give func(http.ResponseWriter, any, error)) {
	mux.HandleFunc("POST /kept/clear", func(w http.ResponseWriter, r *http.Request) {
		if hidden(w) {
			return
		}
		var b body
		json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&b)
		k, ok := keptBy(b.Name)
		if !ok {
			http.Error(w, "bad request", 400)
			return
		}
		err := h.askForget(k)
		give(w, map[string]any{"asked": err == nil}, err)
	})
}

var (
	errChangesOff = errors.New("Noting what changes is switched off in Settings")
	errMissesOff  = errors.New("The list of snags and misses is switched off in Settings")
	errWaitingOff = errors.New("Keeping what waits is switched off in Settings")
)

func forgetLearnedPlan(*hub, string) (yes.Question, func() error, error) {
	return yes.Question{Title: "Forget everything it has learned?", Lines: []string{"The words it learned, the jobs you saved, the offers you turned down and the list of what was done are removed from this PC"}, Yes: "Forget it all", Grave: true},
		andSetAside(func() error { return learn.Clear(learnedPath(), doneLists()...) }), nil
}

func forgetChangesPlan(*hub, string) (yes.Question, func() error, error) {
	return yes.Question{Title: "Forget what changed on this PC?", Lines: []string{"The list of changes and the last look at the PC's setup are removed"}, Yes: "Forget it", Grave: true},
		andSetAside(func() error { return changes.Forget(changesPath()) }), nil
}

func forgetMissedPlan(*hub, string) (yes.Question, func() error, error) {
	return yes.Question{Title: "Clear the list of snags and misses?", Lines: []string{"Every snag and request on it is removed from this PC"}, Yes: "Clear it", Grave: true},
		andSetAside(func() error { return missed.Clear(missedPath()) }), nil
}

func forgetHealthPlan(*hub, string) (yes.Question, func() error, error) {
	return yes.Question{Title: "Clear the timings and errors?", Lines: []string{"The record of how long things took, which pages were used and what went wrong is removed from this PC"}, Yes: "Clear it", Grave: true},
		andSetAside(func() error {
			os.Remove(lastSharedPath())
			return vitals.Clear(healthPath())
		}), nil
}

func studyPath() string { return filepath.Join(data("me"), "study"+apart+".json") }

var errStudyOff = errors.New("Keeping study progress is switched off in Settings")

// studyTools are what an AI that plugged in teaches with.
func (h *hub) studyTools() []plug.Tool {
	return study.Tools(studyPath, func() error {
		if !h.keeps("study") {
			return errStudyOff
		}
		return nil
	})
}

func forgetStudyPlan(*hub, string) (yes.Question, func() error, error) {
	return yes.Question{Title: "Forget your study progress?", Lines: []string{"Every topic, level and date for asking again is removed from this PC"}, Yes: "Forget it", Grave: true},
		andSetAside(func() error { return study.Clear(studyPath()) }), nil
}

func forgetWaitingPlan(h *hub, _ string) (yes.Question, func() error, error) {
	return yes.Question{Title: "Forget your reminders and what waits?", Lines: []string{"Every reminder, what you marked as done or for later, and a time now running are removed from this PC"}, Yes: "Forget it all", Grave: true},
		andSetAside(func() error {
			defer h.poke()
			return flows().Clear()
		}), nil
}
