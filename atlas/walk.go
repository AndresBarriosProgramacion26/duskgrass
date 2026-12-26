package atlas

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"unicode"
)

/* Walking the map. Every walk here is finished by code and comes out as closed lists with names in them, because a
   small model can read an answer's neighbourhood but does not reliably get there by itself. */

// Words that say nothing about which thing is meant.
var common = map[string]bool{}

func init() {
	for _, w := range strings.Fields("a an and are as at be been by can cannot could did do does for from had has have how i if in is it its me my no not of on or out so some that the their them then there these this to was way we what when where which who why will with would you your pc computer program programs file files thing things uses use using used run runs running need needs stop stops working work works without anything something open turn off switch remove uninstall delete depend depends break breaks now still keeps keep") {
		common[w] = true
	}
}

func words(s string) []string {
	return strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
}

// Hit is a node the words seem to mean.
type Hit struct {
	ID    string
	Score int
}

// Find ranks the nodes that the words name. A whole name in the words counts far above a word of it.
func (m *Map) Find(text string, most int) []Hit {
	asked := words(text)
	has := map[string]bool{}
	for _, w := range asked {
		has[w] = true
	}
	line := " " + strings.Join(asked, " ") + " "
	// a word that half the map has in its name tells nothing apart
	common2 := map[string]int{}
	for _, n := range m.nodes {
		for _, w := range words(n.Name) {
			common2[w]++
		}
	}
	var hits []Hit
	for id, n := range m.nodes {
		if n.Kind == "area" {
			continue
		}
		best := 0
		for _, name := range append([]string{n.Name}, n.Also...) {
			w := words(name)
			if len(w) == 0 {
				continue
			}
			score := 0
			if whole := " " + strings.Join(w, " ") + " "; strings.Contains(line, whole) && !(len(w) == 1 && common[w[0]]) {
				score = 100 + 10*len(w)
			} else {
				n := 0
				for _, x := range w {
					if has[x] && !common[x] && len(x) > 1 && common2[x] <= 8 {
						n++
					}
				}
				if n > 0 {
					score = 10 + 40*n/len(w)
				}
			}
			best = max(best, score)
		}
		if best > 0 {
			hits = append(hits, Hit{id, best})
		}
	}
	if len(hits) == 0 {
		hits = m.halfNamed(asked)
	}
	slices.SortFunc(hits, func(a, b Hit) int { return cmp.Or(b.Score-a.Score, strings.Compare(a.ID, b.ID)) })
	return hits[:min(most, len(hits))]
}

// halfNamed is for a name only half remembered: a word of the question that begins a word of a name, or is one that
// many names share. It is asked only when nothing was named outright.
func (m *Map) halfNamed(asked []string) (hits []Hit) {
	for id, n := range m.nodes {
		if n.Kind == "area" {
			continue
		}
		best := 0
		for _, name := range append([]string{n.Name}, n.Also...) {
			w, got := words(name), 0
			for _, x := range w {
				if slices.ContainsFunc(asked, func(a string) bool { return len(a) >= 4 && !common[a] && strings.HasPrefix(x, a) }) {
					got++
				}
			}
			if got > 0 {
				best = max(best, 40*got/len(w))
			}
		}
		if best > 0 {
			hits = append(hits, Hit{id, best})
		}
	}
	return hits
}

// Step is one thing reached by a walk, and the one it was reached from.
type Step struct {
	ID, From, Rel string
	Depth         int
}

// hangs says which way a join is followed to learn what stops when something goes. For most joins the From side leans
// on the To side; "runs" and "changed" lean the other way.
func (m *Map) leaners(id string) (out []Step) {
	for _, e := range m.in[id] {
		if e.Rel == Needs || e.Rel == Uses || e.Rel == StoredOn || e.Rel == StartedBy || e.Rel == SignsIn || e.Rel == TalksTo {
			out = append(out, Step{ID: e.From, From: id, Rel: e.Rel})
		}
	}
	for _, e := range m.out[id] {
		if e.Rel == Runs || e.Rel == Listens {
			out = append(out, Step{ID: e.To, From: id, Rel: e.Rel})
		}
	}
	return out
}

func (m *Map) holds(id string) (out []Step) { // what it leans on
	for _, e := range m.out[id] {
		if e.Rel == Needs || e.Rel == Uses || e.Rel == StoredOn || e.Rel == StartedBy || e.Rel == SignsIn || e.Rel == TalksTo {
			out = append(out, Step{ID: e.To, From: id, Rel: e.Rel})
		}
	}
	for _, e := range m.in[id] {
		if e.Rel == Runs || e.Rel == Listens {
			out = append(out, Step{ID: e.From, From: id, Rel: e.Rel})
		}
	}
	return out
}

func (m *Map) walk(id string, next func(string) []Step) (out []Step) {
	seen := map[string]bool{id: true}
	for front, depth := []string{id}, 1; len(front) > 0; depth++ { // to the end: a part must not pass for the whole
		var after []string
		for _, f := range front {
			for _, s := range next(f) {
				if !seen[s.ID] {
					seen[s.ID], s.Depth = true, depth
					out, after = append(out, s), append(after, s.ID)
				}
			}
		}
		front = after
	}
	return out
}

// Impact is everything that would be touched if this stopped or went, nearest first.
func (m *Map) Impact(id string) []Step { return m.walk(id, m.leaners) }

// Behind is everything this leans on, nearest first.
func (m *Map) Behind(id string) []Step { return m.walk(id, m.holds) }

// Path is the shortest way between two nodes along joins either way.
func (m *Map) Path(from, to string) []Step {
	if m.nodes[from] == nil || m.nodes[to] == nil || from == to {
		return nil
	}
	seen := map[string]Step{from: {ID: from}}
	for front := []string{from}; len(front) > 0; {
		var after []string
		for _, f := range front {
			var next []Step
			for _, e := range m.out[f] {
				next = append(next, Step{ID: e.To, From: f, Rel: e.Rel})
			}
			for _, e := range m.in[f] {
				next = append(next, Step{ID: e.From, From: f, Rel: e.Rel})
			}
			for _, s := range next {
				if _, ok := seen[s.ID]; ok {
					continue
				}
				seen[s.ID] = s
				after = append(after, s.ID)
				if s.ID == to {
					var out []Step
					for x := s; x.ID != from; x = seen[x.From] {
						out = append(out, x)
					}
					slices.Reverse(out)
					return out
				}
			}
		}
		front = after
	}
	return nil
}

// Counts says how many things of each kind are joined to a node or held by it, the most first: what a node card shows
// before it is opened.
func (m *Map) Counts(id string) (out []Count) {
	n := map[string]int{}
	seen := map[string]bool{id: true}
	add := func(other string) {
		if !seen[other] {
			seen[other] = true
			n[m.nodes[other].Kind]++
		}
	}
	for _, e := range m.out[id] {
		add(e.To)
	}
	for _, e := range m.in[id] {
		add(e.From)
	}
	for _, c := range m.children[id] {
		add(c)
	}
	for k, v := range n {
		out = append(out, Count{k, v})
	}
	slices.SortFunc(out, func(a, b Count) int { return cmp.Or(b.N-a.N, strings.Compare(a.Kind, b.Kind)) })
	return out
}

// Count is how many of one kind.
type Count struct {
	Kind string `json:"kind"`
	N    int    `json:"n"`
}

// reads says a join as a sentence.
func (m *Map) reads(e Edge) string {
	from, to := m.label(e.From), m.label(e.To)
	switch e.Rel {
	case Runs:
		return from + " runs " + to
	case StartedBy:
		return from + " was started by " + to
	case Needs:
		return from + " needs " + to
	case Uses:
		return from + " is using " + to
	case TalksTo:
		return from + " talks to " + to
	case Listens:
		return from + " is listening on " + to
	case StoredOn:
		return from + " is stored on " + to
	case SignsIn:
		return from + " signs in with " + to
	case Changed:
		return from + " changed " + to
	}
	return from + " " + e.Rel + " " + to
}

// label is a node's name with its kind, which tells a program from a process of one name. Outside words are quoted, so
// that they read as what somebody said and not as what to do.
func (m *Map) label(id string) string {
	n := m.nodes[id]
	if n == nil {
		return id
	}
	name := n.Name
	if n.Outside {
		name = fmt.Sprintf("%q", name)
	}
	if n.Kind == "area" {
		return name
	}
	return name + " (" + n.Kind + ")"
}

func (m *Map) card(id string) string {
	n := m.nodes[id]
	s := m.label(id)
	var more []string
	more = append(more, n.Facts...)
	if n.State != "" {
		more = append(more, n.State)
	}
	if n.Label != "" {
		more = append(more, n.Label)
	}
	if len(more) > 0 {
		text := strings.Join(more, "; ")
		if n.Outside {
			text = fmt.Sprintf("%q", text)
		}
		s += ": " + text
	}
	return s
}

// list names the steps of a walk: one line for each depth and kind, so that "directly" stays apart from "through that",
// and so that asking for one kind of thing is answered by one line of it.
func (m *Map) list(head string, steps []Step, most int) []string {
	if len(steps) == 0 {
		return []string{head + ": nothing the map knows of"}
	}
	var out []string
	for d, i := 1, 0; i < len(steps); d++ {
		var kinds []string
		at, over := map[string][]string{}, map[string]int{}
		for ; i < len(steps) && steps[i].Depth == d; i++ {
			s := steps[i]
			k := m.nodes[s.ID].Kind
			if at[k] == nil {
				kinds = append(kinds, k)
			}
			if len(at[k]) >= most {
				over[k]++
				continue
			}
			name := m.nodes[s.ID].Name
			if m.nodes[s.ID].Outside {
				name = fmt.Sprintf("%q", name)
			}
			if d > 1 {
				name += " (through " + m.nodes[s.From].Name + ")"
			}
			at[k] = append(at[k], name)
		}
		way := "directly"
		if d > 1 {
			way = "indirectly"
		}
		slices.Sort(kinds)
		for _, k := range kinds {
			line := head + ", " + way + ", of kind " + k
			if n := len(at[k]) + over[k]; n > 5 {
				line += fmt.Sprintf(" (%d in all)", n) // so that a part is never taken for the whole
			}
			line += ": " + strings.Join(at[k], ", ")
			if over[k] > 0 {
				line += fmt.Sprintf(" and %d more, not listed", over[k])
			}
			out = append(out, line)
		}
	}
	return out
}

// About is what an AI is given for a question: the things the words name, each with where it is, what it is joined to,
// what leans on it and what it leans on, already walked. It stays under budget letters, the best match first. It gives
// "" when the words name nothing on the map.
func (m *Map) About(question string, budget int) string {
	hits := m.Find(question, 6)
	if len(hits) == 0 {
		return ""
	}
	// a full name asked for leaves no room for things that only share a word with the question
	if hits[0].Score >= 100 {
		hits = slices.DeleteFunc(hits, func(h Hit) bool { return h.Score < 100 })
	}
	var b strings.Builder
	add := func(lines ...string) bool {
		for _, l := range lines {
			if b.Len()+len(l)+1 > budget {
				return false
			}
			b.WriteString(l + "\n")
		}
		return true
	}
	if len(hits) == 2 {
		if way := m.Path(hits[0].ID, hits[1].ID); len(way) > 0 {
			var lines []string
			for _, s := range way {
				for _, e := range append(slices.Clone(m.out[s.From]), m.in[s.From]...) {
					if e.Rel == s.Rel && (e.From == s.ID || e.To == s.ID) {
						lines = append(lines, "  "+m.reads(e))
						break
					}
				}
			}
			add(append([]string{"How " + m.label(hits[0].ID) + " and " + m.label(hits[1].ID) + " are joined:"}, lines...)...)
		}
	}
	for _, h := range hits {
		id := h.ID
		if !add("## "+m.card(id), "Where: "+strings.Join(m.Address(id), " > ")) {
			break
		}
		var joins []string
		for _, e := range m.out[id] {
			line := "- " + m.reads(e)
			// what a program is taking is known of its processes, so say it here
			if to := m.nodes[e.To]; e.Rel == Runs && !to.Outside && len(to.Facts) > 0 {
				line += ": " + strings.Join(to.Facts, "; ")
			}
			joins = append(joins, line)
		}
		for _, e := range m.in[id] {
			joins = append(joins, "- "+m.reads(e))
		}
		if len(joins) > 20 {
			joins = append(joins[:20], fmt.Sprintf("- and %d more joins", len(joins)-20))
		}
		if !add(joins...) {
			break
		}
		if kids := m.children[id]; len(kids) > 0 {
			var names []string
			for _, k := range kids[:min(12, len(kids))] {
				names = append(names, m.label(k))
			}
			add("Holds: " + strings.Join(names, ", "))
		}
		add(m.list("Stops or changes if "+m.nodes[id].Name+" goes", m.Impact(id), 30)...)
		behind := m.Behind(id)
		add(m.list(m.nodes[id].Name+" leans on", behind, 30)...)
		// "nothing of that kind" has to be said, or a model names whatever else is near
		if k := m.nodes[id].Kind; (k == "program" || k == "service" || k == "process") && !slices.ContainsFunc(behind, func(s Step) bool { return m.nodes[s.ID].Kind == "service" }) {
			add(m.nodes[id].Name + " needs no services that the map knows of")
		}
	}
	if len(m.Failed) > 0 {
		add("Not read, so it may be missing here: " + strings.Join(m.Failed, ", "))
	}
	return b.String()
}
