package learn

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

// Phrase is what the person's own short words meant: one thing, or a few in their order.
type Phrase struct {
	Said string `json:"said"`
	Key
	Then  []Key     `json:"then,omitempty"` // what follows the first thing
	Times int       `json:"times"`          // how often the AI chose the same for these words
	Last  time.Time `json:"last"`
	On    bool      `json:"on"` // worked out when the book is read: the person said yes to it
}

// Keys are what the words mean, in their order.
func (p Phrase) Keys() []Key { return append([]Key{p.Key}, p.Then...) }

// Book is what was learned and can't be counted again from the list of what was done. The person can read it all.
type Book struct {
	Phrases []Phrase `json:"phrases"`
	Jobs    []Job    `json:"jobs,omitempty"` // steps the person kept under a name of their own
	Never   []Key    `json:"never"`          // offers the person turned down
	// State is what the person said about each fixed function, by its id: yes, no (asked, and not yet wanted) or gone.
	State map[string]string    `json:"state,omitempty"`
	Rest  map[string]time.Time `json:"rest,omitempty"` // a pattern that failed is left alone for a while
	Saved int                  `json:"saved"`          // how often something ran without the AI
}

const (
	yes  = "yes"
	no   = "no"
	gone = "gone"
)

func id(said string) string { return "=" + said }

const (
	sure   = 2                   // the same choice this often, and the words need no AI
	unused = 60 * 24 * time.Hour // then they are forgotten
	most   = 200
)

// plain are the actions whose names mean the same every time they are said. "A bit louder" is not one.
var plain = map[string]bool{"mode": true, "app": true, "game": true, "server": true, "folder": true, "mute": true, "unmute": true}

var lock sync.Mutex

var errDamaged = errors.New("What was learned can't be read")

// words is how a phrase is told apart. A long one is a request, not a name for something, and is never kept.
func words(said string) string {
	f := strings.Fields(strings.ToLower(strings.Trim(said, " .!?")))
	if s := strings.Join(f, " "); len(f) <= 8 && len([]rune(s)) <= 80 {
		return s
	}
	return ""
}

func read(path string, now time.Time) (Book, error) {
	var b Book
	t, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return Book{State: map[string]string{}, Rest: map[string]time.Time{}}, nil
	}
	if err != nil || json.Unmarshal(t, &b) != nil {
		return Book{}, errDamaged
	}
	b.Phrases = slices.DeleteFunc(b.Phrases, func(p Phrase) bool { return now.Sub(p.Last) > unused })
	if b.State == nil {
		b.State = map[string]string{}
	}
	if b.Rest == nil {
		b.Rest = map[string]time.Time{}
	}
	for i := range b.Phrases {
		b.Phrases[i].On = b.State[id(b.Phrases[i].Said)] == yes
	}
	return b, nil
}

func write(path string, b Book) error {
	t, err := json.Marshal(b)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	if err := os.WriteFile(path+".new", t, 0o600); err != nil {
		return err
	}
	return os.Rename(path+".new", path)
}

// change reads the book, lets f change it, and writes it when f says so. A damaged book is left as it is.
func change(path string, now time.Time, f func(*Book) bool) error {
	lock.Lock()
	defer lock.Unlock()
	b, err := read(path, now)
	if err != nil || !f(&b) {
		return err
	}
	return write(path, b)
}

// Open gives the book, its words newest first.
func Open(path string, now time.Time) (Book, error) {
	lock.Lock()
	defer lock.Unlock()
	b, err := read(path, now)
	slices.SortStableFunc(b.Phrases, func(a, c Phrase) int { return c.Last.Compare(a.Last) })
	return b, err
}

func (b *Book) find(s string) int {
	return slices.IndexFunc(b.Phrases, func(p Phrase) bool { return p.Said == s })
}

// fixed says whether these may run with no AI. Sound and screen levels count only when the number was said: "a bit
// louder" means another number every time. Nothing that asks first is ever among them.
func fixed(said string, keys []Key) bool {
	for _, k := range keys {
		level := (k.Action == "volume" || k.Action == "screen") && strings.Trim(k.Name, " %") != "" && slices.Contains(strings.Fields(strings.ReplaceAll(said, "%", " ")), strings.Trim(k.Name, " %"))
		if !plain[k.Action] && !(level && len(keys) > 1) {
			return false
		}
	}
	return len(keys) > 0 && len(keys) <= 5
}

// Recall gives what the words mean, if the person said yes to that, and notes that they were used.
func Recall(path, said string, now time.Time) (keys []Key, ok bool) {
	s := words(said)
	if s == "" {
		return nil, false
	}
	change(path, now, func(b *Book) bool {
		i := b.find(s)
		// checked here too, so that a book written by anything else can't name more than Heard would have kept
		if i < 0 || !b.Phrases[i].On || !fixed(s, b.Phrases[i].Keys()) {
			return false
		}
		b.Phrases[i].Last = now
		b.Saved++
		keys, ok = b.Phrases[i].Keys(), true
		return true
	})
	return keys, ok
}

// Heard notes what the AI chose for the words. Another choice for the same words starts again, and needs a new yes.
func Heard(path, said string, k Key, now time.Time, then ...Key) error {
	s := words(said)
	p := Phrase{Said: s, Key: k, Then: then, Times: 1, Last: now}
	if s == "" || !fixed(s, p.Keys()) {
		return nil
	}
	return change(path, now, func(b *Book) bool {
		i := b.find(s)
		switch {
		case b.State[id(s)] == gone:
			return false
		case i < 0:
			b.Phrases = append(b.Phrases, p)
			b.Phrases = b.Phrases[max(0, len(b.Phrases)-most):]
		case slices.Equal(b.Phrases[i].Keys(), p.Keys()):
			b.Phrases[i].Times, b.Phrases[i].Last = b.Phrases[i].Times+1, now
		default:
			b.Phrases[i] = p
			delete(b.State, id(s))
		}
		return true
	})
}

// Known are the words that have meant the same often enough to need no AI, whether or not the person said yes yet.
func (b Book) Known() []Phrase {
	return slices.DeleteFunc(slices.Clone(b.Phrases), func(p Phrase) bool { return p.Times < sure })
}

// Drop hands the words back to the AI, after they stopped working. They can be learned and asked about again.
func Drop(path, said string, now time.Time) error {
	return change(path, now, func(b *Book) bool {
		s := words(said)
		b.Phrases = slices.DeleteFunc(b.Phrases, func(p Phrase) bool { return p.Said == s })
		delete(b.State, id(s))
		return true
	})
}

// Forget takes out one phrase for good: it is not learned or asked about again.
func Forget(path, said string, now time.Time) error {
	return change(path, now, func(b *Book) bool {
		s := words(said)
		b.Phrases = slices.DeleteFunc(b.Phrases, func(p Phrase) bool { return p.Said == s })
		b.State[id(s)] = gone
		return true
	})
}

// Never stops one thing from being offered.
func Never(path string, k Key, now time.Time) error {
	return change(path, now, func(b *Book) bool {
		if slices.Contains(b.Never, k) {
			return false
		}
		b.Never = append(b.Never, k)
		return true
	})
}

// Clear removes the book, also a damaged one, and the lists of what was done that it is counted from.
func Clear(path string, lists ...string) error {
	lock.Lock()
	defer lock.Unlock()
	for _, p := range append(lists, path) {
		if err := os.Remove(p); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	return nil
}

// Unsaved takes back one saving, for words that were recalled and then not done.
func Unsaved(path string, now time.Time) {
	change(path, now, func(b *Book) bool {
		if b.Saved == 0 {
			return false
		}
		b.Saved--
		return true
	})
}
