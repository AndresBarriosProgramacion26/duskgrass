// Package shelf keeps what the Library page remembers: what was hidden from it, what was opened from it, and which games
// the person had the missing details of filled in.
// It never touches a file of a game, a program or the person: hiding is only a line in the list.
package shelf

import (
	"cmp"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
)

const (
	mostOpened = 100
	mostHidden = 2000
	mostFilled = 500 // what one question to the lookup can hold
)

// Data is what is kept. A key is "game:" and a Steam number, or "app:" and the program's name.
type Data struct {
	Hidden []string         `json:"hidden"`
	Opened map[string]int64 `json:"opened"` // key to the time, in seconds
	Filled []string         `json:"filled"` // games whose looked-up details are shown
}

type Book struct {
	Path string
	mu   sync.Mutex
}

var errKey = errors.New("That is not in the library")

func valid(key string) bool {
	kind, id, ok := strings.Cut(key, ":")
	return ok && (kind == "game" || kind == "app") && id != "" && len(key) <= 300 && !strings.ContainsAny(id, "\r\n\x00")
}

// Read gives what is kept. No file yet, or one that can't be read, is an empty list.
func (b *Book) Read() Data {
	b.mu.Lock()
	defer b.mu.Unlock()
	d, _ := b.read()
	return d
}

func (b *Book) read() (Data, error) {
	d := Data{}
	raw, err := os.ReadFile(b.Path)
	if err == nil {
		err = json.Unmarshal(raw, &d)
	} else if errors.Is(err, fs.ErrNotExist) {
		err = nil
	}
	if d.Hidden == nil {
		d.Hidden = []string{}
	}
	if d.Filled == nil {
		d.Filled = []string{}
	}
	if d.Opened == nil {
		d.Opened = map[string]int64{}
	}
	return d, err
}

func (b *Book) change(f func(*Data)) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	d, err := b.read()
	if err != nil { // a list that can't be read is left as it is, not written over
		return err
	}
	f(&d)
	raw, err := json.Marshal(d)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(b.Path), 0o700); err != nil {
		return err
	}
	if err := os.WriteFile(b.Path+".new", raw, 0o600); err != nil {
		return err
	}
	return os.Rename(b.Path+".new", b.Path)
}

// Hide takes one thing off the shelves. Show puts it back.
func (b *Book) Hide(key string) error {
	if !valid(key) {
		return errKey
	}
	return b.change(func(d *Data) {
		if !slices.Contains(d.Hidden, key) && len(d.Hidden) < mostHidden {
			d.Hidden = append(d.Hidden, key)
		}
	})
}

func (b *Book) Show(key string) error {
	if !valid(key) {
		return errKey
	}
	return b.change(func(d *Data) {
		d.Hidden = slices.DeleteFunc(d.Hidden, func(k string) bool { return k == key })
	})
}

// Fill notes that the person had a game's missing details filled in. Unfill takes it back. The values are the lookup's to
// keep; this is only the list of where they are shown.
func (b *Book) Fill(key string) error {
	if !valid(key) || !strings.HasPrefix(key, "game:") {
		return errKey
	}
	return b.change(func(d *Data) {
		if !slices.Contains(d.Filled, key) && len(d.Filled) < mostFilled {
			d.Filled = append(d.Filled, key)
		}
	})
}

func (b *Book) Unfill(key string) error {
	if !valid(key) {
		return errKey
	}
	return b.change(func(d *Data) {
		d.Filled = slices.DeleteFunc(d.Filled, func(k string) bool { return k == key })
	})
}

// UnfillAll empties that list, for when looking things up is switched off.
func (b *Book) UnfillAll() error {
	return b.change(func(d *Data) { d.Filled = []string{} })
}

// Opened notes that something was opened from the library. Only the newest are kept.
func (b *Book) Opened(key string, at int64) error {
	if !valid(key) {
		return errKey
	}
	return b.change(func(d *Data) {
		d.Opened[key] = at
		if len(d.Opened) <= mostOpened {
			return
		}
		keys := make([]string, 0, len(d.Opened))
		for k := range d.Opened {
			keys = append(keys, k)
		}
		slices.SortFunc(keys, func(a, b string) int { return cmp.Compare(d.Opened[b], d.Opened[a]) })
		for _, k := range keys[mostOpened:] {
			delete(d.Opened, k)
		}
	})
}

// ForgetOpened drops what was opened. What is hidden stays hidden.
func (b *Book) ForgetOpened() error {
	return b.change(func(d *Data) { d.Opened = map[string]int64{} })
}

// Cover finds the upright picture Steam keeps of a game in its own folder, which is only read.
// Steam has laid these out in three ways over the years.
func Cover(steam, id string) (string, bool) {
	if steam == "" || id == "" || len(id) > 10 || strings.Trim(id, "0123456789") != "" {
		return "", false
	}
	cache := filepath.Join(steam, "appcache", "librarycache")
	found := []string{filepath.Join(cache, id+"_library_600x900.jpg")}
	for _, name := range []string{"library_600x900.jpg", "library_capsule.jpg"} {
		found = append(found, filepath.Join(cache, id, name))
		entries, _ := os.ReadDir(filepath.Join(cache, id))
		for _, e := range entries {
			if e.IsDir() {
				found = append(found, filepath.Join(cache, id, e.Name(), name))
			}
		}
	}
	for _, p := range found {
		if s, err := os.Lstat(p); err == nil && s.Mode().IsRegular() && s.Size() > 0 && s.Size() <= 5<<20 {
			return p, true
		}
	}
	return "", false
}
