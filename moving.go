//go:build windows

package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"golang.org/x/sys/windows"

	"field/browse"
	"field/moving"
	"field/part"
	"field/yes"
)

/* Moving in and moving out. The rules are in package moving. Only the page does this: no AI is offered it. */

var movedIn struct {
	sync.Mutex
	said string
}

func theirFolders() moving.Folders {
	at := func(id *windows.KNOWNFOLDERID) string {
		p, _ := windows.KnownFolderPath(id, 0)
		return p
	}
	// a test is given folders of its own, and never reads the person's
	if d := os.Getenv("FIELD_FROM"); apart != "" {
		if d == "" {
			return moving.Folders{}
		}
		return moving.Folders{Local: filepath.Join(d, "local"), Roaming: filepath.Join(d, "roaming"), Desktop: filepath.Join(d, "desktop"), Favorites: filepath.Join(d, "favourites")}
	}
	return moving.Folders{Local: at(windows.FOLDERID_LocalAppData), Roaming: at(windows.FOLDERID_RoamingAppData), Desktop: at(windows.FOLDERID_Desktop), Favorites: at(windows.FOLDERID_Favorites)}
}

// browserRuns says whether Duskgrass's browser is open: it holds the favourites and would write over what came in.
func browserRuns() bool {
	m, err := windows.OpenMutex(windows.SYNCHRONIZE, false, u16(`Local\DuskgrassBrowser`+apart))
	if err == nil {
		windows.CloseHandle(m)
	}
	return err == nil
}

var errBrowserOpen = errors.New("Close Duskgrass's browser first, then bring them in")

func bringIn(files []string) error {
	if browserRuns() {
		return errBrowserOpen
	}
	favourites := browse.OpenFavourites(filepath.Join(carriedDir(), "browser-favourites.json"))
	l, unread := moving.Gather(files, favourites.Has)
	visits := make([]browse.Visit, len(l))
	for i, x := range l {
		visits[i] = browse.Visit{URL: x.URL, Title: x.Title}
	}
	if err := os.MkdirAll(carriedDir(), 0o700); err != nil {
		return err
	}
	n, err := favourites.Add(visits)
	if err != nil {
		return fmt.Errorf("The favourites could not be saved: %w", err)
	}
	said := fmt.Sprintf("%d new addresses are in the browser's favourites", n)
	if n == 0 {
		said = "There was nothing new to bring in"
	}
	if left := len(l) - n; left > 0 {
		said += fmt.Sprintf(". %d did not fit or could not be kept", left)
	}
	if len(unread) > 0 {
		said += ". Not read: " + strings.Join(unread, ", ")
	}
	movedIn.Lock()
	movedIn.said = said
	movedIn.Unlock()
	return nil
}

func bringInQuestion(from string, files []string) yes.Question {
	lines := slices.Clone(files)
	if len(lines) > 4 {
		lines = append(lines[:3], fmt.Sprintf("and %d more like them", len(files)-3))
	}
	return yes.Question{Title: "Read the bookmarks of " + from + "?", Yes: "Read them", Done: "Brought in",
		Lines: append(lines, "Only the names and addresses are copied into Duskgrass's favourites. Nothing there is changed")}
}

var _ = plugIn(piece{
	Part: part.Part{ID: "moving", Name: "Move in and out", About: "Bring your bookmarks, or leave with what Duskgrass kept in ordinary files", Slot: part.Feature,
		Touches: &part.Touches{Net: []string{"internet"}, Files: []string{"documents:write", "desktop", "appdata"}, Uses: []string{"drive"}, Leaves: []string{"an unlocked export, only if you save it to Google Drive"}}},
	routes: func(h *hub, handle func(string, http.HandlerFunc), hidden func(http.ResponseWriter) bool, give func(http.ResponseWriter, any, error)) {
		handle("GET /moving", func(w http.ResponseWriter, r *http.Request) {
			if hidden(w) {
				return
			}
			type source struct {
				Name  string `json:"name"`
				Files int    `json:"files"`
			}
			found := []source{}
			for _, s := range moving.Find(theirFolders()) {
				found = append(found, source{s.Name, len(s.Files)})
			}
			movedIn.Lock()
			said := movedIn.said
			movedIn.Unlock()
			give(w, map[string]any{"found": found, "places": copyPlaces(), "said": said}, nil)
		})
		handle("POST /moving/in", func(w http.ResponseWriter, r *http.Request) {
			var b struct{ Name, File string }
			if hidden(w) {
				return
			}
			if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&b) != nil {
				http.Error(w, "bad request", 400)
				return
			}
			var files []string
			from := b.Name
			if file := strings.Trim(strings.TrimSpace(b.File), `"`); file != "" {
				if !filepath.IsAbs(file) || strings.HasPrefix(file, `\\`) || !exists(file) {
					give(w, nil, errors.New("That file is not there. Give its whole path, such as C:\\Users\\you\\bookmarks.html"))
					return
				}
				files, from = []string{file}, filepath.Base(file)
			} else {
				for _, s := range moving.Find(theirFolders()) {
					if s.Name == b.Name {
						files = s.Files
					}
				}
			}
			if len(files) == 0 {
				give(w, nil, errors.New("Those bookmarks are not there any more"))
				return
			}
			if browserRuns() {
				give(w, nil, errBrowserOpen)
				return
			}
			_, err := questions.Ask(bringInQuestion(from, files), func() error {
				if err := bringIn(files); err != nil {
					return err
				}
				h.send("page", "moving")
				return nil
			})
			give(w, map[string]any{"asked": err == nil}, err)
		})
		handle("POST /moving/out", func(w http.ResponseWriter, r *http.Request) {
			var b struct{ Folder string }
			if hidden(w) {
				return
			}
			if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&b) != nil {
				http.Error(w, "bad request", 400)
				return
			}
			if !filepath.IsAbs(b.Folder) || strings.HasPrefix(b.Folder, `\\`) || inside(data(""), b.Folder) {
				give(w, nil, errors.New("Choose a folder on a drive of this PC, outside Duskgrass's own"))
				return
			}
			h.saveHealth()
			myYear().Save(time.Now())
			now := time.Now()
			file := filepath.Join(b.Folder, "Duskgrass export "+now.Format("2006-01-02 150405")+".zip")
			n, err := moving.Export(carriedDir(), file, now)
			give(w, map[string]any{"file": file, "files": n}, err)
		})
	},
})
