package learn

import (
	"slices"
	"strings"
	"time"
)

/* Fixed functions: what the AI has solved the same way often enough, done from then on with no AI. There are two kinds.
   Words that always meant the same (see Heard), and patterns: when the AI read "fire up X" as opening X for three
   different programs, "fire up" and any program's name opens it. Both start only with the person's yes, and both can be
   taken away. A pattern is made only if it gives the AI's own answer on every recorded case it covers. */

// Spoken is how a thing is named in words, such as a mode's name. Empty means it has no spoken name.
type Spoken func(Key) string

// Function is a pattern, with the words it was made from.
type Function struct {
	ID     string   `json:"id"`
	Before string   `json:"before"`
	After  string   `json:"after"`
	Action string   `json:"what"`
	From   []string `json:"from"`
	On     bool     `json:"on"`
}

const (
	cases = 3 // different names before a pattern is one
	rests = 7 * 24 * time.Hour
)

// named are the actions whose name can stand in a pattern.
var named = map[string]bool{"mode": true, "app": true, "game": true}

// split cuts said around name, at word boundaries.
func split(said, name string) (before, after string, ok bool) {
	before, after, ok = strings.Cut(" "+said+" ", " "+name+" ")
	return strings.TrimSpace(before), strings.TrimSpace(after), ok && name != ""
}

// slot gives what stands where the name goes, when said fits the pattern.
func (f Function) slot(said string) (string, bool) {
	s, ok := " "+said+" ", true
	if f.Before != "" {
		s, ok = strings.CutPrefix(s, " "+f.Before+" ")
		s = " " + s
	}
	if ok && f.After != "" {
		s, ok = strings.CutSuffix(s, " "+f.After+" ")
		s += " "
	}
	s = strings.TrimSpace(s)
	return s, ok && s != ""
}

// Functions works out the patterns from what was heard. Nothing but the person's yes or no is stored about them.
func (b Book) Functions(spoken Spoken, now time.Time) []Function {
	found := map[string]*Function{}
	names := map[string]map[string]bool{}
	for _, p := range b.Phrases {
		if len(p.Then) != 0 || !named[p.Action] {
			continue
		}
		name := words(spoken(p.Key))
		before, after, ok := split(p.Said, name)
		if !ok || before == "" && after == "" {
			continue
		}
		key := "~" + before + " {} " + after + "|" + p.Action
		if found[key] == nil {
			found[key] = &Function{ID: key, Before: before, After: after, Action: p.Action, On: b.State[key] == yes}
			names[key] = map[string]bool{}
		}
		found[key].From = append(found[key].From, p.Said)
		names[key][name] = true
	}
	var out []Function
	for key, f := range found {
		if len(names[key]) < cases || b.State[key] == gone || now.Before(b.Rest[key]) {
			continue
		}
		// every recorded case it covers must come out the way the AI had it
		if !slices.ContainsFunc(b.Phrases, func(p Phrase) bool {
			s, fits := f.slot(p.Said)
			return fits && (len(p.Then) != 0 || p.Action != f.Action || words(spoken(p.Key)) != s)
		}) {
			slices.Sort(f.From)
			out = append(out, *f)
		}
	}
	slices.SortFunc(out, func(a, c Function) int { return strings.Compare(a.ID, c.ID) })
	return out
}

// Match gives what a pattern the person said yes to makes of the words. find says whether there is a thing of that kind
// by that spoken name. When two patterns would do different things, neither does.
func Match(path, said string, spoken Spoken, find func(action, name string) (Key, bool), now time.Time) (k Key, by string, ok bool) {
	s := words(said)
	if s == "" {
		return k, "", false
	}
	change(path, now, func(b *Book) bool {
		if b.find(s) >= 0 || b.State[id(s)] == gone { // these words have a meaning of their own, or were taken away
			return false
		}
		for _, f := range b.Functions(spoken, now) {
			name, fits := f.slot(s)
			if !f.On || !fits || !named[f.Action] {
				continue
			}
			got, there := find(f.Action, name)
			if !there || got.Action != f.Action {
				continue
			}
			if ok && got != k {
				k, ok = Key{}, false
				return false
			}
			k, by, ok = got, f.ID, true
		}
		if ok {
			b.Saved++
		}
		return ok
	})
	return k, by, ok
}

// Proposal is a function that could start, and has not been asked about.
type Proposal struct {
	ID    string
	Words *Phrase
	Like  *Function
}

// Propose gives one function to ask the person about, and notes that it was asked, so that it is asked once.
func Propose(path string, spoken Spoken, now time.Time) (p Proposal, ok bool) {
	change(path, now, func(b *Book) bool {
		for _, f := range b.Functions(spoken, now) {
			if b.State[f.ID] == "" {
				p, ok = Proposal{ID: f.ID, Like: &f}, true
				break
			}
		}
		if !ok {
			for _, x := range b.Known() {
				if b.State[id(x.Said)] == "" {
					p, ok = Proposal{ID: id(x.Said), Words: &x}, true
					break
				}
			}
		}
		if ok {
			b.State[p.ID] = no
		}
		return ok
	})
	return p, ok
}

// Use is the person's yes to a function.
func Use(path, fn string, now time.Time) error {
	return change(path, now, func(b *Book) bool {
		if b.State[fn] == gone {
			return false
		}
		b.State[fn] = yes
		delete(b.Rest, fn)
		return true
	})
}

// Remove takes a function away for good.
func Remove(path, fn string, now time.Time) error {
	if said, ok := strings.CutPrefix(fn, "="); ok {
		return Forget(path, said, now)
	}
	return change(path, now, func(b *Book) bool {
		b.State[fn] = gone
		return true
	})
}

// Failed leaves a pattern that did not work to the AI for a week.
func Failed(path, fn string, now time.Time) error {
	return change(path, now, func(b *Book) bool {
		b.Rest[fn] = now.Add(rests)
		return true
	})
}
