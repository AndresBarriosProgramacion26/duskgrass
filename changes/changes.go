// Package changes remembers how this PC was set up at the last look and notes what is different now, so that
// "what changed?" has an answer. It holds no record of what the person did, only of settings and parts.
package changes

import (
	"cmp"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Item is one standing fact about the PC. Key names it from one look to the next; Name is what the person reads.
type Item struct {
	Kind  string `json:"kind"`
	Key   string `json:"key"`
	Name  string `json:"name"`
	Value string `json:"value"`
	Back  string `json:"back,omitempty"` // how to write it again, when that can be done
	Open  string `json:"open,omitempty"` // where Windows changes it, for when Duskgrass can't
}

// Change happened some time after Since and was noticed at Seen. From is empty for something new, To for something gone.
type Change struct {
	Since time.Time `json:"since"`
	Seen  time.Time `json:"seen"`
	Kind  string    `json:"kind"`
	Name  string    `json:"name"`
	From  string    `json:"from,omitempty"`
	To    string    `json:"to,omitempty"`
	Key   string    `json:"key,omitempty"`
	Back  string    `json:"back,omitempty"` // Item.Back as it was before the change
	Open  string    `json:"open,omitempty"`
	By    string    `json:"by,omitempty"` // who made it, when that is known
}

// Most is how many changes are kept.
const Most = 200

type file struct {
	Looked  map[string]time.Time `json:"looked"` // by kind
	Items   []Item               `json:"items"`
	Changes []Change             `json:"changes"`
}

var mu sync.Mutex

// Look compares what is there now with the last look, keeps both in path, and returns the changes, newest first.
// A kind with no items was not read this time: what was known of it stays, and nothing is called gone.
func Look(path string, now time.Time, items []Item) ([]Change, error) {
	mu.Lock()
	defer mu.Unlock()
	var f file
	b, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	if err == nil && json.Unmarshal(b, &f) != nil {
		f = file{} // a damaged record starts over
	}
	if f.Looked == nil {
		f.Looked = map[string]time.Time{}
	}
	items = apart(items)
	read := map[string]bool{}
	for _, i := range items {
		read[i.Kind] = true
	}
	old, next := map[[2]string]Item{}, []Item{}
	for _, i := range f.Items {
		if read[i.Kind] {
			old[[2]string{i.Kind, i.Key}] = i
		} else {
			next = append(next, i)
		}
	}
	var found []Change
	note := func(i Item, from, to, back string) {
		if since, known := f.Looked[i.Kind]; known { // the first look at a kind is only the starting point
			found = append(found, Change{Since: since, Seen: now, Kind: i.Kind, Name: i.Name, From: from, To: to, Key: i.Key, Back: back, Open: i.Open})
		}
	}
	for _, i := range items {
		k := [2]string{i.Kind, i.Key}
		was, had := old[k]
		delete(old, k)
		next = append(next, i)
		if !had {
			note(i, "", i.Value, "")
		} else if was.Value != i.Value {
			note(i, was.Value, i.Value, was.Back)
		}
	}
	for _, i := range old {
		note(i, i.Value, "", i.Back)
	}
	for kind := range read {
		f.Looked[kind] = now
	}
	order := func(a, b Change) int { return strings.Compare(a.Kind+"\x00"+a.Name, b.Kind+"\x00"+b.Name) }
	slices.SortFunc(found, order)
	f.Items = next
	f.Changes = append(found, f.Changes...)
	if len(f.Changes) > Most {
		f.Changes = f.Changes[:Most]
	}
	return f.Changes, write(path, f)
}

// List is the changes noted so far, newest first, without looking again.
func List(path string) []Change {
	mu.Lock()
	defer mu.Unlock()
	var f file
	if b, err := os.ReadFile(path); err == nil {
		json.Unmarshal(b, &f)
	}
	return f.Changes
}

// Credit says who made the changes noticed at since or later, of these kinds, that have nobody yet. With a name given,
// only changes of something whose name holds it, or that it holds, are meant.
func Credit(path string, since time.Time, kinds []string, name, by string) error {
	mu.Lock()
	defer mu.Unlock()
	var f file
	b, err := os.ReadFile(path)
	if err != nil || json.Unmarshal(b, &f) != nil {
		return err
	}
	for i := range f.Changes {
		if c := &f.Changes[i]; !c.Seen.Before(since) && c.By == "" && slices.Contains(kinds, c.Kind) && (name == "" || holds(c.Name, name) || holds(name, c.Name)) {
			c.By = by
		}
	}
	return write(path, f)
}

func holds(a, b string) bool {
	return b != "" && strings.Contains(strings.ToLower(a), strings.ToLower(b))
}

func write(path string, f file) error {
	b, err := json.Marshal(f)
	if err != nil {
		return err
	}
	if err = os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	if err = os.WriteFile(path+".new", b, 0o600); err != nil {
		return err
	}
	return os.Rename(path+".new", path)
}

// Forget removes the changes and the last look, so the next look is a new starting point.
func Forget(path string) error {
	mu.Lock()
	defer mu.Unlock()
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return errors.New("The record of what changed could not be removed")
	}
	return nil
}

// apart gives items that share a key one each, such as a program that starts with Windows from two places.
func apart(items []Item) []Item {
	items = slices.Clone(items)
	slices.SortFunc(items, func(a, b Item) int {
		return cmp.Or(strings.Compare(a.Kind, b.Kind), strings.Compare(a.Key, b.Key), strings.Compare(a.Value, b.Value))
	})
	n := map[[2]string]int{}
	for i, it := range items {
		k := [2]string{it.Kind, it.Key}
		if n[k]++; n[k] > 1 {
			items[i].Key += "\x00" + strconv.Itoa(n[k])
		}
	}
	return items
}

// Lines says each change in one line, with the times it happened between.
func Lines(list []Change) (out []string) {
	const when = "2 Jan 15:04"
	for _, c := range list {
		what := c.From + " → " + c.To
		switch {
		case c.From == "":
			what = "new, " + c.To
		case c.To == "":
			what = "gone"
		}
		out = append(out, c.Kind+" "+c.Name+": "+what+" (between "+c.Since.Format(when)+" and "+c.Seen.Format(when)+")")
	}
	return
}
