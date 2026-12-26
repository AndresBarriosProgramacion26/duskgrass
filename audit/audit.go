// Package audit keeps the list of what AIs did, so that a change to it shows. Every line holds a mark made from the line
// before it and from its own words, and a file beside the list holds the last mark and the count. A line that was edited,
// taken out, moved or cut off the end no longer fits.
//
// This shows that the list was changed by something that did not redo the marks. A program that runs as the same person
// and knows the format could redo them all; keeping it from that needs a second machine.
//
// The list holds who, which tool and how it went. It never holds what was asked, found or said.
package audit

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"sync"
	"time"

	"field/journal"
)

// Entry is one line.
type Entry struct {
	At   string `json:"at"`
	Who  string `json:"who"`
	What string `json:"what"`
	How  string `json:"how"`
	Prev string `json:"prev"`
	Mark string `json:"mark"`
}

func (e Entry) mark() string {
	b, _ := json.Marshal([]string{e.Prev, e.At, e.Who, e.What, e.How})
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}

type head struct {
	From  string `json:"from"` // the mark the first line follows, after an older part was put away
	Last  string `json:"last"`
	Count int    `json:"count"`
}

const largest = 1 << 20

// Log is the list in the file at Path.
type Log struct {
	Path string
	mu   sync.Mutex
}

func (l *Log) head() (h head, err error) {
	b, err := os.ReadFile(l.Path + ".head")
	if errors.Is(err, fs.ErrNotExist) {
		return h, nil
	}
	if err == nil {
		err = json.Unmarshal(b, &h)
	}
	return h, err
}

// Add writes one line at the end.
func (l *Log) Add(who, what, how string, now time.Time) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	h, err := l.head()
	if err != nil {
		h = head{Last: "lost"} // the break stays visible, and what happens now is still written
	}
	if i, err := os.Stat(l.Path); err == nil && i.Size() > largest {
		if err := os.Rename(l.Path, l.Path+".old"); err != nil {
			return err
		}
		h.From, h.Count = h.Last, 0
	}
	e := Entry{At: now.Format(time.RFC3339), Who: who, What: what, How: how, Prev: h.Last}
	e.Mark = e.mark()
	b, err := json.Marshal(e)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(l.Path, os.O_CREATE|os.O_APPEND|os.O_RDWR, 0o600)
	if err != nil {
		return err
	}
	err = journal.Append(f, b)
	if err = errors.Join(err, f.Close()); err != nil {
		return err
	}
	h.Last, h.Count = e.Mark, h.Count+1
	t, err := json.Marshal(h)
	if err != nil {
		return err
	}
	if err := os.WriteFile(l.Path+".head.new", t, 0o600); err != nil {
		return err
	}
	return os.Rename(l.Path+".head.new", l.Path+".head")
}

// Read gives the lines, and whether they all still fit.
func (l *Log) Read() (list []Entry, whole bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	h, err := l.head()
	whole = err == nil
	f, err := os.Open(l.Path)
	if err != nil {
		return nil, whole && errors.Is(err, fs.ErrNotExist) && h.Count == 0
	}
	defer f.Close()
	last := h.From
	s := bufio.NewScanner(f)
	for s.Scan() {
		var e Entry
		if json.Unmarshal(s.Bytes(), &e) != nil || e.Prev != last || e.Mark != e.mark() {
			whole = false
		}
		last = e.Mark
		list = append(list, e)
	}
	return list, whole && s.Err() == nil && last == h.Last && len(list) == h.Count
}

// Clear removes the list and starts again.
func (l *Log) Clear() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	var errs []error
	for _, p := range []string{l.Path, l.Path + ".old", l.Path + ".head"} {
		if err := os.Remove(p); err != nil && !errors.Is(err, fs.ErrNotExist) {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}
