// Package records is lists of the person's own: warranties, subscriptions, clients, anything. A list needs no setting
// up beyond a name, a record is one line of plain words, and a value that names another record links the two.
//
// The ideas are the Frappe framework's (records described as data, links that are followed both ways, nothing removed
// without saying what points at it) and ERPNext's ledger (a line is never edited, only added to). The code is our own.
package records

import (
	"bufio"
	"encoding/json"
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"field/journal"
)

// Record is one thing in a list.
type Record struct {
	List   string            `json:"list"`
	Name   string            `json:"name"`
	Fields map[string]string `json:"fields,omitempty"`
}

// line is one change. "undo" takes back the newest change that still counts.
type line struct {
	Op     string            `json:"op"` // list, put, drop, droplist or undo
	List   string            `json:"list,omitempty"`
	Name   string            `json:"name,omitempty"`
	Fields map[string]string `json:"fields,omitempty"`
	At     time.Time         `json:"at"`
}

// All is every list and what is in it, as it stands.
type All struct {
	Lists   []string
	Records []Record
}

// Book is the file with every change. Its zero value with a Path is ready.
type Book struct {
	Path string
	mu   sync.Mutex
}

const (
	mostRecords = 2000
	mostValue   = 200
)

var errRead = errors.New("Your lists could not be read, so nothing was changed")

func (b *Book) lines() (l []line, err error) {
	f, err := os.Open(b.Path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, errRead
	}
	defer f.Close()
	s := bufio.NewScanner(f)
	s.Buffer(make([]byte, 64<<10), 1<<20)
	for s.Scan() {
		var x line
		if json.Unmarshal(s.Bytes(), &x) != nil {
			continue // a line cut short by a power cut
		}
		if x.Op == "undo" {
			if len(l) > 0 {
				l = l[:len(l)-1]
			}
			continue
		}
		l = append(l, x)
	}
	if s.Err() != nil {
		return nil, errRead
	}
	return l, nil
}

func state(lines []line) (a All) {
	at := func(list, name string) int {
		return slices.IndexFunc(a.Records, func(r Record) bool { return r.List == list && strings.EqualFold(r.Name, name) })
	}
	for _, x := range lines {
		switch x.Op {
		case "list":
			if !slices.Contains(a.Lists, x.List) {
				a.Lists = append(a.Lists, x.List)
			}
		case "droplist":
			a.Lists = slices.DeleteFunc(a.Lists, func(s string) bool { return s == x.List })
			a.Records = slices.DeleteFunc(a.Records, func(r Record) bool { return r.List == x.List })
		case "put":
			if i := at(x.List, x.Name); i >= 0 {
				maps.Copy(a.Records[i].Fields, x.Fields)
			} else {
				f := map[string]string{}
				maps.Copy(f, x.Fields)
				a.Records = append(a.Records, Record{x.List, x.Name, f})
			}
		case "drop":
			if i := at(x.List, x.Name); i >= 0 {
				a.Records = slices.Delete(a.Records, i, i+1)
			}
		}
	}
	return a
}

// Read gives everything as it stands.
func (b *Book) Read() (All, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	l, err := b.lines()
	return state(l), err
}

func (b *Book) add(x line) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	l, err := b.lines()
	if err != nil {
		return err
	}
	switch {
	case x.Op == "undo" && len(l) == 0:
		return errors.New("There is nothing to undo in your lists")
	case x.Op == "put" && len(state(l).Records) >= mostRecords:
		return errors.New("Your lists are full")
	}
	x.At = time.Now()
	raw, err := json.Marshal(x)
	if err != nil {
		return err
	}
	os.MkdirAll(filepath.Dir(b.Path), 0o700)
	f, err := os.OpenFile(b.Path, os.O_CREATE|os.O_APPEND|os.O_RDWR, 0o600)
	if err != nil {
		return errors.New("It could not be written down")
	}
	defer f.Close()
	return journal.Append(f, raw)
}

func (b *Book) Make(list string) error { return b.add(line{Op: "list", List: list}) }
func (b *Book) Put(r Record) error {
	return b.add(line{Op: "put", List: r.List, Name: r.Name, Fields: r.Fields})
}
func (b *Book) Drop(list, name string) error {
	return b.add(line{Op: "drop", List: list, Name: name})
}
func (b *Book) DropList(list string) error { return b.add(line{Op: "droplist", List: list}) }
func (b *Book) Undo() error                { return b.add(line{Op: "undo"}) }

// one forgives a plural: "warranty" means the list "warranties".
func one(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	if x, ok := strings.CutSuffix(s, "ies"); ok {
		return x + "y"
	}
	return strings.TrimSuffix(s, "s")
}

// List finds a list by what the person called it.
func (a All) List(said string) (string, bool) {
	said = strings.TrimPrefix(strings.TrimPrefix(strings.ToLower(said), "my "), "the ")
	i := slices.IndexFunc(a.Lists, func(l string) bool { return one(l) == one(said) })
	if i < 0 {
		return "", false
	}
	return a.Lists[i], true
}

// Find gives the records a name means, in one list or in all when list is empty: the one with that very name, or else
// every one whose name starts with it.
func (a All) Find(list, name string) (out []Record) {
	name = strings.ToLower(strings.TrimSpace(name))
	for _, whole := range []bool{true, false} {
		for _, r := range a.Records {
			n := strings.ToLower(r.Name)
			if (list == "" || r.List == list) && (n == name || !whole && name != "" && strings.HasPrefix(n, name+" ")) {
				out = append(out, r)
			}
		}
		if len(out) > 0 {
			break
		}
	}
	return out
}

// In is every record of a list, in the order they were added.
func (a All) In(list string) (out []Record) {
	for _, r := range a.Records {
		if r.List == list {
			out = append(out, r)
		}
	}
	return out
}

// Linked is every record that names this one in a field: what would be left pointing at nothing without it.
func (a All) Linked(name string) (out []Record) {
	for _, r := range a.Records {
		for _, v := range r.Fields {
			if strings.EqualFold(v, name) && !strings.EqualFold(r.Name, name) {
				out = append(out, r)
				break
			}
		}
	}
	return out
}

// Link is one record naming another.
type Link struct{ From, To Record }

// Links is every link there is, for a map to draw.
func (a All) Links() (out []Link) {
	for _, to := range a.Records {
		for _, from := range a.Linked(to.Name) {
			out = append(out, Link{from, to})
		}
	}
	return out
}

var split = regexp.MustCompile(`\s*;\s*|,\s+`)

// Words reads "Laptop, ends 1 March 2027, from Harbor Electronics" into a name and its fields. A part is a field's
// name and then its value, with or without a colon; a single word is a note.
func Words(said string, now time.Time) (name string, fields map[string]string, err error) {
	parts := split.Split(strings.Trim(strings.TrimSpace(said), ".,;"), -1)
	name, fields = strings.TrimSpace(parts[0]), map[string]string{}
	for _, p := range parts[1:] {
		k, v, ok := strings.Cut(p, ":")
		if !ok {
			k, v, ok = strings.Cut(p, " ")
		}
		if !ok {
			k, v = "note", p
		}
		k, v = strings.ToLower(strings.TrimSpace(k)), strings.TrimSpace(v)
		if d, is := Date(v, now); is {
			v = d.Format("2006-01-02")
		}
		if k == "" || v == "" || len(v) > mostValue {
			return "", nil, errors.New("I couldn't read “" + p + "”")
		}
		fields[k] = v
	}
	if name == "" || len(name) > mostValue || len(fields) > 12 {
		return "", nil, errors.New("Say a name first, then its details, split by commas")
	}
	return name, fields, nil
}

// Date reads a day as people write it. A day with no year is the next one to come.
func Date(s string, now time.Time) (time.Time, bool) {
	s = strings.Join(strings.Fields(strings.ReplaceAll(s, ",", " ")), " ")
	for _, f := range []string{"2006-01-02", "2 January 2006", "2 Jan 2006", "January 2 2006", "Jan 2 2006"} {
		if d, err := time.ParseInLocation(f, s, now.Location()); err == nil {
			return d, true
		}
	}
	for _, f := range []string{"2 January", "2 Jan", "January 2", "Jan 2"} {
		if d, err := time.ParseInLocation(f, s, now.Location()); err == nil {
			d = time.Date(now.Year(), d.Month(), d.Day(), 0, 0, 0, 0, now.Location())
			if d.Before(time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())) {
				d = d.AddDate(1, 0, 0)
			}
			return d, true
		}
	}
	return time.Time{}, false
}

// Due is one date in a record.
type Due struct {
	Record Record
	Field  string
	On     time.Time
}

// Coming is every date in the next days, soonest first. Today counts.
func (a All) Coming(now time.Time, days int) (out []Due) {
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	for _, r := range a.Records {
		for _, k := range slices.Sorted(maps.Keys(r.Fields)) {
			d, err := time.ParseInLocation("2006-01-02", r.Fields[k], now.Location())
			if err == nil && !d.Before(today) && d.Before(today.AddDate(0, 0, days+1)) {
				out = append(out, Due{r, k, d})
			}
		}
	}
	slices.SortStableFunc(out, func(x, y Due) int { return x.On.Compare(y.On) })
	return out
}
