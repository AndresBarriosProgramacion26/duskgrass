//go:build windows

package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"field/me"
	"field/tidy"
	"field/yes"
)

/* The knowledge base on a page of its own: find, read, ask, add and tidy. Finding, reading and asking use the copy on
   this PC and the AI on it, so nothing of a note leaves the PC. Adding goes the way every note goes. Tidying changes the
   page on the server that keeps the notes, only after a yes, and only when server.json says where they are there. */

const mostListed = 40

type knowledge struct {
	Notes    bool      `json:"notes"` // they can be read right now
	Total    int       `json:"total"`
	Pages    []me.Page `json:"pages"`     // what was found, or else what changed last
	Unsure   []me.Page `json:"unchecked"` // not marked as checked yet
	Upkeep   me.Upkeep `json:"upkeep"`
	Capture  bool      `json:"capture"` // a note can be added
	Question bool      `json:"ask"`     // there is something to ask about
}

type wikiPage struct {
	Page   *me.Page `json:"page"`
	Text   string   `json:"text"`
	Check  bool     `json:"check"` // can be marked as checked
	Retire bool     `json:"retire"`
}

func knowledgeRoot() string { return notesFolder(cloudDrive(drives())) }

// readKnowledge is the page, or with a topic only the notes of that folder.
func readKnowledge(q, topic string) knowledge {
	root := knowledgeRoot()
	k := knowledge{Notes: root != "", Pages: []me.Page{}, Unsure: []me.Page{}, Upkeep: me.Upkeep{Findings: []me.Finding{}}, Capture: exists(beside("capture", "Capture.exe"))}
	pages := me.Wiki(root)
	k.Total, k.Question = len(pages), len(pages) > 0
	found := pages
	if topic != "" {
		found = slices.DeleteFunc(slices.Clone(pages), func(p me.Page) bool { f, _, _ := strings.Cut(p.ID, "/"); return f != topic })
	}
	if q = strings.TrimSpace(q); q != "" {
		found = me.Match(found, q)
	}
	k.Pages = append(k.Pages, found[:min(mostListed, len(found))]...)
	if q != "" { // only the search is drawn again while typing
		return k
	}
	for _, p := range pages {
		if p.Status != "verified" && len(k.Unsure) < mostListed {
			k.Unsure = append(k.Unsure, p)
		}
	}
	k.Upkeep = me.ToTidy(root)
	return k
}

// canChange says whether this page may be changed on the server from here.
func canChange(id string) bool {
	folder, _, _ := strings.Cut(id, "/")
	s := serverSet()
	return s.Host != "" && s.Notes != "" && !slices.ContainsFunc(profile().Fixed, func(f string) bool { return strings.EqualFold(f, folder) })
}

func (h *hub) askKnowledge(ctx context.Context, q string) (*told, error) {
	if q = strings.TrimSpace(q); q == "" || len(q) > 2000 {
		return nil, errUnknown
	}
	root := knowledgeRoot()
	if root == "" {
		return nil, errors.New("Your notes can't be reached right now")
	}
	return answerFrom(ctx, "knowledge base", me.Wiki(root), q)
}

// tidyPlan asks before one page is changed on the server.
func tidyPlan(what string) func(*hub, string) (yes.Question, func() error, error) {
	return func(_ *hub, id string) (yes.Question, func() error, error) {
		var q yes.Question
		root := knowledgeRoot()
		p := me.OpenWiki(root, id)
		if p == nil || !canChange(id) {
			return q, nil, errors.New("That page can't be changed from here")
		}
		seen, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(id)+".md"))
		if err != nil {
			return q, nil, errors.New("That page can't be read right now")
		}
		set := serverSet()
		script, err := tidy.Script(what, set.Notes, id, seen, time.Now().Format(time.DateOnly))
		if err != nil {
			return q, nil, err
		}
		if what == tidy.Checked {
			q = yes.Question{Title: "Mark “" + p.Title + "” as checked?", Yes: "It is right", Lines: []string{
				"You are saying that what it says is true today",
				"It changes on your server. The copy on this PC follows within half an hour"}}
		} else {
			q = yes.Question{Title: "Retire “" + p.Title + "”?", Yes: "Retire it", Lines: []string{
				"It moves on your server to the retired pages. Nothing is deleted, and the history there keeps every version",
				"Links to it from other notes are not changed",
				"The copy on this PC follows within half an hour"}}
		}
		q.Done = "Done. The copy here follows within half an hour"
		return q, func() error {
			out, err := sshRun(set, script, 30*time.Second)
			if done := tidy.Read(out); done == nil || err == nil {
				return done
			}
			return err
		}, nil
	}
}

func (h *hub) knowledgeRoutes(mux *http.ServeMux, hidden func(http.ResponseWriter) bool, give func(http.ResponseWriter, any, error)) {
	mux.HandleFunc("GET /kb", func(w http.ResponseWriter, r *http.Request) {
		if !hidden(w) {
			give(w, readKnowledge(r.URL.Query().Get("q"), r.URL.Query().Get("in")), nil)
		}
	})
	mux.HandleFunc("GET /kb/map", func(w http.ResponseWriter, r *http.Request) {
		if hidden(w) {
			return
		}
		if g := me.Map(knowledgeRoot()); g.Rev != "" && g.Rev == r.URL.Query().Get("rev") {
			w.WriteHeader(http.StatusNoContent)
		} else {
			give(w, g, nil)
		}
	})
	mux.HandleFunc("GET /kb/page", func(w http.ResponseWriter, r *http.Request) {
		if hidden(w) {
			return
		}
		id := r.URL.Query().Get("id")
		p := me.OpenWiki(knowledgeRoot(), id)
		if p == nil {
			http.Error(w, "That page is not there any more", 422)
			return
		}
		can := canChange(id)
		give(w, wikiPage{p, p.Text, can && p.Status != "verified", can}, nil)
	})
	mux.HandleFunc("POST /kb/ask", func(w http.ResponseWriter, r *http.Request) {
		if hidden(w) {
			return
		}
		var b body
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&b) != nil {
			http.Error(w, "bad request", 400)
			return
		}
		a, err := h.askKnowledge(r.Context(), b.Name)
		give(w, a, err)
	})
}
