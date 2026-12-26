package headless

import (
	"cmp"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Card is what a program said, ready to be drawn in Duskgrass's own look.
type Card struct {
	Program string   `json:"program"`
	Title   string   `json:"title"`
	Note    string   `json:"note,omitempty"`
	Rows    []Row    `json:"rows"`
	Buttons []Button `json:"buttons"`
}

type Row struct {
	Name    string   `json:"name"`
	Detail  string   `json:"detail,omitempty"`
	Buttons []Button `json:"buttons,omitempty"`
}

// Button runs another ability of the same program.
type Button struct {
	Label string `json:"label"`
	Do    string `json:"do"` // program-ability
	Name  string `json:"name,omitempty"`
	Reads bool   `json:"reads,omitempty"` // only shows something, so the page opens it
}

// Lines is the card as plain words, for an AI that the person lets see it.
func (c Card) Lines() []string {
	l := []string{c.Program + ": " + c.Title}
	if c.Note != "" {
		l = append(l, c.Note)
	}
	for _, r := range c.Rows {
		s := r.Name
		if r.Detail != "" {
			s += " (" + r.Detail + ")"
		}
		l = append(l, s)
	}
	return l
}

const (
	mostRows = 60
	mostText = 200
)

var hole = regexp.MustCompile(`\{([A-Za-z0-9_./-]+)(?:\|([^{}]*))?\}`)

// at follows a path such as a.b into decoded JSON.
func at(v any, path string) any {
	for _, k := range strings.Split(path, ".") {
		m, ok := v.(map[string]any)
		if !ok {
			return nil
		}
		v = m[k]
	}
	return v
}

func word(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	case bool:
		return strconv.FormatBool(x)
	}
	return ""
}

// fill puts values into a text and drops the parts between · that are left empty.
func fill(text string, v any) string {
	var out []string
	for _, part := range strings.Split(text, " · ") {
		holes, filled := 0, 0
		s := hole.ReplaceAllStringFunc(part, func(h string) string {
			m := hole.FindStringSubmatch(h)
			holes++
			got := filter(word(at(v, m[1])), at(v, m[1]), m[2])
			if got != "" {
				filled++
			}
			return got
		})
		if holes == 0 || filled > 0 {
			out = append(out, strings.TrimSpace(s))
		}
	}
	// a name from another program must not draw a second line or run on for ever
	r := []rune(strings.Join(strings.Fields(strings.Join(out, " · ")), " "))
	if len(r) > mostText {
		r = append(r[:mostText-1], '…')
	}
	return string(r)
}

func filter(s string, v any, f string) string {
	switch {
	case f == "":
		return s
	case f == "bytes":
		n, ok := v.(float64)
		if !ok {
			return ""
		}
		if n >= 1<<30 {
			return fmt.Sprintf("%.1f GB", n/(1<<30))
		}
		return fmt.Sprintf("%.0f MB", n/(1<<20))
	case strings.HasPrefix(f, "or="):
		return cmp.Or(s, f[3:])
	}
	for _, pair := range strings.Split(f, ";") {
		if from, to, ok := strings.Cut(pair, "="); ok && from == s {
			return to
		}
	}
	return s
}

// list gives the entries a path points at. A last part * takes every member of an object, in order of its keys.
func list(v any, path string) []any {
	if before, ok := strings.CutSuffix(path, ".*"); ok {
		m, _ := at(v, before).(map[string]any)
		var l []any
		for _, k := range slices.Sorted(maps.Keys(m)) {
			l = append(l, m[k])
		}
		return l
	}
	l, _ := at(v, path).([]any)
	return l
}

func (p Program) button(id, name string) Button {
	a, _ := p.Ability(id)
	return Button{Label: a.Label, Do: p.ID + "-" + a.ID, Name: name, Reads: a.Level == "reads"}
}

// holds says whether a condition such as path=value is met; an empty one always is.
func holds(when string, v any) bool {
	k, want, ok := strings.Cut(when, "=")
	return !ok || word(at(v, k)) == want
}

// card turns an answer into what is drawn.
func (p Program) card(s *Show, v any) Card {
	c := Card{Program: p.Heading(), Title: fill(s.Title, v), Note: fill(s.Note, v), Rows: []Row{}, Buttons: []Button{}}
	if s.Rows == "" {
		if holds(s.When["detail"], v) {
			c.Note = strings.Trim(c.Note+" · "+fill(s.Detail, v), " ·")
		}
	} else {
		all := list(v, s.Rows)
		for _, e := range all[:min(len(all), mostRows)] {
			r := Row{Name: fill(s.Name, e), Detail: fill(s.Detail, e)}
			for _, id := range slices.Sorted(maps.Keys(s.Row)) {
				r.Buttons = append(r.Buttons, p.button(id, fill(s.Row[id], e)))
			}
			c.Rows = append(c.Rows, r)
		}
		if len(all) == 0 {
			c.Note = s.Empty
		} else if len(all) > mostRows {
			c.Note = fmt.Sprintf("%d of %d shown", mostRows, len(all))
		}
	}
	for _, id := range s.Buttons {
		if !holds(s.When[id], v) {
			continue
		}
		c.Buttons = append(c.Buttons, p.button(id, ""))
	}
	return c
}
