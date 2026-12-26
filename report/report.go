// Package report builds what the person may hand on about Duskgrass: a bug report, an idea, or how it is used. What it
// holds is chosen field by field from Duskgrass's own code names, numbers and hardware model names. The one free text is
// the person's own words. The bytes shown to the person are the bytes that leave.
package report

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"field/vitals"
)

// To is where a weekly usage summary is sent: an https address set when the program is built. While it is empty,
// nothing is sent and the switch for it is not shown.
var To string

// Issues is the page for a new issue of the public repository, set when the program is built. While it is empty, a
// report can only be copied.
var Issues string

// Longest is how many letters of the person's words a report takes.
const Longest = 2000

// Every is how long there is at least between two usage summaries.
const Every = 7 * 24 * time.Hour

// Places are the parts of the PC map a report can point at: the kind of hill, never its name.
var Places = map[string]string{
	"cpu": "the processor", "memory": "memory", "gpu": "graphics", "drive": "a drive", "network": "a network",
	"online": "the internet", "program": "a program", "mode": "a mode", "notes": "notes",
}

// Machine is the hardware, by model name and count. No name the person or a program gave anything.
type Machine struct {
	CPU      string
	Graphics []string
	MemoryGB int
	Screens  int
}

// About is what every report says of the program it comes from.
type About struct {
	Build   string // the build's short id
	Windows string // such as "Windows 11, build 26100"
}

var (
	// a fault is named by the place in Duskgrass's own code where it happened
	fault = lazy(`^((page|bar):([a-z0-9_-]+\.js:[0-9]{1,6}|promise)|(do|web)\.[a-z0-9-]+|bar\.missing|broke|fail)$`)
	timed = lazy(`^(do\.[a-z0-9-]+|(page|bar)\.stall|bar\.switch|start\.page|sheet\.ask)$`)
	used  = lazy(`^open\.[a-z]+$`)
)

// Line is one thing in a summary.
type Line struct {
	Name string `json:"name"`
	N    int    `json:"n"`
	Avg  int64  `json:"avgMs,omitempty"`
	Max  int64  `json:"maxMs,omitempty"`
	Slow int    `json:"slow,omitempty"`
}

// Summary is the record of the last days, added up.
type Summary struct {
	Days   int    `json:"days"`
	Used   []Line `json:"used"`   // pages opened and actions taken
	Faults []Line `json:"faults"` // where something went wrong
	Times  []Line `json:"times"`  // how long things took
}

// Sum adds up the days of the record from since on. Only code names it knows the shape of get through.
func Sum(days map[string]*vitals.Day, since string) Summary {
	use, faults, times := map[string]vitals.Seen{}, map[string]vitals.Seen{}, map[string]vitals.Seen{}
	add := func(m map[string]vitals.Seen, k string, x vitals.Seen) {
		s := m[k]
		s.N, s.Total, s.Max, s.Slow = s.N+x.N, s.Total+x.Total, max(s.Max, x.Max), s.Slow+x.Slow
		m[k] = s
	}
	var s Summary
	for on, d := range days {
		if on < since || d == nil {
			continue
		}
		s.Days++
		for k, x := range d.Times {
			switch {
			case used().MatchString(k):
				add(use, k, vitals.Seen{N: x.N})
			case timed().MatchString(k):
				add(times, k, x)
				if strings.HasPrefix(k, "do.") {
					add(use, k, vitals.Seen{N: x.N})
				}
			}
		}
		for k, x := range d.Errors {
			if fault().MatchString(k) {
				add(faults, k, x)
			}
		}
	}
	lines := func(m map[string]vitals.Seen) []Line {
		out := []Line{}
		for k, x := range m {
			l := Line{Name: k, N: x.N, Max: x.Max, Slow: x.Slow}
			if x.N > 0 {
				l.Avg = x.Total / int64(x.N)
			}
			out = append(out, l)
		}
		slices.SortFunc(out, func(a, b Line) int {
			if a.N != b.N {
				return b.N - a.N
			}
			return strings.Compare(a.Name, b.Name)
		})
		return out
	}
	s.Used, s.Faults, s.Times = lines(use), lines(faults), lines(times)
	return s
}

// lazy is a rule built when first needed: nothing here is looked for until the person writes a report.
func lazy(s string) func() *regexp.Regexp {
	return sync.OnceValue(func() *regexp.Regexp { return regexp.MustCompile(s) })
}

var secrets = []struct {
	re   func() *regexp.Regexp
	with string
}{
	{lazy(`(?i)\b[a-z][a-z0-9+.-]*://\S+`), "[link]"},
	{lazy(`[\p{L}\p{N}._%+-]+@[\p{L}\p{N}.-]+\.\p{L}{2,}`), "[email]"},
	// a path runs to the end of its line: folder names have spaces in them
	{lazy(`(?m)(\b[A-Za-z]:[\\/]|\\\\[^\\\s]+\\|(^|\s)~?/(home|Users)/).*$`), " [path]"},
	{lazy(`\b([0-9]{1,3}\.){3}[0-9]{1,3}\b`), "[address]"},
	{lazy(`\b([0-9A-Fa-f]{2}[:-]){5}[0-9A-Fa-f]{2}\b`), "[address]"},
	{lazy(`\b[A-Za-z0-9_-]{32,}\b`), "[key]"},
	{lazy(`\+?[0-9]([ -]?[0-9]){6,}`), "[number]"},
}

// Scrub takes out of the person's words what looks private, and the names given (the account's, the PC's). It cannot
// know every private thing, which is why the person reads the report before it goes.
func Scrub(words string, names ...string) string {
	words = strings.TrimSpace(strings.ToValidUTF8(words, ""))
	if utf8.RuneCountInString(words) > Longest {
		words = string([]rune(words)[:Longest])
	}
	for _, s := range secrets {
		words = s.re().ReplaceAllString(words, s.with)
	}
	for _, n := range names {
		if utf8.RuneCountInString(n) >= 3 {
			words = regexp.MustCompile(`(?i)`+regexp.QuoteMeta(n)).ReplaceAllString(words, "[name]")
		}
	}
	return strings.TrimSpace(words)
}

// Bug is a report of a problem, or an idea, as the person asked for it.
type Bug struct {
	Idea    bool
	Words   string
	Place   string   // one of Places, pointed at on the map
	Record  *Summary // nil leaves the record out
	Machine *Machine // nil leaves the hardware out
}

// Text is the whole report, as plain words that a person can read and paste.
func Text(a About, b Bug, names ...string) (string, error) {
	words := Scrub(b.Words, names...)
	if words == "" {
		return "", errors.New("Say what happened first")
	}
	var w strings.Builder
	kind := "Problem"
	if b.Idea {
		kind = "Idea"
	}
	fmt.Fprintf(&w, "Duskgrass: %s\n\n%s\n\nBuild: %s\n%s\n", kind, words, a.Build, a.Windows)
	if p, ok := Places[b.Place]; ok {
		fmt.Fprintf(&w, "Pointed at on the map: %s\n", p)
	}
	if m := b.Machine; m != nil {
		fmt.Fprintf(&w, "\nHardware\n  %s\n", m.CPU)
		for _, g := range m.Graphics {
			fmt.Fprintf(&w, "  %s\n", g)
		}
		fmt.Fprintf(&w, "  %d GB of memory, %d screen(s)\n", m.MemoryGB, m.Screens)
	}
	if r := b.Record; r != nil {
		fmt.Fprintf(&w, "\nFaults in the last %d day(s) with a record\n", r.Days)
		if len(r.Faults) == 0 {
			w.WriteString("  none\n")
		}
		for _, l := range r.Faults[:min(len(r.Faults), 20)] {
			fmt.Fprintf(&w, "  %s: %d\n", l.Name, l.N)
		}
		for _, l := range r.Times {
			if l.Slow > 0 {
				fmt.Fprintf(&w, "  slow: %s, %d of %d, longest %d ms\n", l.Name, l.Slow, l.N, l.Max)
			}
		}
	}
	return w.String(), nil
}

// Due says whether a usage summary may be sent: there is somewhere to send it and the last went long enough ago.
func Due(last string, now time.Time) bool {
	if To == "" {
		return false
	}
	i, err := os.Stat(last)
	return err != nil || now.Sub(i.ModTime()) >= Every
}

// Send posts one summary over https and, when it arrived, keeps the very bytes in last for the person to read.
// Nothing is added on the way: no cookie, no id of the person or the PC.
func Send(c *http.Client, body []byte, last string) error {
	if !strings.HasPrefix(To, "https://") {
		return errors.New("There is nowhere to send it")
	}
	req, err := http.NewRequest("POST", To, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "Duskgrass")
	stay := *c
	stay.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	res, err := stay.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	io.Copy(io.Discard, io.LimitReader(res.Body, 4096))
	if res.StatusCode/100 != 2 {
		return fmt.Errorf("The other end answered %d", res.StatusCode)
	}
	return os.WriteFile(last, body, 0o600)
}
