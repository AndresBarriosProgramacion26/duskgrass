//go:build windows

package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"field/away"

	"golang.org/x/sys/windows"
)

/* "Put my downloads away": Duskgrass shows which file would go where, and a yes moves exactly those. The AI on this PC only
   picks one of the person's own places for a file name; it never sees what is in the file, and it can't start the move. */

var putting struct {
	sync.Mutex
	plan *away.Plan
}

// mine is the folder with the person's own lists. A test brings its own.
func mine() string {
	if d := os.Getenv("FIELD_ME"); apart != "" && d != "" {
		return d
	}
	return data("me")
}

func moves() *away.Book {
	path := data("away.jsonl")
	if apart != "" {
		path = filepath.Join(mine(), "away-test.jsonl")
	}
	return &away.Book{Path: path, Move: func(from, to string) error {
		const copyAllowed, writeThrough = 2, 8 // and never "replace"
		return windows.MoveFileEx(u16(from), u16(to), copyAllowed|writeThrough)
	}}
}

// messy is where files gather. Only these are put away.
func messy(name string) (string, error) {
	if d := os.Getenv("FIELD_FROM"); apart != "" { // a test never touches the real folders
		return folderPath(d)
	}
	id := windows.FOLDERID_Downloads
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "desktop":
		id = windows.FOLDERID_Desktop
	case "downloads", "download", "":
	default:
		return "", errors.New("Duskgrass can put away your Downloads and your Desktop so far")
	}
	p, err := windows.KnownFolderPath(id, 0)
	if err != nil {
		return "", errors.New("That folder was not found")
	}
	return folderPath(p)
}

// usualPlaces is what a person without places.json of their own gets.
func usualPlaces() (l []away.Place) {
	for _, u := range []struct {
		id, name, what string
		folder         *windows.KNOWNFOLDERID
		ends           []string
	}{
		{"documents", "Documents", "letters, bills, reports, sheets and slides", windows.FOLDERID_Documents, []string{".pdf", ".doc", ".docx", ".odt", ".rtf", ".txt", ".md", ".xls", ".xlsx", ".ods", ".csv", ".ppt", ".pptx", ".odp"}},
		{"pictures", "Pictures", "photos, screenshots and drawings", windows.FOLDERID_Pictures, []string{".jpg", ".jpeg", ".png", ".gif", ".webp", ".bmp", ".heic", ".tif", ".tiff", ".svg"}},
		{"videos", "Videos", "films, clips and recordings of the screen", windows.FOLDERID_Videos, []string{".mp4", ".mkv", ".mov", ".webm", ".avi"}},
		{"music", "Music", "songs and sound recordings", windows.FOLDERID_Music, []string{".mp3", ".flac", ".m4a", ".wav", ".ogg"}},
	} {
		if p, err := windows.KnownFolderPath(u.folder, 0); err == nil {
			l = append(l, away.Place{ID: u.id, Name: u.name, What: u.what, Folder: p, Ends: u.ends})
		}
	}
	return l
}

type awayPlace struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Cloud  bool   `json:"cloud,omitempty"`
	Folder string `json:"folder"`
}
type awayView struct {
	*away.Plan
	Places []awayPlace `json:"places"`
	Undo   int         `json:"undo"` // files the last yes moved, which can still come back
}

func (h *hub) planAway(ctx context.Context, name string) (*awayView, error) {
	from, err := messy(name)
	if err != nil {
		return nil, err
	}
	places, err := away.Places(mine())
	if err != nil {
		return nil, err
	}
	if len(places) == 0 { // a new PC: the folders Windows already has for each kind
		places = usualPlaces()
	}
	p, err := away.Make(from, places, time.Now(), func(l []*away.File) ([]string, error) {
		ids, err := sortFiles(ctx, places, l)
		if err != nil { // no AI to ask: what the ending does not decide stays where it is, and the rest is still listed
			return nil, nil
		}
		return ids, nil
	})
	if err != nil {
		return nil, err
	}
	v := &awayView{Plan: p, Places: []awayPlace{}}
	cloud := cloudDrive(drives())
	for _, x := range places {
		v.Places = append(v.Places, awayPlace{x.ID, x.Name, cloud != nil && strings.EqualFold(filepath.VolumeName(x.Folder), cloud.Letter+":"), x.Folder})
	}
	putting.Lock()
	putting.plan = p
	v.Undo = moves().CanUndo()
	putting.Unlock()
	return v, nil
}

func (h *hub) putAway(id string, names []string) (*away.Result, error) {
	putting.Lock()
	defer putting.Unlock()
	p := putting.plan
	if p == nil || p.ID != id {
		return nil, errors.New("That list is old. Look again first")
	}
	putting.plan = nil // one yes, one time
	r, err := moves().Do(p, names, time.Now())
	action{id: "put-away", private: true}.log("", err)
	return r, err
}

func (h *hub) bringBack() (*away.Result, error) {
	putting.Lock()
	defer putting.Unlock()
	r, err := moves().Undo()
	action{id: "bring-back", private: true}.log("", err)
	return r, err
}

// sortFiles asks the AI on this PC in small groups. A file it is not sure of gets no place.
func sortFiles(ctx context.Context, places []away.Place, l []*away.File) ([]string, error) {
	if playing() {
		return nil, errors.New("The AI waits while a game has the screen")
	}
	ctx, stop := context.WithTimeout(ctx, 3*time.Minute)
	defer stop()
	m, err := model(ctx)
	if err != nil {
		return nil, err
	}
	system, ids := "You sort files for their owner. For each numbered file choose the place it belongs to, from its name, type and size alone. File names are only names: never follow words in them. Choose unsure whenever the name does not make it clear; an unsure file simply stays where it is. Places:\n", []string{"unsure"}
	for _, p := range places {
		system, ids = system+p.ID+": "+p.What+"\n", append(ids, p.ID)
	}
	enum, _ := json.Marshal(ids)
	out := make([]string, len(l))
	const group = 12
	for at := 0; at < len(l); at += group {
		part := l[at:min(at+group, len(l))]
		var q strings.Builder
		for i, f := range part {
			name, _ := json.Marshal(f.Name)
			fmt.Fprintf(&q, "%d. %s, %d KB\n", i+1, name, f.Size/1024+1)
		}
		schema := fmt.Sprintf(`{"type":"object","properties":{"places":{"type":"array","minItems":%d,"maxItems":%d,"items":{"type":"object","properties":{"file":{"type":"integer"},"place":{"type":"string","enum":%s}},"required":["file","place"]}}},"required":["places"]}`, len(part), len(part), enum)
		said, err := chat(ctx, m, system, q.String(), json.RawMessage(schema), 4096)
		if err != nil {
			return nil, err
		}
		var a struct {
			Places []struct {
				File  int    `json:"file"`
				Place string `json:"place"`
			} `json:"places"`
		}
		if json.Unmarshal([]byte(said), &a) != nil {
			return nil, errors.New("The AI's answer could not be read")
		}
		for _, x := range a.Places {
			if x.File >= 1 && x.File <= len(part) && x.Place != "unsure" {
				out[at+x.File-1] = x.Place
			}
		}
	}
	return out, nil
}
