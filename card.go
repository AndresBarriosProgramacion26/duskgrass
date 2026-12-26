//go:build windows

package main

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"field/me"
)

/* The card of one area: what changed in its notes, what was open and its newest files. The day's needs and dates the page
   already has. Questions on it are answered from the notes by the AI on this PC. All of it only reads. */

const roomForNotes = 16384 // of the model's memory; the pages of one answer have to fit

func profile() me.Profile {
	p, err := me.Load(data("me"))
	if err != nil {
		return me.Profile{}
	}
	return p
}

type areaName struct {
	ID    string   `json:"id"`
	Name  string   `json:"name"`
	Words []string `json:"words"`
	Day   []string `json:"day"`
	Last  bool     `json:"last,omitempty"` // where the person was last
}

func areaNames() []areaName {
	l, last := []areaName{}, ""
	withHistory(func(h *me.History) bool { last = h.Now; return false })
	for _, a := range profile().Areas {
		l = append(l, areaName{a.ID, a.Name, a.Words, a.DayAreas, a.ID == last})
	}
	return l
}

type areaFile struct {
	Name string `json:"name"`
	Path string `json:"path"`
	Time int64  `json:"time"`
}
type lastPlace struct {
	Title string `json:"title"`
	App   string `json:"app"`
	ID    string `json:"id,omitempty"` // still open: the window to go to
	Start string `json:"start,omitempty"`
}
type card struct {
	ID      string      `json:"id"`
	Since   int64       `json:"since"`
	Notes   bool        `json:"notes"` // its notes can be read right now
	Changed []me.Page   `json:"changed"`
	Places  []lastPlace `json:"places"`
	Files   []areaFile  `json:"files"`
	Mode    string      `json:"mode"`
	Links   []me.Link   `json:"links"`
}

var history struct {
	sync.Mutex
	*me.History
}

// withHistory reads the file once and saves it when f changed something.
func withHistory(f func(*me.History) bool) {
	history.Lock()
	defer history.Unlock()
	if history.History == nil {
		history.History = me.ReadHistory(data("me"), time.Now())
	}
	if f(history.History) && apart == "" {
		history.Save()
	}
}

var keepFrom atomic.Int64 // after coming back the programs need a moment to open

// keepPlaces writes down the open windows for the area the person is in. The caller holds them already.
func keepPlaces(l []Win) {
	if s := flows().Now(); s != nil && s.Kind == "game" || playing() || time.Now().Unix() < keepFrom.Load() { // a game is not where the work was left
		return
	}
	kept := make([]me.Window, 0, len(l))
	for _, w := range l {
		kept = append(kept, me.Window{Title: w.Title, App: w.App})
	}
	slices.SortStableFunc(kept, func(a, b me.Window) int { return strings.Compare(a.App+a.Title, b.App+b.Title) }) // not a change when only the front window is another
	withHistory(func(h *me.History) bool { return h.Keep(kept, time.Now()) })
}

func areaNotes(a *me.Area) (string, []me.Page) {
	root := notesFolder(cloudDrive(drives()))
	return root, me.Pages(root, a)
}

func (h *hub) card(id string) (*card, error) {
	a := profile().Area(id)
	if a == nil {
		return nil, errUnknown
	}
	c := &card{ID: a.ID, Changed: []me.Page{}, Places: []lastPlace{}, Links: a.Links, Files: newest(a.Folders, 5)}
	if slices.ContainsFunc(modes(), func(m Mode) bool { return m.Name == a.Mode }) {
		c.Mode = a.Mode
	}
	var since time.Time
	var was []me.Window
	withHistory(func(l *me.History) bool {
		was = l.Windows(id) // before this visit begins to write its own
		since = l.Enter(id, time.Now())
		return true
	})
	c.Since = since.UnixMilli()
	root, pages := areaNotes(a)
	c.Notes = root != ""
	if changed := me.Changed(pages, since); len(changed) > 0 {
		c.Changed = changed[:min(6, len(changed))]
	}
	shown.Lock()
	open := slices.Clone(shown.list)
	shown.Unlock()
	names, _ := appCommands()
	for _, w := range was {
		p := lastPlace{Title: w.Title, App: w.App}
		for _, o := range open {
			if o.Title == w.Title && o.App == w.App {
				p.ID = o.ID
			}
		}
		if p.ID == "" {
			p.Start = startName(cmp.Or(w.App, w.Title), names) // an app from the Store: its title says which
		}
		if c.Places = append(c.Places, p); len(c.Places) == 6 {
			break
		}
	}
	return c, nil
}

// startName is the name to open a program by: the one in the modes' settings, or its own when it is installed.
func startName(app string, names []string) string {
	if app == "" || app == "Files" { // a folder window; which folder isn't known
		return ""
	}
	for _, n := range names {
		if strings.Contains(strings.ToLower(app), strings.ToLower(n)) {
			return n
		}
	}
	for _, a := range installedApps() {
		if strings.EqualFold(a.name, app) {
			return a.name
		}
	}
	return ""
}

// newest looks through the area's folders, not deeper than two levels and not longer than a moment.
func newest(folders []string, most int) []areaFile {
	l, end := []areaFile{}, time.Now().Add(400*time.Millisecond)
	for _, f := range folders {
		root := filepath.Clean(f)
		if !filepath.IsAbs(root) {
			continue
		}
		filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if time.Now().After(end) {
				return filepath.SkipAll
			}
			if err != nil {
				return nil
			}
			name := d.Name()
			if d.IsDir() {
				if rel, _ := filepath.Rel(root, p); p != root && (strings.HasPrefix(name, ".") || name == "node_modules" || strings.Count(rel, `\`) >= 2) {
					return filepath.SkipDir
				}
				return nil
			}
			if i, err := d.Info(); err == nil && d.Type().IsRegular() && !strings.HasPrefix(name, ".") && !strings.HasPrefix(name, "~") && !strings.EqualFold(name, "desktop.ini") {
				l = append(l, areaFile{name, p, i.ModTime().UnixMilli()})
			}
			return nil
		})
	}
	slices.SortFunc(l, func(a, b areaFile) int { return int(min(1, max(-1, b.Time-a.Time))) })
	return l[:min(most, len(l))]
}

// ownFiles are the kinds that open from an area: what a download may open, and the other documents, pictures and sound
// people keep. The list is of what is let through, because no list of what could run is ever complete.
var ownFiles = append(slices.Clone(openable), ".doc", ".xls", ".ppt", ".rtf", ".odt", ".ods", ".odp", ".bmp", ".tif", ".tiff", ".heic", ".avif", ".ogg", ".opus", ".aac", ".log", ".json", ".epub", ".psd")

// openAreaFile opens a file only when it lies in a folder of the profile. Any other kind than ownFiles is shown in its
// folder, so that nothing runs from here.
func openAreaFile(path string) error {
	path = filepath.Clean(path)
	for _, a := range profile().Areas {
		for _, f := range a.Folders {
			if rel, err := filepath.Rel(filepath.Clean(f), path); err == nil && filepath.IsAbs(path) && rel != ".." && !strings.HasPrefix(rel, `..\`) {
				if i, err := os.Stat(path); err != nil || i.IsDir() {
					return errors.New("That file is not there any more")
				}
				if !slices.Contains(ownFiles, strings.ToLower(filepath.Ext(path))) {
					return reveal(path)
				}
				return open(path)
			}
		}
	}
	return errUnknown
}

/* ---------- questions ---------- */

type told struct {
	Found  bool      `json:"found"`
	Answer string    `json:"answer"`
	Page   *me.Page  `json:"page"`  // where the answer is from
	Pages  []me.Page `json:"pages"` // when there is none that can be shown: where to look
	Why    string    `json:"why"`
}

var earlier struct {
	sync.Mutex
	area  string
	at    time.Time
	turns []me.Turn
}

func (h *hub) askNotes(ctx context.Context, id, q string) (*told, error) {
	a := profile().Area(id)
	if q = strings.TrimSpace(q); a == nil || q == "" || len(q) > 2000 {
		return nil, errUnknown
	}
	root, pages := areaNotes(a)
	if root == "" {
		return nil, errors.New("Your notes can't be reached right now")
	}
	return answerFrom(ctx, id, pages, q)
}

// answerFrom asks the AI on this PC about these pages. What is asked next under the same key goes on from here.
func answerFrom(ctx context.Context, id string, pages []me.Page, q string) (*told, error) {
	if len(pages) == 0 {
		return nil, errors.New("There are no notes here yet")
	}
	look := func(l []me.Page, why string) *told { return &told{Pages: l[:min(3, len(l))], Why: why} }
	byWords := me.Match(pages, q)
	if playing() {
		return look(byWords, "The AI waits while a game has the screen"), nil
	}
	ctx, stop := context.WithTimeout(ctx, 90*time.Second)
	defer stop()
	m, err := model(ctx)
	if err != nil {
		return look(byWords, err.Error()), nil
	}
	earlier.Lock()
	if earlier.area != id || time.Since(earlier.at) > 10*time.Minute {
		earlier.area, earlier.turns = id, nil
	}
	turns := slices.Clone(earlier.turns)
	earlier.Unlock()

	system, user, schema := me.Choose(pages, turns, q)
	said, err := chat(ctx, m, system, user, schema, roomForNotes)
	if err != nil {
		return look(byWords, err.Error()), nil
	}
	chosen := me.Chosen(pages, said, q)
	if len(chosen) == 0 {
		return look(nil, "Your notes don't say"), nil
	}
	system, user, schema = me.Ask(chosen, turns, q)
	if said, err = chat(ctx, m, system, user, schema, roomForNotes); err != nil {
		return look(chosen, err.Error()), nil
	}
	var r me.Reply
	if json.Unmarshal([]byte(said), &r) != nil {
		return look(chosen, "The AI's answer could not be read"), nil
	}
	if !r.Found {
		return look(chosen, "Your notes don't say"), nil
	}
	p := me.Check(chosen, r, q)
	if p == nil { // once more, with what was wrong
		again := user + "\n\nYour last quote was not in the notes word for word, or the answer named a number that is not there. Copy the quote exactly from one note, in one piece."
		var second me.Reply
		if said, err = chat(ctx, m, system, again, schema, roomForNotes); err == nil && json.Unmarshal([]byte(said), &second) == nil && second.Found {
			r = second
			p = me.Check(chosen, r, q)
		}
	}
	if p == nil {
		return look(chosen, "No answer could be confirmed. These pages are the closest"), nil
	}
	earlier.Lock()
	if earlier.area == id {
		earlier.at, earlier.turns = time.Now(), append(turns[max(0, len(turns)-2):], me.Turn{Question: q, Answer: r.Answer})
	}
	earlier.Unlock()
	return &told{Found: true, Answer: r.Answer, Page: p}, nil
}
