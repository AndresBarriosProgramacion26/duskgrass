// Package addon keeps what the person added that was made by somebody else: an MCP server, a Raycast extension, a skill,
// whatever comes next. There is one store and one question for all kinds.
//
// Whoever brings a kind in puts its files in a folder of their own, calls Look, puts Offer.Question on the yes desk, and
// calls Keep from that yes and from nowhere else: no AI adds, updates or widens an add-on. The yes covers exactly those
// files. If one of them changes afterwards, List refuses the add-on until it is added again.
package addon

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"field/part"
	"field/yes"
)

// Record is what is kept of one add-on. The caller fills it, apart from Hash.
type Record struct {
	ID      string        `json:"id"` // its own short name; PartID is what the rest of Duskgrass calls it
	Name    string        `json:"name"`
	About   string        `json:"about,omitempty"`
	Kind    string        `json:"kind"`   // "mcp", "raycast", "skill"
	Source  string        `json:"source"` // where it came from
	Version string        `json:"version,omitempty"`
	Hash    string        `json:"hash"`
	Touches *part.Touches `json:"touches"` // worked out by Duskgrass, never taken on the add-on's word
}

// PartID is its name among the parts. No built-in part begins this way, so an add-on can't pass for one.
func (r Record) PartID() string { return "added-" + r.ID }

// Part is the add-on as one of the parts.
func (r Record) Part() part.Part {
	return part.Part{ID: r.PartID(), Name: r.Name, About: r.About, Slot: part.Feature, Touches: r.Touches}
}

// Offer is an add-on that has been looked at and not yet kept.
type Offer struct {
	Record
	Question yes.Question
}

const (
	mostFiles = 2000
	mostBytes = 50 << 20
)

var (
	ident      = regexp.MustCompile(`^[a-z][a-z0-9-]{0,33}$`)
	errChanged = errors.New("The files changed while you were deciding. Nothing was added")
)

// Folder is where a kept add-on's files are.
func Folder(dir, id string) string { return filepath.Join(dir, "addons", id) }

func record(dir, id string) string { return Folder(dir, id) + ".json" }

// Look reads the folder and writes the question for it.
func Look(folder string, r Record) (o Offer, err error) {
	if !ident.MatchString(r.ID) {
		return o, errors.New("Its name can't be used: small letters, digits and dashes only")
	}
	r.Name, r.About, r.Source, r.Version = plain(r.Name, 60), plain(r.About, 200), plain(r.Source, 200), plain(r.Version, 40)
	if r.Name == "" || r.Source == "" || r.Kind == "" {
		return o, errors.New("It doesn't say what it is or where it came from")
	}
	if err := r.Touches.Check(); err != nil {
		return o, err
	}
	n := 0
	if r.Hash, n, err = hash(folder); err != nil {
		return o, err
	}
	lines := []string{"From " + r.Source}
	if r.Version != "" {
		lines = append(lines, "Version "+r.Version)
	}
	lines = append(lines, fmt.Sprintf("%d files, fingerprint %s", n, r.Hash[:12]), "Made by somebody else, not by Duskgrass")
	if w := r.Touches.Words(); len(w) > 0 {
		lines = append(lines, w...)
	} else {
		lines = append(lines, "Reaches nothing on this PC or beyond it")
	}
	return Offer{r, yes.Question{Title: "Add " + r.Name + "?", Yes: "Add it", Lines: lines}}, nil
}

// plain keeps a stranger's words on one line, with nothing that hides or reorders text, and short.
func plain(s string, most int) string {
	s = strings.Map(func(c rune) rune {
		if unicode.IsSpace(c) {
			return ' '
		}
		if !unicode.IsGraphic(c) {
			return -1
		}
		return c
	}, s)
	l := []rune(strings.Join(strings.Fields(s), " "))
	return string(l[:min(len(l), most)])
}

// hash is one fingerprint of every file's name and contents. Links are refused: what they point at is not covered.
func hash(folder string) (string, int, error) {
	all, n, size := sha256.New(), 0, int64(0)
	err := filepath.WalkDir(folder, func(p string, e fs.DirEntry, err error) error {
		if err != nil || e.IsDir() {
			return err
		}
		if !e.Type().IsRegular() {
			return errors.New("It holds a link or something else that isn't a plain file")
		}
		rel, err := filepath.Rel(folder, p)
		if err != nil {
			return err
		}
		f, err := os.Open(p)
		if err != nil {
			return err
		}
		defer f.Close()
		one := sha256.New()
		got, err := io.Copy(one, io.LimitReader(f, mostBytes+1))
		if n, size = n+1, size+got; n > mostFiles || size > mostBytes {
			return errors.New("It is too big to add")
		}
		fmt.Fprintf(all, "%q %x\n", filepath.ToSlash(rel), one.Sum(nil))
		return err
	})
	if err == nil && n == 0 {
		err = errors.New("There is nothing in it")
	}
	return hex.EncodeToString(all.Sum(nil)), n, err
}

// Keep copies the files into Duskgrass's data folder, checks that the copy is what was offered, and only then records it.
// An add-on of the same name is replaced.
func Keep(dir, folder string, o Offer) error {
	to := Folder(dir, o.ID)
	next := to + ".new"
	if err := os.RemoveAll(next); err != nil {
		return err
	}
	defer os.RemoveAll(next)
	if err := os.MkdirAll(next, 0o700); err != nil {
		return err
	}
	if h, _, err := hash(folder); err != nil || h != o.Hash {
		return errChanged
	}
	if err := os.CopyFS(next, os.DirFS(folder)); err != nil {
		return err
	}
	if h, _, err := hash(next); err != nil || h != o.Hash {
		return errChanged
	}
	b, err := json.Marshal(o.Record)
	if err != nil {
		return err
	}
	if err := os.RemoveAll(to); err != nil {
		return err
	}
	if err := os.Rename(next, to); err != nil {
		return err
	}
	return os.WriteFile(record(dir, o.ID), b, 0o600)
}

// List gives the add-ons whose files are still the ones the person said yes to, and why any other is refused.
func List(dir string) (l []Record, no []part.Refused) {
	names, _ := filepath.Glob(filepath.Join(dir, "addons", "*.json"))
	slices.Sort(names)
	for _, n := range names {
		id := strings.TrimSuffix(filepath.Base(n), ".json")
		var r Record
		b, err := os.ReadFile(n)
		if err != nil || json.Unmarshal(b, &r) != nil || r.ID != id || !ident.MatchString(id) || r.Touches.Check() != nil {
			no = append(no, part.Refused{File: filepath.Base(n), Why: "its record can't be read"})
			continue
		}
		if h, _, err := hash(Folder(dir, id)); err != nil || h != r.Hash {
			no = append(no, part.Refused{File: id, Why: "its files changed since you said yes"})
			continue
		}
		l = append(l, r)
	}
	return l, no
}

// Remove takes an add-on away: its files, its record and its switch.
func Remove(dir, id string) error {
	if !ident.MatchString(id) {
		return errors.New("There is no such add-on")
	}
	if err := os.Remove(record(dir, id)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if err := os.RemoveAll(Folder(dir, id)); err != nil {
		return err
	}
	return part.Set(dir, Record{ID: id}.PartID(), true)
}
