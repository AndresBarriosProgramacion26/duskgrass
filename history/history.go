// Package history is the record of what was changed and what was kept to take it back: one JSON line for each thing that
// happened, a file for each month, so that the oldest goes by deleting a file. Lines are only ever added. Taking something
// back is a line of its own that names the one it undoes.
package history

import (
	"bufio"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"sync"
	"sync/atomic"
	"time"
)

// Copy is one thing kept to take a change back. Its sum lets the same copy be stored once.
type Copy struct {
	Path string `json:"path"`
	Size int64  `json:"size"`
	Sum  string `json:"sha256,omitempty"`
}

// Item is one thing a file step placed or threw away: enough to take it back, and to leave it alone when it has changed.
type Item struct {
	From   string    `json:"from,omitempty"` // where it was, or nothing when the step made it
	To     string    `json:"to,omitempty"`
	Size   int64     `json:"size,omitempty"`
	Time   time.Time `json:"time,omitzero"` // the file's own time as the step left it
	Folder bool      `json:"folder,omitempty"`
	Bin    string    `json:"bin,omitempty"` // its name in the Recycle Bin
}

// Event is one change.
type Event struct {
	ID      string    `json:"id"`
	Group   string    `json:"group,omitempty"` // changes made by one action share it
	At      time.Time `json:"at"`
	Who     string    `json:"who"`    // you, or the name of an AI that asked and got a yes
	Source  string    `json:"source"` // how it is known: done by Duskgrass, read from Windows, or said by an AI
	Kind    string    `json:"kind"`   // program, driver, windows-update, or anything else a part writes
	Name    string    `json:"name"`
	Key     string    `json:"key,omitempty"` // what its source calls it
	From    string    `json:"from,omitempty"`
	To      string    `json:"to,omitempty"`
	Touched []string  `json:"touched,omitempty"` // other things it changed or converted, such as a program's data folder
	Kept    []Copy    `json:"kept,omitempty"`
	Items   []Item    `json:"items,omitempty"`   // what a file step did
	NoWay   string    `json:"noway,omitempty"`   // why it can't be taken back, or nothing
	Undoes  string    `json:"undoes,omitempty"`  // the event this one took back
	Removal string    `json:"removal,omitempty"` // what removing Duskgrass does to the change: stays or reverses
}

var mu sync.Mutex

var sequence atomic.Uint32

// NewID names a line by its time, and by a count, as Windows' clock can give two lines the same time.
func NewID(at time.Time) string {
	return strconv.FormatInt(at.UnixNano(), 36) + "-" + strconv.FormatUint(uint64(sequence.Add(1)), 36)
}

// Add writes one event into its month's file in dir, and returns its id.
func Add(dir string, e Event) (string, error) {
	mu.Lock()
	defer mu.Unlock()
	if e.At.IsZero() {
		e.At = time.Now()
	}
	if e.ID == "" {
		e.ID = NewID(e.At)
	}
	b, err := json.Marshal(e)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	f, err := os.OpenFile(filepath.Join(dir, e.At.UTC().Format("2006-01")+".jsonl"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return "", err
	}
	_, err = f.Write(append([]byte{'\n'}, append(b, '\n')...)) // a line cut off before this one stays alone
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	return e.ID, err
}

func months(dir string) []string {
	l, _ := filepath.Glob(filepath.Join(dir, "[0-9][0-9][0-9][0-9]-[0-9][0-9].jsonl"))
	slices.Sort(l)
	return l
}

// Read gives the events, newest first. A damaged line is left out.
func Read(dir string) []Event {
	mu.Lock()
	defer mu.Unlock()
	out := []Event{}
	for _, path := range months(dir) {
		f, err := os.Open(path)
		if err != nil {
			continue
		}
		s := bufio.NewScanner(f)
		s.Buffer(nil, 16<<20) // a step with many files is one long line
		for s.Scan() {
			var e Event
			if json.Unmarshal(s.Bytes(), &e) == nil && e.ID != "" {
				out = append(out, e)
			}
		}
		f.Close()
	}
	slices.Reverse(out)
	return out
}

// Open lists what can still be taken back: the newest change of each thing, unless it was taken back or there is no way.
func Open(events []Event) []Event {
	out, seen := []Event{}, map[string]bool{}
	for _, e := range events { // newest first
		k := e.Kind + "\x00" + e.Key
		if !seen[k] && e.Undoes == "" && e.NoWay == "" {
			out = append(out, e)
		}
		seen[k] = true
	}
	return out
}

// Clear removes every month. Anything else in dir stays.
func Clear(dir string) error {
	mu.Lock()
	defer mu.Unlock()
	for _, path := range months(dir) {
		if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	return nil
}
