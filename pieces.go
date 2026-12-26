//go:build windows

package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"slices"

	"field/addon"
	"field/part"
	"field/yes"
)

/* Parts that are Duskgrass's own code. Each lives in one file that plugs itself in, so it is added by adding that file and
   removed by taking it away, and the files in the middle stay as they are. Every part, of this kind or another, is listed
   and switched here (package part has the rules). */

// piece is one such part.
type piece struct {
	part.Part
	actions func() []action
	routes  func(h *hub, handle func(string, http.HandlerFunc), hidden func(http.ResponseWriter) bool, give func(http.ResponseWriter, any, error))
	start   func()        // runs for as long as Duskgrass does
	turned  func(on bool) // the person switched it, so it lets go at once or takes up again
}

var pieces []piece

// plugIn is called from the part's own file, as: var _ = plugIn(piece{...})
func plugIn(p piece) bool {
	pieces = append(pieces, p)
	return true
}

var errOff = errors.New("That part is switched off, in Settings")

func partOn(id string) bool { return part.On(mine(), id) }

// pieceActions is what the plugged-in parts add to the one list of actions. A part that is off refuses all of them.
func pieceActions() (l []action) {
	for _, p := range pieces {
		if p.actions == nil {
			continue
		}
		for _, a := range p.actions() {
			if do := a.do; do != nil {
				a.do = func(h *hub, name string) error {
					if !partOn(p.ID) {
						return errOff
					}
					return do(h, name)
				}
			}
			if plan := a.plan; plan != nil {
				a.plan = func(h *hub, name string) (yes.Question, func() error, error) {
					if !partOn(p.ID) {
						return yes.Question{}, nil, errOff
					}
					return plan(h, name)
				}
			}
			l = append(l, a)
		}
	}
	return l
}

func startPieces() {
	for _, p := range pieces {
		if p.start != nil {
			go p.start()
		}
	}
}

// listed is one part as the list gives it.
type listed struct {
	part.Info
	Fixed bool `json:"fixed,omitempty"` // chosen elsewhere, not switched here
}

// allParts is every part there is, with what it says it touches.
func allParts() (l []listed, refused []part.Refused) {
	dir := mine()
	for _, p := range pieces {
		i := listed{Info: p.Info(dir)}
		if p.actions != nil {
			for _, a := range p.actions() {
				level := "runs"
				if a.level == asks {
					level = "asks"
				}
				i.Actions = append(i.Actions, part.Action{ID: a.id, Level: level})
			}
		}
		l = append(l, i)
	}
	for _, p := range behind().Programs {
		i := listed{Info: part.Part{ID: p.ID, Name: p.Heading(), About: p.About, Slot: part.Program, Touches: p.Touches}.Info(dir)}
		for _, a := range p.Abilities {
			i.Actions = append(i.Actions, part.Action{ID: p.ID + "-" + a.ID, Level: a.Level})
		}
		l = append(l, i)
	}
	all, _ := ais()
	taken := all.Own()
	for _, i := range l {
		taken = append(taken, i.ID)
	}
	added, refused := part.Added(dir, taken...) // a file can't take over another part's name or switch
	for _, p := range all.List {
		if !p.Added {
			i := listed{Info: part.Part{ID: p.Name, Name: p.Name, Slot: part.Model, Touches: p.Touches()}.Info(dir), Fixed: true}
			i.On = true
			l = append(l, i)
		}
	}
	for _, p := range added {
		i := listed{Info: p.Info(dir)}
		i.Added = true
		l = append(l, i)
	}
	kept, no := addon.List(dir)
	for _, r := range kept {
		i := listed{Info: r.Part().Info(dir)}
		i.Added = true
		l = append(l, i)
	}
	return l, append(refused, no...)
}

// switchPart turns one part on or off, at once.
func switchPart(id string, on bool) error {
	l, _ := allParts()
	if !slices.ContainsFunc(l, func(p listed) bool { return p.ID == id && !p.Fixed }) {
		return errUnknown
	}
	if err := part.Set(mine(), id, on); err != nil {
		return err
	}
	for _, p := range pieces {
		if p.ID == id && p.turned != nil {
			p.turned(on)
		}
	}
	if !on && keeper != nil && behind().Keeper.Running(id) {
		behind().Keeper.Stop(id) // only what Duskgrass started itself
	}
	return nil
}

func (h *hub) pieceRoutes(mux *http.ServeMux, hidden func(http.ResponseWriter) bool, give func(http.ResponseWriter, any, error)) {
	for _, p := range pieces {
		if p.routes == nil {
			continue
		}
		p.routes(h, func(pattern string, f http.HandlerFunc) {
			mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
				if !partOn(p.ID) {
					http.Error(w, errOff.Error(), 422)
					return
				}
				f(w, r)
			})
		}, hidden, give)
	}
	mux.HandleFunc("GET /parts", func(w http.ResponseWriter, r *http.Request) {
		if !hidden(w) {
			l, refused := allParts()
			give(w, map[string]any{"list": l, "refused": refused}, nil)
		}
	})
	mux.HandleFunc("POST /parts/use", func(w http.ResponseWriter, r *http.Request) {
		var b struct {
			ID string
			On bool
		}
		if hidden(w) {
			return
		}
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&b) != nil {
			http.Error(w, "bad request", 400)
			return
		}
		give(w, map[string]any{}, switchPart(b.ID, b.On))
	})
}

// farOff names the part behind an action when that part may reach beyond this PC. An AI from outside is asked about such
// an action even when it runs at once for the person.
func farOff(action string) (string, bool) {
	if p, _, ok := helperOf(action); ok {
		return p.Heading(), p.Touches.Away()
	}
	for _, p := range pieces {
		if p.actions == nil || !p.Touches.Away() {
			continue
		}
		for _, a := range p.actions() {
			if a.id == action {
				return p.Name, true
			}
		}
	}
	return "", false
}
