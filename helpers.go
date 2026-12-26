//go:build windows

package main

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/sys/windows"

	"field/headless"
	"field/local"
	"field/plug"
	"field/providers"
	"field/yes"
)

/* Programs that run behind Duskgrass, with no window of their own (package headless). Each one's description gives the
   actions here, so a button, the box and an AI do the same things in the same way, and each shows in Duskgrass's look. */

var behind = sync.OnceValue(func() *headless.Manager {
	l, err := headless.Load() // the descriptions are built in, and a test reads every one
	if err != nil {
		l = nil
	}
	keeper = &headless.Own{Not: noGame, Adopt: headless.Together, Prepare: headless.NoWindow, Dial: headless.DialPipe, Entry: openEntry, Drive: driveThere, Pipe: func(name string) string { return headless.PipeName("duskgrass" + apart + "-" + name) }}
	return &headless.Manager{
		Programs: l,
		Keeper:   keeper,
		Prepare:  headless.NoWindow,
		Dial:     headless.DialPipe,
		Off:      func(id string) bool { return !partOn(id) },
		Folders: map[string]func() string{"music": func() string {
			dir, _ := windows.KnownFolderPath(windows.FOLDERID_Music, 0)
			return dir
		}},
	}
})

// noGame keeps a program from starting while a game has the screen.
func noGame() error {
	if playing() {
		return errors.New("That waits while a game has the screen")
	}
	return nil
}

// findLocal finds a model on this PC. When Ollama is what runs it and isn't there, it is started first.
func findLocal(ctx context.Context, own local.Own) (*local.AI, error) {
	a, err := local.Find(ctx, own)
	if own.Kind == providers.OpenAI || own.Address != "" && strings.TrimRight(own.Address, "/") != local.Ollama {
		return a, err
	}
	if errors.Is(err, local.ErrStopped) && behind().Wake(ctx, "ollama") == nil {
		a, err = local.Find(ctx, own)
	}
	if err == nil {
		behind().Keeper.Used("ollama")
	}
	return a, err
}

// entryPath is where a shortcut of the Startup folder is, or empty when there is none.
func entryPath(name string) string {
	for _, root := range []string{os.Getenv("APPDATA"), os.Getenv("ProgramData")} {
		if p := filepath.Join(root, `Microsoft\Windows\Start Menu\Programs\Startup`, name); root != "" && exists(p) {
			return p
		}
	}
	return ""
}

func openEntry(name string) error {
	p := entryPath(name)
	if p == "" {
		return errUnknown
	}
	return open(p)
}

func driveThere(label string) bool { return hasDrive(drives(), label) }

func hasDrive(ds []Drive, label string) bool {
	return slices.ContainsFunc(ds, func(d Drive) bool { return d.Label == label })
}

// Missing is a drive that is set up on this PC but not there now.
type Missing struct {
	Name string `json:"name"`
	Do   string `json:"do"` // the action that brings it
}

func missing(ds []Drive) (l []Missing) {
	for _, p := range behind().Programs {
		if s := p.Start; s != nil && partOn(p.ID) && s.Drive != "" && !hasDrive(ds, s.Drive) && entryPath(s.Entry) != "" {
			l = append(l, Missing{p.Name, p.ID + "-" + p.Abilities[0].ID})
		}
	}
	return l
}

// keeper is made with behind.
var keeper *headless.Own

// tidyBehind stops what has been idle long enough.
func tidyBehind() {
	for range time.Tick(time.Minute) {
		behind()
		keeper.Tidy(context.Background(), time.Now())
	}
}

var changed atomic.Int64 // counts what was done, so that an open page reads again

// stopBehind stops everything that was started, as Duskgrass closes.
func stopBehind() {
	forgetSheet()
	behind()
	keeper.Close()
}

// helperActions is what the descriptions add to the one list of actions.
func helperActions() (l []action) {
	for _, p := range behind().Programs {
		for _, a := range p.Abilities {
			one := action{id: p.ID + "-" + a.ID, words: a.Says, private: true}
			if a.Takes == nil {
				noName[one.id] = true
			}
			switch a.Level {
			case "reads":
				one.do = func(h *hub, _ string) error {
					h.send("page", "program "+one.id)
					return nil
				}
			case "asks":
				one.level = asks
				one.plan = func(h *hub, _ string) (yes.Question, func() error, error) {
					if headless.Where(p) == "" {
						return yes.Question{}, nil, errors.New(p.Name + " is not on this PC")
					}
					return yes.Question{Title: a.Ask.Title, Yes: a.Ask.Yes, Lines: a.Ask.Lines}, func() error { return h.drive(p.ID, a.ID, "") }, nil
				}
			default:
				one.do = func(h *hub, name string) error { return h.drive(p.ID, a.ID, name) }
			}
			l = append(l, one)
		}
	}
	return l
}

func (h *hub) drive(program, ability, name string) error {
	card, err := behind().Do(context.Background(), program, ability, name)
	if err != nil {
		return err
	}
	tell(card.Title)
	h.send("behind", strconv.FormatInt(changed.Add(1), 10))
	return nil
}

// helperRead gives an AI what a reading ability says, after the owner has seen those very lines and said yes.
func helperRead(id string) (plug.Plan, bool) {
	p, a, ok := helperOf(id)
	if !ok || a.Level != "reads" {
		return nil, false
	}
	return plug.Share("Send what "+p.Name+" says?", func(string) ([]string, error) {
		card, err := behind().Do(context.Background(), p.ID, a.ID, "")
		return card.Lines(), err
	}), true
}

func helperOf(id string) (headless.Program, headless.Ability, bool) {
	for _, p := range behind().Programs {
		for _, a := range p.Abilities {
			if p.ID+"-"+a.ID == id {
				return p, a, true
			}
		}
	}
	return headless.Program{}, headless.Ability{}, false
}

func helperRoutes(mux *http.ServeMux, hidden func(http.ResponseWriter) bool, give func(http.ResponseWriter, any, error)) {
	mux.HandleFunc("GET /program", func(w http.ResponseWriter, r *http.Request) {
		if hidden(w) {
			return
		}
		if id := r.URL.Query().Get("do"); id != "" {
			p, a, ok := helperOf(id)
			if !ok || a.Level != "reads" { // looking never changes anything
				give(w, nil, errUnknown)
				return
			}
			card, err := behind().Do(r.Context(), p.ID, a.ID, "")
			give(w, card, err)
			return
		}
		type one struct {
			Name    string `json:"name"`
			About   string `json:"about"`
			Do      string `json:"do"` // what opens its card
			Here    bool   `json:"here"`
			Running bool   `json:"running"` // Duskgrass started it and it runs now
		}
		l := []one{}
		for _, p := range behind().Programs {
			i := slices.IndexFunc(p.Abilities, func(a headless.Ability) bool { return a.Level == "reads" })
			if i >= 0 && partOn(p.ID) {
				l = append(l, one{p.Heading(), p.About, p.ID + "-" + p.Abilities[i].ID, headless.Where(p) != "", behind().Keeper.Running(p.ID)})
			}
		}
		give(w, map[string]any{"list": l}, nil)
	})
}
