//go:build windows

package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"

	"field/carry"
	"field/part"
	"field/yes"
)

/* A copy of what Duskgrass remembers: saved, brought back, or taken to another PC. The rules and the encryption are in
   package carry. Only the page does this: no AI is offered it, and the passphrase is kept nowhere. */

const copiesIn = "Duskgrass copies"

var copyRefused string // why the restore that was waiting did not go in

// carriedDir is the data folder that is copied and restored. A test copy may be given one of its own.
func carriedDir() string {
	if d := os.Getenv("FIELD_KEEP"); apart != "" && d != "" {
		return d
	}
	return data("")
}

// restoreWaiting puts in place what a restore left for this start, before anything reads the data.
func restoreWaiting() {
	done, err := carry.Apply(carriedDir())
	if err != nil {
		copyRefused = err.Error()
	}
	if done {
		appKeys = openKeys("me/binds.json") // the one thing read before this
	}
}

// thisPC tells one Windows from another without saying which it is.
func thisPC() string {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\Cryptography`, registry.QUERY_VALUE|registry.WOW64_64KEY)
	if err != nil {
		return ""
	}
	defer k.Close()
	v, _, err := k.GetStringValue("MachineGuid")
	if err != nil {
		return ""
	}
	h := sha256.Sum256([]byte("duskgrass " + v))
	return hex.EncodeToString(h[:8])
}

type copyPlace struct {
	Folder string `json:"folder"`
	Name   string `json:"name"`
	Note   string `json:"note"`
}

type savedCopy struct {
	File string    `json:"file"`
	Name string    `json:"name"`
	In   string    `json:"in"`
	When time.Time `json:"when"`
	Size int64     `json:"size"`
}

// copyPlaces are where a copy can go: Documents, each other drive, and the person's Google Drive.
func copyPlaces() (l []copyPlace) {
	system := filepath.VolumeName(os.Getenv("SystemRoot"))
	if p, err := windows.KnownFolderPath(windows.FOLDERID_Documents, 0); err == nil {
		l = append(l, copyPlace{filepath.Join(p, copiesIn), "Documents", "On this PC's own disk: lost if the disk is"})
	}
	ds := drives()
	cloud := cloudDrive(ds)
	for _, d := range ds {
		switch {
		case cloud != nil && d.Letter == cloud.Letter:
			l = append(l, copyPlace{d.Letter + `:\My Drive\` + copiesIn, "Google Drive", "Goes to your Google Drive, locked with your passphrase"})
		case !strings.EqualFold(d.Letter+":", system):
			name := d.Label
			if name == "" {
				name = "Drive"
			}
			l = append(l, copyPlace{d.Letter + `:\` + copiesIn, name + " (" + d.Letter + ":)", "Keeps you safe only if it is another disk than this PC's"})
		}
	}
	return l
}

func copiesThere(places []copyPlace) []savedCopy {
	l := []savedCopy{}
	for _, p := range places {
		found, _ := os.ReadDir(p.Folder)
		for _, f := range found {
			if i, err := f.Info(); err == nil && i.Mode().IsRegular() && strings.EqualFold(filepath.Ext(f.Name()), carry.End) {
				l = append(l, savedCopy{filepath.Join(p.Folder, f.Name()), f.Name(), p.Name, i.ModTime(), i.Size()})
			}
		}
	}
	slices.SortFunc(l, func(a, b savedCopy) int { return b.When.Compare(a.When) })
	return l[:min(len(l), 20)]
}

func restoreQuestion(c *carry.Copy) yes.Question {
	from := "It was made on another PC, so your server and Claude settings are left as they are here"
	if m := thisPC(); m != "" && m == c.Machine {
		from = "It was made on this PC"
	}
	return yes.Question{Title: "Restore the copy from " + c.Made.Local().Format("2 January 2006, 15:04") + "?", Yes: "Restore it", Lines: []string{
		fmt.Sprintf("%d files. What Duskgrass remembers now is replaced, and kept so you can take this back", len(c.Files)),
		from,
		"It brings back your switches too, and the programs and keys you set up. Restore only a copy you made",
		"Duskgrass starts again. Close its browser first"}}
}

var _ = plugIn(piece{
	Part: part.Part{ID: "backup", Name: "Backup", About: "One locked copy of what Duskgrass remembers, to keep or to take to another PC", Slot: part.Feature,
		Touches: &part.Touches{Net: []string{"internet"}, Files: []string{"documents:write"}, Uses: []string{"drive"}, Leaves: []string{"a locked copy, only if you save it to Google Drive"}}},
	routes: func(h *hub, handle func(string, http.HandlerFunc), hidden func(http.ResponseWriter) bool, give func(http.ResponseWriter, any, error)) {
		read := func(w http.ResponseWriter, r *http.Request) (b struct{ Folder, File, Passphrase string }, ok bool) {
			if hidden(w) {
				return b, false
			}
			if json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&b) != nil {
				http.Error(w, "bad request", 400)
				return b, false
			}
			return b, true
		}
		handle("GET /backup", func(w http.ResponseWriter, r *http.Request) {
			if hidden(w) {
				return
			}
			places := copyPlaces()
			v := map[string]any{"places": places, "copies": copiesThere(places), "refused": copyRefused}
			if made, ok := carry.Undo(carriedDir()); ok {
				v["undo"] = made
			}
			give(w, v, nil)
		})
		handle("POST /backup/save", func(w http.ResponseWriter, r *http.Request) {
			b, ok := read(w, r)
			if !ok {
				return
			}
			if !filepath.IsAbs(b.Folder) || strings.HasPrefix(b.Folder, `\\`) {
				give(w, nil, errors.New("Choose a folder on a drive of this PC, such as E:\\copies"))
				return
			}
			if inside(data(""), b.Folder) {
				give(w, nil, errors.New("A copy kept inside Duskgrass's own data is lost with it. Choose another folder"))
				return
			}
			h.saveHealth()
			myYear().Save(time.Now())
			now := time.Now()
			rep, err := carry.Save(carriedDir(), filepath.Join(b.Folder, "Duskgrass "+now.Format("2006-01-02 150405")+carry.End), b.Passphrase, thisPC(), now)
			give(w, rep, err)
		})
		handle("POST /backup/restore", func(w http.ResponseWriter, r *http.Request) {
			b, ok := read(w, r)
			if !ok {
				return
			}
			c, err := carry.Open(strings.Trim(strings.TrimSpace(b.File), `"`), b.Passphrase)
			if err == nil {
				_, err = questions.Ask(restoreQuestion(c), func() error {
					if err := c.Stage(carriedDir(), thisPC()); err != nil {
						return fmt.Errorf("The copy could not be made ready: %w", err)
					}
					return h.startAgain()
				})
			}
			give(w, map[string]any{"asked": err == nil}, err)
		})
		handle("POST /backup/undo", func(w http.ResponseWriter, r *http.Request) {
			if _, ok := read(w, r); !ok {
				return
			}
			_, err := questions.Ask(yes.Question{Title: "Take the last restore back?", Yes: "Take it back", Lines: []string{
				"What Duskgrass remembered before it comes back", "What it has remembered since is set aside", "Duskgrass starts again. Close its browser first"}},
				func() error {
					if err := carry.StageUndo(carriedDir()); err != nil {
						return err
					}
					return h.startAgain()
				})
			give(w, map[string]any{"asked": err == nil}, err)
		})
	},
})
