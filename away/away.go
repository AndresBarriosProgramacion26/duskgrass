// Package away puts the files of one folder in the places the person chose for them. It first makes a plan and touches nothing.
// A yes moves exactly the files of that plan, each only if it is still the same file. Every move is written down before
// and after, so one Undo brings the last ones back, also after a crash. Nothing is ever replaced or deleted.
package away

import (
	"bufio"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"field/journal"
)

// Place is where one kind of file belongs. The person's own list is places.json, beside their areas.
type Place struct {
	ID     string   `json:"id"`
	Name   string   `json:"name"`
	What   string   `json:"what"`           // in words, for the AI
	Folder string   `json:"folder"`         // a full path
	Ends   []string `json:"ends,omitempty"` // endings that always belong here, such as .gguf
}

func Places(dir string) ([]Place, error) {
	b, err := os.ReadFile(filepath.Join(dir, "places.json"))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	var l []Place
	if err == nil {
		err = json.Unmarshal(b, &l)
	}
	if err != nil {
		return nil, errors.New("places.json can't be read: " + err.Error())
	}
	return slices.DeleteFunc(l, func(p Place) bool { return p.ID == "" || p.Name == "" || !filepath.IsAbs(p.Folder) }), nil
}

// File is one file of a plan. Place is empty when it is not clear where it belongs; then it stays.
type File struct {
	Name  string `json:"name"`
	Size  int64  `json:"size"`
	Time  int64  `json:"time"`
	Place string `json:"place"`
	Taken bool   `json:"taken,omitempty"` // that place already has a file with this name, so it stays
	was   fs.FileInfo
}

type Plan struct {
	ID    string  `json:"id"`
	From  string  `json:"from"`
	Files []*File `json:"files"`
	More  int     `json:"more"`  // files beyond the most one plan takes
	Young int     `json:"young"` // files changed so lately that they may still be written to, left where they are
	made  time.Time
	to    map[string]string
}

const (
	most  = 60               // what a person can still look over
	fresh = 2 * time.Minute  // younger files may still be written to
	valid = 30 * time.Minute // the yes has to come within this time
)

// half are downloads that are not finished, and shortcuts, which belong where they are.
var half = []string{".crdownload", ".part", ".partial", ".tmp", ".download", ".opdownload", ".!ut", ".lnk", ".url", ".ini"}

// Make reads the folder, not the folders in it. choose gets the files whose ending does not decide, and answers with place ids; "" is unsure.
func Make(from string, places []Place, now time.Time, choose func([]*File) ([]string, error)) (*Plan, error) {
	if len(places) == 0 {
		return nil, errors.New("Duskgrass doesn't know your places for files yet")
	}
	l, err := os.ReadDir(from)
	if err != nil {
		return nil, errors.New("That folder can't be read")
	}
	p := &Plan{ID: strconv.FormatInt(now.UnixNano(), 36), From: from, Files: []*File{}, made: now, to: map[string]string{}}
	ends := map[string]string{}
	for _, x := range places {
		p.to[x.ID] = filepath.Clean(x.Folder)
		for _, e := range x.Ends {
			if e = strings.ToLower(e); ends[e] != "" && ends[e] != x.ID {
				ends[e] = "?" // two places want it
			} else {
				ends[e] = x.ID
			}
		}
	}
	var open []*File
	for _, e := range l {
		i, err := os.Lstat(filepath.Join(from, e.Name())) // the listing itself has no number for a file on some drives
		end := strings.ToLower(filepath.Ext(e.Name()))
		if err != nil || !i.Mode().IsRegular() || strings.HasPrefix(e.Name(), ".") || strings.HasPrefix(e.Name(), "~$") || slices.Contains(half, end) || hidden(i) {
			continue
		}
		if now.Sub(i.ModTime()) < fresh {
			p.Young++
			continue
		}
		if len(p.Files) == most {
			p.More++
			continue
		}
		os.SameFile(i, i) // reads its number on the disk now
		f := &File{Name: e.Name(), Size: i.Size(), Time: i.ModTime().UnixMilli(), was: i}
		if at := ends[end]; at != "" && at != "?" {
			f.Place = at
		} else {
			open = append(open, f)
		}
		p.Files = append(p.Files, f)
	}
	if len(open) > 0 && choose != nil {
		ids, err := choose(open)
		if err != nil {
			return nil, err
		}
		for i, f := range open {
			if i < len(ids) && p.to[ids[i]] != "" {
				f.Place = ids[i]
			}
		}
	}
	for _, f := range p.Files {
		if f.Place == "" {
			continue
		}
		if same(p.to[f.Place], from) {
			f.Place = "" // it is there already
		} else if _, err := os.Lstat(filepath.Join(p.to[f.Place], f.Name)); err == nil {
			f.Taken = true
		}
	}
	return p, nil
}

func same(a, b string) bool { return strings.EqualFold(filepath.Clean(a), filepath.Clean(b)) }

// Left is a file that was not moved, and why.
type Left struct {
	Name string `json:"name"`
	Why  string `json:"why"`
}
type Result struct {
	Moved int    `json:"moved"`
	Left  []Left `json:"left"`
}

// Book is the file where the moves are written down.
type Book struct {
	Path string
	Move func(from, to string) error // must never replace a file
}
type line struct {
	Run   string `json:"run"`
	N     int    `json:"n"`
	State string `json:"state"` // going, done, not, both, returning, back
	From  string `json:"from,omitempty"`
	To    string `json:"to,omitempty"`
	Size  int64  `json:"size,omitempty"`
	Time  int64  `json:"time,omitempty"`
}

func (b *Book) write(l line) error {
	f, err := os.OpenFile(b.Path, os.O_APPEND|os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	j, _ := json.Marshal(l)
	if err = journal.Append(f, j); err != nil {
		return err
	}
	return f.Sync()
}

func missing(p string) bool { _, err := os.Lstat(p); return errors.Is(err, fs.ErrNotExist) }

func is(p string, size, at int64) bool {
	i, err := os.Lstat(p)
	return err == nil && i.Mode().IsRegular() && i.Size() == size && near(i.ModTime().UnixMilli(), at)
}

// near allows for drives that keep the time only to two seconds.
func near(a, b int64) bool { return a-b <= 2000 && b-a <= 2000 }

// Do moves the files of the plan that are in names, and no others.
func (b *Book) Do(p *Plan, names []string, now time.Time) (*Result, error) {
	if now.Sub(p.made) > valid {
		return nil, errors.New("That list is old. Look again first")
	}
	r := &Result{Left: []Left{}}
	for n, f := range p.Files {
		if f.Place == "" || f.Taken || !slices.Contains(names, f.Name) {
			continue
		}
		from, to := filepath.Join(p.From, f.Name), filepath.Join(p.to[f.Place], f.Name)
		left := func(why string) { r.Left = append(r.Left, Left{f.Name, why}) }
		i, err := os.Lstat(from)
		if err != nil {
			left("It is not there any more")
			continue
		}
		if !os.SameFile(i, f.was) || i.Size() != f.Size || i.ModTime().UnixMilli() != f.Time {
			left("It changed after you saw the list")
			continue
		}
		if !missing(to) {
			left("A file with that name is there already")
			continue
		}
		if os.MkdirAll(p.to[f.Place], 0o755) != nil {
			left("Its place can't be reached")
			continue
		}
		l := line{p.ID, n, "going", from, to, f.Size, f.Time}
		if err := b.write(l); err != nil {
			return r, errors.New("Stopped, because the way back could not be written down")
		}
		err = b.Move(from, to)
		switch l.State = look(l); l.State {
		case "done":
			r.Moved++
		case "both":
			left("It was copied, but the first one is still there too")
		default:
			left("It could not be moved. It may be open in a program")
		}
		if err := b.write(l); err != nil {
			return r, errors.New("Stopped, because the way back could not be written down")
		}
	}
	return r, nil
}

// look says from the disk how far a move came.
func look(l line) string {
	gone, there := missing(l.From), is(l.To, l.Size, l.Time)
	switch {
	case gone && there:
		return "done"
	case !gone && !missing(l.To):
		return "both"
	}
	return "not"
}

func (b *Book) lines() []line {
	f, err := os.Open(b.Path)
	if err != nil {
		return nil
	}
	defer f.Close()
	var l []line
	s := bufio.NewScanner(f)
	s.Buffer(nil, 1<<20)
	for s.Scan() {
		var x line
		if json.Unmarshal(s.Bytes(), &x) != nil || x.Run == "" {
			continue // half a line from a crash
		}
		if i := slices.IndexFunc(l, func(y line) bool { return y.Run == x.Run && y.N == x.N }); i >= 0 {
			l[i] = x
		} else {
			l = append(l, x)
		}
	}
	return l
}

// last gives the files of the newest run that are still away.
func (b *Book) last() []line {
	l := b.lines()
	for i := range l {
		switch l[i].State {
		case "going": // Duskgrass stopped in the middle of it
			l[i].State = look(l[i])
		case "returning": // or on the way back
			if missing(l[i].To) && is(l[i].From, l[i].Size, l[i].Time) {
				l[i].State = "back"
			} else {
				l[i].State = "done"
			}
		}
	}
	l = slices.DeleteFunc(l, func(x line) bool { return x.State != "done" })
	if len(l) == 0 {
		return nil
	}
	run := l[len(l)-1].Run
	return slices.DeleteFunc(l, func(x line) bool { return x.Run != run })
}

// CanUndo is how many files the next Undo would bring back.
func (b *Book) CanUndo() int { return len(b.last()) }

// Undo brings the files of the newest run back, the last one first, each only if it is unchanged and its old place is free.
func (b *Book) Undo() (*Result, error) {
	l := b.last()
	if len(l) == 0 {
		return nil, errors.New("There is nothing to bring back")
	}
	r := &Result{Left: []Left{}}
	for _, x := range slices.Backward(l) {
		left := func(why string) { r.Left = append(r.Left, Left{filepath.Base(x.To), why}) }
		if missing(x.To) {
			left("It is not where it was put")
		} else if !is(x.To, x.Size, x.Time) {
			left("It was changed since")
		} else if !missing(x.From) {
			left("Its old place has a file with that name now")
		} else {
			x.State = "returning"
			if b.write(x) != nil {
				return r, errors.New("Stopped, because it could not be written down")
			}
			b.Move(x.To, x.From)
			if missing(x.To) && is(x.From, x.Size, x.Time) {
				r.Moved++
				x.State = "back"
			} else {
				left("It could not be moved. It may be open in a program")
				x.State = "done"
			}
			if b.write(x) != nil {
				return r, errors.New("Stopped, because it could not be written down")
			}
		}
	}
	return r, nil
}
