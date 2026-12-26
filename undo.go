//go:build windows

package main

import (
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"field/arch"
	"field/bin"
	"field/rename"
	"field/yes"

	"golang.org/x/sys/windows"
)

/* One way back for everything the Files page does, and the Recycle Bin. An undo touches only what the step itself made,
   and only while it is still as the step left it. */

type placed struct {
	from, to string
	size     int64
	time     time.Time
	folder   bool
}

func (t placed) still() bool { // it lies where the step put it, unchanged
	i, err := os.Lstat(t.to)
	return err == nil && i.IsDir() == t.folder && (t.folder || i.Size() == t.size && i.ModTime().Equal(t.time))
}

func leftAt(from, to string) (t placed, ok bool) {
	i, err := os.Lstat(to)
	if err != nil {
		return t, false
	}
	return placed{from, to, i.Size(), i.ModTime(), i.IsDir()}, true
}

type step struct {
	id   int // the page names a step by this, so a later one can't be taken back in its place
	what string
	list []placed
	bin  []bin.Item
	was  []byte // what a text held before it was changed
	key  string // its line in the record, when it is written there
	job  string // the multi-step ask that made it, if one did
	seq  uint64 // its place among all changes
}

// items says how many, as the page does.
func items(n int) string {
	if n == 1 {
		return "1 item"
	}
	return fmt.Sprintf("%d items", n)
}

func (s step) words() string {
	n := len(s.list) + len(s.bin)
	some := items(n)
	switch s.what {
	case "rename":
		return "Undo rename"
	case "new":
		return "Undo new folder"
	case "extract":
		return "Undo extract"
	case "download":
		return "Undo download"
	case "make":
		if n == 1 {
			return "Undo the new file"
		}
		return fmt.Sprintf("Undo %d new files", n)
	case "text":
		return "Undo new file"
	case "edit":
		return "Undo changes to " + filepath.Base(s.list[0].to)
	}
	return "Undo " + s.what + ", " + some
}

var steps struct {
	sync.Mutex
	last int
	list []step
}

// keepStep remembers how to take a step back and gives its number, or 0 when it left nothing to take back.
func keepStep(s step) int {
	if len(s.list)+len(s.bin) == 0 {
		return 0
	}
	steps.Lock()
	defer steps.Unlock()
	steps.last++
	s.id, s.job, s.seq = steps.last, inJob(), changeSeq.Add(1)
	s.key = writeStep(s)
	if steps.list = append(steps.list, s); len(steps.list) > 30 {
		steps.list = steps.list[1:]
	}
	return s.id
}

// do returns the number an undo of it takes.
func (j fileJob) do() (int, error) {
	if j.What == "undo" {
		return 0, undo(j.ID)
	}
	if j.What == "paste" {
		return j.paste()
	}
	if j.What == "clip" { // nothing changes on disk, so there is nothing to undo
		return 0, j.run()
	}
	began := time.Now()
	there := map[string]bool{} // names that were taken before a copy
	if j.What == "copy" || j.What == "move" {
		to, err := folderPath(j.To)
		if err != nil {
			return 0, err
		}
		j.To = to
		l, _ := os.ReadDir(to)
		for _, e := range l {
			there[strings.ToLower(e.Name())] = true
		}
	}
	err := j.run() // even a stopped one may have done a part
	s := step{what: j.What}
	add := func(from, to string) {
		if t, ok := leftAt(from, to); ok {
			s.list = append(s.list, t)
		}
	}
	switch dir := filepath.Clean(j.Dir); j.What {
	case "rename":
		if err == nil && j.To != j.Names[0] {
			add(filepath.Join(dir, j.Names[0]), filepath.Join(dir, j.To))
		}
	case "renames": // a part may have been done before one failed; that part can be taken back
		for i, n := range j.Names {
			if i < len(j.Tos) && n != j.Tos[i] && goodName(n) && goodName(j.Tos[i]) {
				from, to := filepath.Join(dir, n), filepath.Join(dir, j.Tos[i])
				if rename.Done(from, to) {
					add(from, to)
				}
			}
		}
		s.what = "rename"
	case "new", "text":
		if err == nil {
			add("", filepath.Join(dir, j.To))
		}
	case "move":
		for _, n := range j.Names {
			from := filepath.Join(dir, n)
			if _, gone := os.Lstat(from); errors.Is(gone, fs.ErrNotExist) && !there[strings.ToLower(n)] {
				add(from, filepath.Join(j.To, n))
			}
		}
	case "copy":
		l, _ := os.ReadDir(j.To)
		for _, e := range l { // what is new there; a copy beside itself gets a name from Windows
			if !there[strings.ToLower(e.Name())] {
				add("", filepath.Join(j.To, e.Name()))
			}
		}
		if len(s.list) > len(j.Names) { // something else put files there meanwhile, so it is not clear which are the copies
			s.list = nil
		}
	case "delete":
		var paths []string
		for _, n := range j.Names {
			paths = append(paths, filepath.Join(dir, n))
		}
		s.bin = bin.Since(bin.List(myBins()), paths, began)
	}
	return keepStep(s), err
}

func canUndo() (words string, id int) {
	steps.Lock()
	defer steps.Unlock()
	if n := len(steps.list); n > 0 {
		return steps.list[n-1].words(), steps.list[n-1].id
	}
	return "", 0
}

// undo takes back the step with that number, or the last one when id is 0.
func undo(id int) error {
	steps.Lock()
	defer steps.Unlock()
	n := len(steps.list) - 1
	if id != 0 {
		n = slices.IndexFunc(steps.list, func(s step) bool { return s.id == id })
	}
	if n < 0 {
		return errors.New("There is nothing to undo")
	}
	s := steps.list[n]
	steps.list = slices.Delete(steps.list, n, n+1) // one try: what can't come back now would only be in the way of the step before
	writeUndone(s)
	const move, remove, silent, keep = 1, 3, 0x10, 0x40
	left := 0
	for i := len(s.list) - 1; i >= 0; i-- {
		t := s.list[i]
		if !t.still() {
			left++
			continue
		}
		if t.from != "" {
			if _, err := os.Lstat(t.from); !errors.Is(err, fs.ErrNotExist) && !strings.EqualFold(t.from, t.to) { // its old place is taken
				left++
				continue
			}
		}
		var err error
		switch s.what {
		case "rename":
			err = os.Rename(t.to, t.from)
		case "new", "text":
			err = os.Remove(t.to) // only while it is empty
		case "edit":
			err = writeText(t.to, s.was)
		case "copy", "make", "extract", "download":
			err = shellFiles(remove, []string{t.to}, "", silent|keep|0x4000)
		case "move":
			if err = os.Rename(t.to, t.from); err != nil {
				err = shellFiles(move, []string{t.to}, filepath.Dir(t.from), keep)
			}
		}
		if err != nil {
			left++
		}
	}
	for _, i := range s.bin {
		if _, err := os.Lstat(i.Was()); !errors.Is(err, fs.ErrNotExist) {
			left++
		} else if _, err := bin.Back(i, arch.Free); err != nil {
			left++
		}
	}
	if left < len(s.list)+len(s.bin) {
		noteCheck("undo")
	}
	if left == 0 {
		return nil
	}
	if all := len(s.list) + len(s.bin); left < all {
		return fmt.Errorf("%d of %d could not be undone, because they changed or their old place is taken", left, all)
	}
	return errors.New("It could not be undone, because something changed since then")
}

/* ---------- the Recycle Bin ---------- */

// myBins are this user's own bins, one for each drive that has one.
func myBins() (l []string) {
	u, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return nil
	}
	for _, d := range drives() {
		if p := d.Letter + `:\$Recycle.Bin\` + u.User.Sid.String(); !d.cloud && exists(p) {
			l = append(l, p)
		}
	}
	return l
}

func binPlan(what string) func(*hub, string) (yes.Question, func() error, error) {
	return func(_ *hub, name string) (q yes.Question, run func() error, err error) {
		l := bin.List(myBins())
		if what == "forget" {
			if l, err = bin.Pick(l, strings.Split(name, "|")); err != nil {
				return q, nil, err
			}
		}
		if len(l) == 0 {
			return q, nil, errors.New("The Recycle Bin is empty")
		}
		var size int64
		for _, i := range l {
			size += i.Size
		}
		q = yes.Question{Title: "Empty the Recycle Bin?", Yes: "Empty it", Grave: true, Lines: []string{items(len(l)) + ", " + sizeWords(size)}}
		if what == "forget" {
			q.Title, q.Yes = fmt.Sprintf("Delete %d items for good?", len(l)), "Delete them"
			if len(l) == 1 {
				q.Title, q.Yes = "Delete "+l[0].Name+" for good?", "Delete it"
				q.Lines = []string{"It was in " + l[0].From, sizeWords(size)}
			}
		}
		return q, func() error { // exactly these: what is thrown away meanwhile stays
			if left := bin.Destroy(l); left > 0 {
				return fmt.Errorf("%d of %d could not be deleted. They may be in use", left, len(l))
			}
			return nil
		}, nil
	}
}

func sizeWords(b int64) string {
	switch {
	case b < 1<<20:
		return fmt.Sprintf("%d KB", (b+1023)>>10)
	case b < 1<<30:
		return fmt.Sprintf("%.1f MB", float64(b)/(1<<20))
	}
	return fmt.Sprintf("%.1f GB", float64(b)/(1<<30))
}

func putBack(name string) error {
	l, err := bin.Pick(bin.List(myBins()), strings.Split(name, "|"))
	if err != nil {
		return err
	}
	for _, i := range l {
		if _, err := bin.Back(i, arch.Free); err != nil {
			return errors.New(i.Name + ": " + err.Error())
		}
	}
	return nil
}

func binRoutes(mux *http.ServeMux, hidden func(http.ResponseWriter) bool, give func(http.ResponseWriter, any, error)) {
	mux.HandleFunc("GET /bin", func(w http.ResponseWriter, r *http.Request) {
		if hidden(w) {
			return
		}
		l := bin.List(myBins())
		n, size := len(l), int64(0)
		for _, i := range l {
			size += i.Size
		}
		give(w, map[string]any{"items": l[:min(n, 1000)], "count": n, "size": size}, nil)
	})
}
