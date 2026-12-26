//go:build windows

package main

// File Undo that is still there after a restart. Each step of the Files page is a line in the record (package history), and
// taking one back is a line that names it. With the record switched off, Undo stays in memory as before.

import (
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"time"

	"field/bin"
	changelog "field/history"
)

const (
	stepKind = "file-step"
	stepAge  = 7 * 24 * time.Hour // an older step is not offered again: undoing it by habit would be a surprise
	textMost = 2 << 20            // the largest old text that is kept
	textsAll = 60 << 20           // the most all old texts take
)

// stepsRecorded says whether the person has the record switched on. Nothing is written until it is set.
var stepsRecorded = func() bool { return false }

func textsDir() string { return filepath.Join(copiesDir(), "texts") }

// writeStep writes a step into the record and gives its line's id, or nothing when it is not to be kept over a restart.
func writeStep(s step) string {
	if !stepsRecorded() {
		return ""
	}
	e := changelog.Event{Source: "duskgrass", Kind: stepKind, Name: s.what, Removal: "stays"}
	if s.what != "make" { // a new file may have been asked for through an AI, and the step does not say
		e.Who = "you"
	}
	for _, t := range s.list {
		e.Items = append(e.Items, changelog.Item{From: t.from, To: t.to, Size: t.size, Time: t.time, Folder: t.folder})
	}
	for _, i := range s.bin {
		e.Items = append(e.Items, changelog.Item{From: i.Was(), Bin: i.ID})
	}
	if s.what == "edit" { // without the old text there is nothing to go back to
		if len(s.was) > textMost || os.MkdirAll(textsDir(), 0o700) != nil {
			return ""
		}
		sum := sha256.Sum256(s.was)
		path := filepath.Join(textsDir(), hex.EncodeToString(sum[:]))
		if os.WriteFile(path, s.was, 0o600) != nil { // written anew, so its age starts again
			return ""
		}
		e.Kept = []changelog.Copy{{Path: path, Size: int64(len(s.was)), Sum: hex.EncodeToString(sum[:])}}
	}
	e.Group = s.job
	e.At = time.Now()
	e.ID = changelog.NewID(e.At)
	e.Key = e.ID // a key of its own: the record treats lines of one key as one thing
	id, err := changelog.Add(historyDir(), e)
	pruneTexts()
	if err != nil {
		faultSaid("The record of changes could not be written")
		return ""
	}
	return id
}

// writeUndone notes that a step was taken back, or tried, so that it is not offered again.
func writeUndone(s step) {
	if s.key == "" {
		return
	}
	if _, err := changelog.Add(historyDir(), changelog.Event{Who: "you", Source: "duskgrass", Kind: stepKind, Name: s.what, Key: s.key, Undoes: s.key}); err != nil {
		faultSaid("The record of changes could not be written")
	}
}

// loadSteps brings back the steps that can still be undone, as they were before Duskgrass was closed.
func loadSteps() {
	pruneTexts() // here too, or an old text stays for as long as no file is edited again
	if !stepsRecorded() {
		return
	}
	var list []step
	undone := map[string]bool{}
	var thrown []bin.Item // the Recycle Bin is read only when a step needs it
	read := false
	for _, e := range changelog.Read(historyDir()) { // newest first
		switch {
		case e.Kind != stepKind:
			continue
		case e.Undoes != "":
			undone[e.Undoes] = true
			continue
		case undone[e.ID] || time.Since(e.At) > stepAge || len(list) == 30:
			continue
		}
		s := step{what: e.Name, key: e.ID, job: e.Group}
		for _, i := range e.Items {
			if i.Bin == "" {
				s.list = append(s.list, placed{i.From, i.To, i.Size, i.Time, i.Folder})
				continue
			}
			if !read {
				thrown, read = bin.List(myBins()), true
			}
			if n := slices.IndexFunc(thrown, func(t bin.Item) bool { return t.ID == i.Bin && t.Was() == i.From }); n >= 0 {
				s.bin = append(s.bin, thrown[n])
			}
		}
		if s.what == "edit" {
			if len(e.Kept) != 1 || len(s.list) != 1 {
				continue
			}
			was, err := os.ReadFile(e.Kept[0].Path)
			if sum := sha256.Sum256(was); err != nil || hex.EncodeToString(sum[:]) != e.Kept[0].Sum {
				continue
			}
			s.was = was
		}
		if len(s.list)+len(s.bin) > 0 {
			list = append(list, s)
		}
	}
	slices.Reverse(list)
	steps.Lock()
	defer steps.Unlock()
	for i := range list {
		list[i].id, list[i].seq = i+1, changeSeq.Add(1)
	}
	steps.list, steps.last = list, len(list)
}

// pruneTexts removes the old texts that no step is young enough to use, and the oldest when they take too much room.
func pruneTexts() {
	l, _ := os.ReadDir(textsDir())
	var files []fs.FileInfo
	var total int64
	for _, f := range l {
		if i, err := f.Info(); err == nil {
			files, total = append(files, i), total+i.Size()
		}
	}
	slices.SortFunc(files, func(a, b fs.FileInfo) int { return a.ModTime().Compare(b.ModTime()) })
	for _, i := range files {
		if total <= textsAll && time.Since(i.ModTime()) <= stepAge {
			return
		}
		if os.Remove(filepath.Join(textsDir(), i.Name())) == nil {
			total -= i.Size()
		}
	}
}
