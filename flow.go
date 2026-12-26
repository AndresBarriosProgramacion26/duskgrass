//go:build windows

package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"golang.org/x/sys/windows"

	"field/flow"
)

/* What waits on the person, their reminders, and one thing for a set time with the work brought back after it.
   The rules are in the package flow; this connects them with the modes, the games and the open windows. */

var flows = sync.OnceValue(func() *flow.Book {
	name := "flow.json"
	if apart != "" { // a test has a list of its own
		name = "flow-test.json"
	}
	return &flow.Book{Path: filepath.Join(mine(), name)}
})

var saidNow struct {
	sync.Mutex
	text string
}

// flowSaid gives, once, what the last action wants to say in its own words.
func flowSaid() string {
	saidNow.Lock()
	defer saidNow.Unlock()
	t := saidNow.text
	saidNow.text = ""
	return t
}

func tell(text string) {
	saidNow.Lock()
	saidNow.text = text
	saidNow.Unlock()
}

func things() (l []flow.Thing) {
	for _, g := range games() {
		l = append(l, flow.Thing{Kind: "game", ID: g.ID, Name: g.Name})
	}
	for _, a := range profile().Areas {
		l = append(l, flow.Thing{Kind: "area", ID: a.ID, Name: a.Name, Words: a.Words})
	}
	for _, m := range modes() {
		l = append(l, flow.Thing{Kind: "mode", ID: m.Name, Name: m.Name})
	}
	return l
}

func (h *hub) remind(q string) error { return h.remindBy("", q) }

func (h *hub) remindBy(by, q string) error {
	if !h.keeps("waiting") {
		return errWaitingOff
	}
	now := time.Now()
	r, ok, err := flow.Remind(q, now)
	if !ok { // the AI may leave the first words out
		r, ok, err = flow.Remind("remind me "+q, now)
	}
	if !ok {
		return errors.New("I couldn't tell what to remind you of")
	}
	if err == nil {
		if by != "" {
			r.Text = flow.FromOutside(r.Text)
		}
		err = flows().Add(r, now)
	}
	if err != nil {
		return err
	}
	said := r.Say(now) + ": " + r.Text
	if r.Note != "" {
		said += ". " + r.Note
	} else if r.At.IsZero() { // deciding when is what helps it get done, so say how; nothing more is asked
		said += ". To be reminded, add when, like “at 6” or “tomorrow”"
	}
	tell(said)
	h.poke()
	return nil
}

func nowMode() string {
	for _, m := range modes() {
		if m.On {
			return m.Name
		}
	}
	return ""
}

func (h *hub) session(q string) error {
	_, err := h.beginBy("", q)
	return err
}

// begin starts the thing, and only when that worked writes down what was there before it.
func (h *hub) beginBy(by, q string) (area string, err error) {
	if !h.keeps("waiting") { // what was there before it could not be brought back
		return "", errWaitingOff
	}
	now := time.Now()
	w, until, ok := flow.For(q, things(), now)
	if !ok {
		return "", errors.New("I don't know a game, a mode or an area with that name")
	}
	s := flow.Session{Kind: w.Kind, ID: w.ID, Name: w.Name, From: now, Until: until, Mode: nowMode()}
	shown.Lock()
	for _, o := range shown.list {
		s.Windows = append(s.Windows, flow.Window{Title: o.Title, App: o.App})
	}
	shown.Unlock()
	switch w.Kind {
	case "game":
		s.Name = strings.TrimPrefix(strings.NewReplacer("®", "", "™", "").Replace(w.Name), "Tom Clancy's ")
		if w.ID == "359550" && exists(beside("modes", "ModeExtras.exe")) && !exists(beside("modes", "dry-run.flag")) {
			err = h.doBy(by, "warmup", "")
		} else {
			err = h.doBy(by, "game", w.ID)
		}
	case "mode":
		if w.ID != s.Mode {
			err = h.doBy(by, "mode", w.ID)
		}
	case "area":
		area = w.ID
		if a := profile().Area(w.ID); a != nil && a.Mode != s.Mode && slices.ContainsFunc(modes(), func(m Mode) bool { return m.Name == a.Mode }) {
			err = h.doBy(by, "mode", a.Mode)
		}
	}
	if err != nil {
		return "", err
	}
	if err = flows().Begin(s, now); err != nil {
		return "", errors.New(s.Name + " is starting, but its time could not be written down")
	}
	tell(s.Name + " until " + flow.Clock(until, now))
	h.poke()
	return area, nil
}

// comeBack puts the mode from before the session back and opens the programs from then that are closed now.
func (h *hub) comeBack() error {
	keepFrom.Store(time.Now().Add(time.Minute).Unix())
	s, err := flows().End(time.Now())
	if err != nil {
		return err
	}
	defer h.poke()
	var did, missing []string
	names, _ := appCommands()
	opens := []string{} // the mode starts these itself
	if s.Mode != "" && s.Mode != nowMode() {
		if h.do("mode", s.Mode) == nil {
			did = append(did, s.Mode+" mode")
			for _, m := range modes() {
				if m.Name == s.Mode {
					opens = strings.Split(m.About, ", ")
				}
			}
		} else {
			missing = append(missing, s.Mode+" mode")
		}
	}
	now := openWindows2()
	front := ""
	for _, w := range s.Windows {
		if w.App == "Files" { // a folder window; which folder isn't known
			continue
		}
		titled := w.App == ""
		if titled { // an app from the Store: its title says which
			w.App = w.Title
		}
		same := func(o Win) bool { return o.App == w.App || o.App == "" && o.Title == w.App }
		if i := slices.IndexFunc(now, same); i >= 0 {
			if front == "" {
				front = now[i].ID
				if k := slices.IndexFunc(now, func(o Win) bool { return same(o) && o.Title == w.Title }); k >= 0 {
					front = now[k].ID
				}
			}
			continue
		}
		start := startName(w.App, names)
		if start == "" && titled { // only a title that names no program: there is nothing to look for
			continue
		} else if start == "" {
			start = w.App // a part of the name can still be enough
		}
		if slices.Contains(did, start) || slices.Contains(missing, w.App) || slices.Contains(opens, start) {
			continue
		}
		if h.do("app", start) == nil {
			did = append(did, start)
		} else {
			missing = append(missing, w.App)
		}
	}
	if front != "" && len(did) == 0 {
		h.do("window", front)
	}
	text := "Everything from before is still open"
	if len(did) > 0 {
		text = "Coming back: " + strings.Join(did, ", ")
	}
	if len(missing) > 0 {
		text += ". Not found: " + strings.Join(missing, ", ")
	}
	tell(text)
	return nil
}

func openWindows2() []Win { // as last listed for the page and the bar
	shown.Lock()
	defer shown.Unlock()
	return slices.Clone(shown.list)
}

// ring plays Windows' own soft sound when something has come up since last. A reminder waits for the end of a full-screen
// game, the end of a session does not.
func (h *hub) ring(last *time.Time) {
	now := time.Now()
	n := flows().Rings(*last, now)
	if n > 0 && flows().Now() == nil && playing() {
		return
	}
	*last = now
	if n > 0 {
		if apart == "" {
			chime(0x40, "A reminder is due. It is under what waits")
		}
		h.poke()
	}
}

func laterTime(name string, now time.Time) (time.Time, error) {
	at := func(add, hour int) time.Time {
		return time.Date(now.Year(), now.Month(), now.Day()+add, hour, 0, 0, 0, now.Location())
	}
	switch name {
	case "hour":
		return now.Add(time.Hour).Truncate(time.Minute), nil
	case "evening":
		if t := at(0, 18); t.After(now) {
			return t, nil
		}
		return at(1, 18), nil
	case "tomorrow":
		return at(1, 9), nil
	}
	return now, errUnknown
}

func (h *hub) flowRoutes(mux *http.ServeMux, hidden func(http.ResponseWriter) bool, give func(http.ResponseWriter, any, error)) {
	mux.HandleFunc("GET /flow/waiting", func(w http.ResponseWriter, r *http.Request) {
		if hidden(w) {
			return
		}
		extra := cameUp()
		if n := network(); n != nil {
			for _, a := range n.Accounts {
				if a.Status == "needs_you" {
					extra = append(extra, flow.Item{Kind: "account", Title: a.Name, Note: a.Note, Area: "network"})
				}
			}
		}
		boot := time.Now().Add(-windows.DurationSinceBoot())
		l, err := flows().Waiting(withCalendars(day(cloudDrive(drives()))), boot, extra, time.Now())
		give(w, l, err)
	})
	// what a sentence would do, while it is typed; nothing happens yet
	mux.HandleFunc("GET /flow/said", func(w http.ResponseWriter, r *http.Request) {
		q, now := r.URL.Query().Get("q"), time.Now()
		out := map[string]string{}
		if x, ok, err := flow.Remind(q, now); ok {
			out = map[string]string{"kind": "remind", "name": x.Text, "note": x.Say(now)}
			if x.Note != "" {
				out["note"] += ". " + x.Note
			}
			if err != nil {
				out["note"] = err.Error()
			}
		} else if t, until, ok := flow.For(q, things(), now); ok {
			out = map[string]string{"kind": "session", "name": t.Name, "note": "Until " + flow.Clock(until, now)}
		}
		give(w, out, nil)
	})
	mux.HandleFunc("POST /flow/do", func(w http.ResponseWriter, r *http.Request) {
		var b struct{ What, ID, Name string }
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&b) != nil {
			http.Error(w, "bad request", 400)
			return
		}
		now, area := time.Now(), ""
		var err error
		flowSaid()
		switch b.What {
		case "remind":
			err = h.do("remind", b.Name)
		case "session":
			area, err = h.beginBy("", b.Name)
		case "done":
			text := waitingTitle(b.ID, now)
			if err = flows().Done(b.ID, now); err == nil && text != "" {
				h.finished(b.ID, text) // when the year can't take it, it is still done
			}
		case "undo":
			if err = flows().Undo(b.ID, now); err == nil {
				notFinished(b.ID)
			}
		case "later":
			var t time.Time
			if t, err = laterTime(b.Name, now); err == nil {
				if err = flows().Later(b.ID, t, now); err == nil {
					tell("Back " + flow.Clock(t, now))
				}
			}
		case "more":
			var t time.Time
			d, ok := flow.Long(b.Name)
			if !ok || d > 16*time.Hour {
				err = errUnknown
			} else if t, err = flows().More(d, now); err == nil {
				tell("Until " + flow.Clock(t, now))
			}
		case "back":
			err = h.comeBack()
		case "end":
			_, err = flows().End(now)
		default:
			err = errUnknown
		}
		if err == nil {
			h.poke()
		}
		give(w, map[string]string{"say": flowSaid(), "area": area}, err)
	})
}
