// Package procs sorts what runs on the PC into programs a person knows, and says which of them may be ended.
package procs

import (
	"cmp"
	"errors"
	"fmt"
	"hash/fnv"
	"slices"
	"strings"
	"time"
)

// Proc is one running process as Windows lists it.
type Proc struct {
	PID, Parent uint32
	Name, Path  string
	Start       int64  // when it began, in Windows' own count; with the number it names one process for good
	CPU         int64  // the time it has worked so far, in 100 ns
	Mem         uint64 // what only it holds
	Moved       uint64 // bytes it has read and written so far
	Session     uint32
	Threads     uint32
	Windows     int     // how many it has on the screen
	Stuck       bool    // one of them no longer answers
	GPU         float64 // percent
}

// Program is every running copy of one program.
type Program struct {
	ID    string  `json:"id"`
	Title string  `json:"title"`
	Kind  string  `json:"kind"` // window, background or windows
	CPU   float64 `json:"cpu"`
	Mem   uint64  `json:"mem"`
	GPU   float64 `json:"gpu"`
	Open  int     `json:"open"` // windows
	Stuck bool    `json:"stuck,omitempty"`
	Keep  string  `json:"keep,omitempty"` // why it can't be ended from here
	Path  string  `json:"-"`
	Procs []Proc  `json:"-"`
}

// Me is what the rules need to know about Duskgrass and this Windows.
type Me struct {
	PID     uint32
	Session uint32
	WinDir  string
}

const webParts = "msedgewebview2" // the web view that many programs, Duskgrass too, are drawn with

func base(name string) string { return strings.TrimSuffix(strings.ToLower(name), ".exe") }

// owners says which process stands for each: itself, or the program that a web view belongs to.
func owners(l []Proc) map[uint32]*Proc {
	by := make(map[uint32]*Proc, len(l))
	for i := range l {
		by[l[i].PID] = &l[i]
	}
	out := make(map[uint32]*Proc, len(l))
	for i := range l {
		p := &l[i]
		for range 12 {
			up := by[p.Parent]
			if base(p.Name) != webParts || up == nil || up == p || up.Start > p.Start { // a parent that began later is a number used again
				break
			}
			p = up
		}
		out[l[i].PID] = p
	}
	return out
}

// Group makes programs of the processes. before is the same reading a moment ago, took is the time between, title names a program by its file.
func Group(now, before []Proc, took time.Duration, cores int, me Me, title func(path string) string) []Program {
	type mark struct {
		pid   uint32
		start int64
	}
	was := make(map[mark]int64, len(before))
	for _, p := range before {
		was[mark{p.PID, p.Start}] = p.CPU
	}
	own, at := owners(now), map[string]int{}
	l := []Program{}
	for _, p := range now {
		o := own[p.PID]
		key := strings.ToLower(o.Path)
		if key == "" {
			key = strings.ToLower(o.Name)
		}
		i, ok := at[key]
		if !ok {
			i = len(l)
			at[key] = i
			h := fnv.New64a()
			h.Write([]byte(key))
			g := Program{ID: fmt.Sprintf("#%x", h.Sum64()), Path: o.Path}
			if o.Path != "" {
				g.Title = strings.TrimSpace(title(o.Path))
			}
			if g.Title == "" || len([]rune(g.Title)) > 44 {
				if g.Title = strings.TrimSuffix(strings.TrimSuffix(o.Name, ".exe"), ".EXE"); g.Title == "" {
					g.Title = "Windows"
				}
			}
			l = append(l, g)
		}
		g := &l[i]
		g.Procs = append(g.Procs, p)
		g.Mem += p.Mem
		g.GPU += p.GPU
		g.Open += p.Windows
		g.Stuck = g.Stuck || p.Stuck
		if c, ok := was[mark{p.PID, p.Start}]; ok && took > 0 && p.CPU > c {
			g.CPU += float64(p.CPU-c) * 100 / float64(took/100) / float64(max(cores, 1))
		}
	}
	for i := range l {
		g := &l[i]
		g.CPU, g.GPU = min(g.CPU, 100), min(g.GPU, 100)
		g.Kind = "background"
		if g.Open > 0 {
			g.Kind = "window"
		}
		if ofWindows(g.Path, me) && (g.Open == 0 || core[base(fileName(g.Path))]) {
			g.Kind = "windows"
		}
		g.Keep = keep(g, me)
	}
	slices.SortFunc(l, func(a, b Program) int {
		return cmp.Or(cmp.Compare(strings.ToLower(a.Title), strings.ToLower(b.Title)), cmp.Compare(a.ID, b.ID))
	})
	return l
}

func fileName(path string) string { return path[strings.LastIndexAny(path, `\/`)+1:] }

func ofWindows(path string, me Me) bool {
	p := strings.ToLower(path)
	return p == "" || strings.HasPrefix(p, strings.ToLower(me.WinDir)+`\`) || strings.Contains(p, `\windowsapps\microsoftwindows.`) || strings.Contains(p, `\windows defender`)
}

// core has windows of its own but is Windows itself. Without Explorer other programs lose their Open and Save windows.
var core = map[string]bool{"explorer": true, "applicationframehost": true, "dwm": true, "csrss": true, "winlogon": true, "wininit": true, "services": true, "lsass": true, "smss": true, "svchost": true, "sihost": true, "fontdrvhost": true, "logonui": true, "consent": true, "shellhost": true, "shellexperiencehost": true, "startmenuexperiencehost": true, "searchhost": true, "textinputhost": true, "ctfmon": true, "taskhostw": true, "runtimebroker": true}

// guards belong to a game's protection against cheating. Ending one can end the game, or worse.
var guards = []string{"beservice", "battleye", "easyanticheat", "vgc", "vgtray", "faceit"}

func keep(g *Program, me Me) string {
	for _, p := range g.Procs {
		if p.PID == me.PID {
			return "This is Duskgrass itself"
		}
	}
	name := base(fileName(g.Path))
	for _, w := range guards {
		if strings.HasPrefix(name, w) {
			return "It guards a game against cheating"
		}
	}
	if g.Kind == "windows" {
		return "Windows needs it"
	}
	for _, p := range g.Procs {
		if p.Session != me.Session {
			return "It runs for the whole PC, not for you"
		}
	}
	return ""
}

var (
	ErrGone = errors.New("That program is not running any more")
	ErrMany = errors.New("More than one running program has that in its name")
)

// Find gives the program with this number or name. A part of the name is enough when only one has it.
func Find(l []Program, want string) (*Program, error) {
	want = strings.TrimSpace(want)
	if want == "" {
		return nil, ErrGone
	}
	for i := range l {
		if l[i].ID == want || strings.EqualFold(l[i].Title, want) || strings.EqualFold(base(fileName(l[i].Path)), base(want)) && l[i].Path != "" {
			return &l[i], nil
		}
	}
	if len([]rune(want)) < 3 || strings.HasPrefix(want, "#") {
		return nil, ErrGone
	}
	var one *Program
	for i := range l {
		if l[i].Kind != "windows" && strings.Contains(strings.ToLower(l[i].Title), strings.ToLower(want)) {
			if one != nil {
				return nil, ErrMany
			}
			one = &l[i]
		}
	}
	if one == nil {
		return nil, ErrGone
	}
	return one, nil
}

// ProgramOf takes the program out of a command line, and nothing else of it: the rest can hold secrets.
func ProgramOf(command string) string {
	c := strings.TrimSpace(command)
	if strings.HasPrefix(c, `"`) {
		c, _, _ = strings.Cut(c[1:], `"`)
		return c
	}
	if i := strings.Index(strings.ToLower(c), ".exe"); i > 0 && (len(c) == i+4 || c[i+4] == ' ' || c[i+4] == ',') {
		return c[:i+4]
	}
	return ""
}
