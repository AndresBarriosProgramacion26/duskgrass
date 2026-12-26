//go:build windows

package main

import (
	"encoding/json"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"field/details"
	"field/shelf"
	"field/yes"

	"golang.org/x/sys/windows/registry"
)

/* The Library page: the games Steam has here and the installed programs, on one page. Launchers' files are only read, nothing
   of a game is opened, and hiding something only leaves it off the page. Kept in data\me\library.json. */

var library = sync.OnceValue(func() *shelf.Book { return &shelf.Book{Path: filepath.Join(mine(), "library"+apart+".json")} })

type libraryGame struct {
	Game
	Cover bool `json:"cover,omitempty"`
}

func steamPath() string {
	return filepath.FromSlash(regStr(registry.CURRENT_USER, `Software\Valve\Steam`, "SteamPath"))
}

func (h *hub) libraryRoutes(mux *http.ServeMux, hidden func(http.ResponseWriter) bool, give func(http.ResponseWriter, any, error)) {
	mux.HandleFunc("GET /library", func(w http.ResponseWriter, r *http.Request) {
		if hidden(w) {
			return
		}
		steam, list, taken := steamPath(), []libraryGame{}, map[string]bool{}
		for _, g := range games() {
			_, cover := shelf.Cover(steam, g.ID)
			list = append(list, libraryGame{g, cover})
			taken[strings.ToLower(plainName(g.Name))] = true
		}
		apps := slices.DeleteFunc(installedNames(), func(n string) bool { return taken[strings.ToLower(plainName(n))] }) // a game also stands in the Start menu
		kept := library().Read()
		give(w, map[string]any{"games": list, "apps": apps, "hidden": kept.Hidden, "opened": kept.Opened, "filled": kept.Filled}, nil)
	})
	mux.HandleFunc("GET /library/cover", func(w http.ResponseWriter, r *http.Request) {
		if hidden(w) {
			return
		}
		p, ok := shelf.Cover(steamPath(), r.URL.Query().Get("id"))
		if !ok {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		w.Header().Set("Content-Type", "image/jpeg")
		w.Header().Set("Cache-Control", "private, max-age=600")
		http.ServeFile(w, r, p)
	})
	mux.HandleFunc("POST /library", func(w http.ResponseWriter, r *http.Request) {
		if hidden(w) {
			return
		}
		var b struct{ What, Key string }
		json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&b)
		var err error
		switch b.What {
		case "hide":
			err = library().Hide(b.Key)
		case "show":
			err = library().Show(b.Key)
		case "fill": // the values are asked for on POST /details, which gives nothing while the switch is off
			err = library().Fill(b.Key)
		case "unfill":
			if err = library().Unfill(b.Key); err == nil {
				if id, ok := strings.CutPrefix(b.Key, "game:"); ok {
					h.lookups().Drop(details.Item{Kind: "game", Have: map[string]string{"steam": id}})
				}
			}
		case "opened":
			if h.keeps("library") {
				err = library().Opened(b.Key, time.Now().Unix())
			}
		default:
			http.Error(w, "bad request", 400)
			return
		}
		give(w, map[string]any{}, err)
	})
}

func forgetLibraryPlan(*hub, string) (yes.Question, func() error, error) {
	return yes.Question{Title: "Forget what you opened from the Library?", Lines: []string{"The times are removed from this PC. What you hid stays hidden"}, Yes: "Forget it", Grave: true},
		func() error { return library().ForgetOpened() }, nil
}
