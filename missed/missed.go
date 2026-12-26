// Package missed keeps what the person asked for that could not be done, and the snags they noted, so that they, or later
// an AI they ask, can see what is lacking. It is a list on this PC, and nothing here sends it anywhere. A request stays
// for 30 days; a snag stays until the person takes it off, as fixed or dropped.
package missed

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

const (
	Days    = 30
	most    = 200 // entries
	longest = 500 // letters of what was asked
)

// Entry is one request or snag.
type Entry struct {
	At    time.Time `json:"at"`
	Asked string    `json:"asked"`
	Why   string    `json:"why,omitempty"`
	Snag  bool      `json:"snag,omitempty"` // something the person noticed and wants put right
}

var lock sync.Mutex

var errDamaged = errors.New("The list of what couldn't be done can't be read")

func read(path string) ([]Entry, error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	var l []Entry
	if err != nil || json.Unmarshal(b, &l) != nil {
		return nil, errDamaged
	}
	return l, nil
}

func write(path string, l []Entry) error {
	if len(l) == 0 {
		if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		return nil
	}
	b, err := json.Marshal(l)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	if err := os.WriteFile(path+".new", b, 0o600); err != nil {
		return err
	}
	return os.Rename(path+".new", path)
}

// keep leaves out requests older than 30 days.
func keep(l []Entry, now time.Time) []Entry {
	from := now.AddDate(0, 0, -Days)
	return slices.DeleteFunc(l, func(e Entry) bool { return !e.Snag && e.At.Before(from) })
}

// Add puts one request on the list. The same words again take the place of the earlier ones.
func Add(path, asked, why string, now time.Time) error {
	return add(path, Entry{At: now, Asked: asked, Why: why})
}

// Snag puts one snag on the list.
func Snag(path, words string, now time.Time) error {
	return add(path, Entry{At: now, Asked: words, Snag: true})
}

func add(path string, e Entry) error {
	asked := strings.TrimSpace(e.Asked)
	if asked == "" {
		return nil
	}
	if r := []rune(asked); len(r) > longest {
		asked = string(r[:longest])
	}
	e.Asked = asked
	lock.Lock()
	defer lock.Unlock()
	l, err := read(path)
	if err != nil {
		return err
	}
	l = slices.DeleteFunc(keep(l, e.At), func(x Entry) bool {
		if !strings.EqualFold(x.Asked, asked) {
			return false
		}
		e.Snag = e.Snag || x.Snag // a noted snag stays one
		return true
	})
	l = append(l, e)
	for len(l) > most { // requests make room first, then the oldest snag
		i := max(0, slices.IndexFunc(l, func(x Entry) bool { return !x.Snag }))
		l = slices.Delete(l, i, i+1)
	}
	return write(path, l)
}

// Drop takes one entry off the list.
func Drop(path, asked string) error {
	lock.Lock()
	defer lock.Unlock()
	l, err := read(path)
	if err != nil {
		return err
	}
	return write(path, slices.DeleteFunc(l, func(e Entry) bool { return strings.EqualFold(e.Asked, asked) }))
}

// List gives the requests, newest first, and takes the old ones off the disk.
func List(path string, now time.Time) ([]Entry, error) {
	lock.Lock()
	defer lock.Unlock()
	l, err := read(path)
	if err != nil {
		return nil, err
	}
	n := len(l)
	if l = keep(l, now); len(l) != n {
		if err := write(path, l); err != nil {
			return nil, err
		}
	}
	out := append([]Entry{}, l...)
	slices.Reverse(out)
	return out, nil
}

// Clear removes the list, also a damaged one.
func Clear(path string) error {
	lock.Lock()
	defer lock.Unlock()
	return write(path, nil)
}
