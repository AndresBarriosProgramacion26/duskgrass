// Package headless runs other programs with no window of their own. Each program has a small description, a JSON file in
// programs, of what it can do and how it is spoken to: by its command line, by the web interface it serves on this PC, or
// by a pipe. Duskgrass starts a program when it is needed, drives it, turns what it says into a card for its own pages,
// and stops it again when it has been idle. The box, the buttons and any AI use the same description.
//
// A description is part of Duskgrass itself. It is never read from the disk, because one says what gets run.
package headless

import (
	"cmp"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"field/part"
)

//go:embed programs/*.json
var files embed.FS

// Program is one program and what it can do.
type Program struct {
	ID        string        `json:"id"`
	Name      string        `json:"name"`
	Title     string        `json:"title,omitempty"` // what its pages are called, when not by its name
	About     string        `json:"about"`
	Talk      string        `json:"talk"`   // command, web, pipe, or none for one that is only started
	Places    []string      `json:"places"` // where it usually is, with %VARIABLES%
	Exe       string        `json:"exe"`    // its name, to look for on the path
	URL       string        `json:"url,omitempty"`
	Start     *Start        `json:"start,omitempty"` // how to run it in the background; none for one that runs already
	Abilities []Ability     `json:"abilities"`
	Touches   *part.Touches `json:"touches"` // what it may reach; see package part
}

// Start is how a program is run in the background, and when it is stopped again.
type Start struct {
	Args        []string `json:"args,omitempty"`
	Entry       string   `json:"entry,omitempty"`       // the name of a shortcut in the Startup folder, run instead of the program with args
	Ready       string   `json:"ready,omitempty"`       // web: answers once it is up
	Drive       string   `json:"drive,omitempty"`       // ready once a drive with this label is there
	IdleMinutes int      `json:"idleMinutes,omitempty"` // stopped after this long with nothing to do
	Keep        bool     `json:"keep,omitempty"`        // never stopped, such as a drive that may be copying
	Busy        *Busy    `json:"busy,omitempty"`        // says that it still has something to do
}

// Busy is a question whose answer says that the program must not be stopped yet.
type Busy struct {
	Get      string `json:"get,omitempty"`      // web: busy while this list has entries
	List     string `json:"list,omitempty"`     //
	Property string `json:"property,omitempty"` // pipe: busy while this property
	Is       any    `json:"is,omitempty"`       // has this value
}

// Ability is one thing a program can do.
type Ability struct {
	ID      string   `json:"id"`
	Says    string   `json:"says"`  // tells the box and an AI when to choose it
	Level   string   `json:"level"` // reads, runs (at once) or asks (only after a yes)
	Label   string   `json:"label"` // the words on a button
	Takes   *Takes   `json:"takes,omitempty"`
	Ask     *Ask     `json:"ask,omitempty"`
	Starts  bool     `json:"starts,omitempty"`  // starts the program when it is not running
	Quits   bool     `json:"quits,omitempty"`   // stops the program
	Stopped string   `json:"stopped,omitempty"` // what to say when it is not running and this doesn't start it
	First   []string `json:"first,omitempty"`   // pipe: what the first chosen file is sent with
	Steps   []Step   `json:"steps,omitempty"`
	Show    *Show    `json:"show,omitempty"`
	Done    string   `json:"done,omitempty"`
}

// Takes is what an ability's one argument may be.
type Takes struct {
	Match string `json:"match,omitempty"` // a pattern the whole argument fits
	Files *Files `json:"files,omitempty"` // or words that pick files in one of the person's folders

	match *regexp.Regexp
}

// Files picks files by the words in their path.
type Files struct {
	Folder string   `json:"folder"`
	Kinds  []string `json:"kinds"`
	All    string   `json:"all"` // the word that means every one of them
}

// Ask is the question before an ability that asks.
type Ask struct {
	Title string   `json:"title"`
	Yes   string   `json:"yes"`
	Lines []string `json:"lines"`
}

// Step is one exchange with the program. One kind is set.
type Step struct {
	Args []string       `json:"args,omitempty"` // command
	Get  string         `json:"get,omitempty"`  // web
	Post string         `json:"post,omitempty"` //
	Body map[string]any `json:"body,omitempty"` //
	Send []any          `json:"send,omitempty"` // pipe
	Each []string       `json:"each,omitempty"` // pipe: once for every chosen file
	As   string         `json:"as,omitempty"`   // keeps a pipe's reply under this name
}

// Show says how an answer becomes a card. Texts hold {a.path} or {a.path|filter}.
type Show struct {
	Title   string            `json:"title"`
	Note    string            `json:"note,omitempty"`
	Rows    string            `json:"rows,omitempty"` // where the list is; * takes every member of an object
	Name    string            `json:"name,omitempty"`
	Detail  string            `json:"detail,omitempty"`
	Empty   string            `json:"empty,omitempty"`
	Row     map[string]string `json:"row,omitempty"`     // a button on each row: ability, and its argument
	Buttons []string          `json:"buttons,omitempty"` // buttons under the card
	When    map[string]string `json:"when,omitempty"`    // a button, or the detail, only when path=value
}

var (
	ident    = regexp.MustCompile(`^[a-z][a-z0-9]*$`)
	shortcut = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9 ]*\.lnk$`)
)

// Load reads the descriptions that are built in.
func Load() ([]Program, error) {
	names, err := fs.Glob(files, "programs/*.json")
	if err != nil {
		return nil, err
	}
	var l []Program
	for _, n := range names {
		b, err := files.ReadFile(n)
		if err != nil {
			return nil, err
		}
		p, err := parse(b)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", filepath.Base(n), err)
		}
		l = append(l, p)
	}
	return l, nil
}

// parse reads one description and refuses one that could do more than it says.
func parse(b []byte) (p Program, err error) {
	if err = json.Unmarshal(b, &p); err != nil {
		return p, err
	}
	if !ident.MatchString(p.ID) || p.Name == "" || p.Exe == "" && p.Talk != "none" || len(p.Abilities) == 0 {
		return p, errors.New("it needs an id, a name, a program and something it can do")
	}
	switch p.Talk {
	case "command":
		if p.Start != nil {
			return p, errors.New("a command line program is not kept running")
		}
	case "web":
		u, err := url.Parse(p.URL)
		if err != nil || u.Scheme != "http" || u.Hostname() != "127.0.0.1" || u.User != nil || u.Path != "" {
			return p, errors.New("a web interface must be on this PC")
		}
	case "pipe":
		if p.Start == nil {
			return p, errors.New("a pipe needs a program that is started")
		}
	case "none":
		if p.Exe != "" || p.Start == nil || p.Start.Entry == "" || p.Start.Drive == "" {
			return p, errors.New("what is only started needs a shortcut, and a drive that shows it is there")
		}
	default:
		return p, errors.New("unknown way to talk to it")
	}
	if s := p.Start; s != nil {
		if s.Entry != "" && (!shortcut.MatchString(s.Entry) || !s.Keep) {
			return p, errors.New("a shortcut is named without its folder, and what it starts is kept")
		}
		if s.Drive != "" && s.Entry == "" {
			return p, errors.New("only what a shortcut starts can be known by its drive")
		}
	}
	if err := p.declared(); err != nil {
		return p, err
	}
	ids := []string{}
	for i := range p.Abilities {
		a := &p.Abilities[i]
		if !ident.MatchString(a.ID) || slices.Contains(ids, a.ID) || a.Says == "" || a.Label == "" {
			return p, fmt.Errorf("ability %q needs its own id, words and a label", a.ID)
		}
		ids = append(ids, a.ID)
		if !slices.Contains([]string{"reads", "runs", "asks"}, a.Level) {
			return p, fmt.Errorf("%s: unknown level", a.ID)
		}
		if a.Level == "asks" && (a.Ask == nil || a.Ask.Title == "" || a.Ask.Yes == "" || a.Takes != nil) {
			return p, fmt.Errorf("%s: it asks, so it needs a fixed question and no argument", a.ID)
		}
		if p.Talk == "none" && (a.Level == "reads" || a.Takes != nil || a.Quits || a.Steps != nil || a.Show != nil) {
			return p, fmt.Errorf("%s: this can only be started", a.ID)
		}
		if a.Level == "reads" {
			if a.Show == nil || a.Takes != nil || a.Quits {
				return p, fmt.Errorf("%s: what reads only shows", a.ID)
			}
			for _, s := range a.Steps {
				if s.Post != "" || s.Each != nil || len(s.Send) > 0 && s.Send[0] != "get_property" {
					return p, fmt.Errorf("%s: what reads changes nothing", a.ID)
				}
			}
		}
		if t := a.Takes; t != nil && t.Files == nil {
			if t.match, err = regexp.Compile(t.Match); err != nil || len(t.Match) < 3 || t.Match[0] != '^' || t.Match[len(t.Match)-1] != '$' {
				return p, fmt.Errorf("%s: the argument needs a pattern for the whole of it", a.ID)
			}
		}
	}
	for _, a := range p.Abilities {
		if a.Show == nil {
			continue
		}
		refs := slices.Clone(a.Show.Buttons)
		for r := range a.Show.Row {
			refs = append(refs, r)
		}
		for _, r := range refs {
			if !slices.Contains(ids, r) {
				return p, fmt.Errorf("%s: there is no %q to make a button for", a.ID, r)
			}
		}
	}
	return p, nil
}

// declared refuses a description that does more than it says it touches.
func (p Program) declared() error {
	t := p.Touches
	if err := t.Check(); err != nil {
		return err
	}
	if p.Exe != "" && !slices.Contains(t.Run, p.Exe) {
		return errors.New("it must say that it starts " + p.Exe)
	}
	for _, place := range p.Places { // where it is looked for must be the program that was said, not another one
		file := place[strings.LastIndexAny(place, `\/`)+1:]
		if ext := path.Ext(file); strings.EqualFold(ext, ".exe") {
			file = strings.TrimSuffix(file, ext)
		}
		if !slices.ContainsFunc(t.Run, func(r string) bool { return strings.EqualFold(r, file) }) {
			return errors.New("it must say that it starts " + file)
		}
	}
	if s := p.Start; s != nil && s.Entry != "" && !slices.Contains(t.Run, s.Entry) {
		return errors.New("it must say that it starts " + s.Entry)
	}
	if p.Talk == "web" && !slices.Contains(t.Net, "this-pc") {
		return errors.New("it must say that it talks within this PC")
	}
	for _, a := range p.Abilities {
		if a.Takes != nil && a.Takes.Files != nil {
			f := a.Takes.Files.Folder
			if !slices.Contains(t.Files, f) && !slices.Contains(t.Files, f+":write") {
				return errors.New("it must say that it reads the " + f + " folder")
			}
		}
	}
	return nil
}

// Heading is what the program is called on a page.
func (p Program) Heading() string { return cmp.Or(p.Title, p.Name) }

// Ability finds one by its id.
func (p Program) Ability(id string) (Ability, bool) {
	i := slices.IndexFunc(p.Abilities, func(a Ability) bool { return a.ID == id })
	if i < 0 {
		return Ability{}, false
	}
	return p.Abilities[i], true
}
