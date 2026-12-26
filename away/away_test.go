package away

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func move(a, b string) error {
	if !missing(b) {
		return os.ErrExist
	}
	return os.Rename(a, b)
}

type world struct {
	from   string
	places []Place
	book   *Book
	now    time.Time
}

func set(t *testing.T, names ...string) world {
	d := t.TempDir()
	w := world{filepath.Join(d, "in"), []Place{{ID: "ai", Name: "AI", Folder: filepath.Join(d, "ai"), Ends: []string{".gguf"}}, {ID: "data", Name: "Data", Folder: filepath.Join(d, "data")}}, &Book{filepath.Join(d, "book"), move}, time.Now()}
	os.Mkdir(w.from, 0o755)
	for _, n := range names {
		put(t, filepath.Join(w.from, n), n)
	}
	return w
}
func put(t *testing.T, p, text string) {
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-time.Hour)
	os.Chtimes(p, old, old)
}
func (w world) plan(t *testing.T) *Plan {
	p, err := Make(w.from, w.places, w.now, func(l []*File) ([]string, error) {
		ids := []string{}
		for _, f := range l {
			ids = append(ids, map[bool]string{true: "data", false: "nowhere"}[strings.HasSuffix(f.Name, ".csv")])
		}
		return ids, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return p
}
func names(p *Plan) (l []string) {
	for _, f := range p.Files {
		l = append(l, f.Name)
	}
	return
}
func have(t *testing.T, dir string, want ...string) {
	t.Helper()
	l, _ := os.ReadDir(dir)
	got := []string{}
	for _, e := range l {
		got = append(got, e.Name())
	}
	if !slices.Equal(got, want) && len(got)+len(want) > 0 {
		t.Errorf("%s has %v, not %v", filepath.Base(dir), got, want)
	}
}

func TestThereAndBack(t *testing.T) {
	w := set(t, "a.gguf", "b.csv", "c.txt", "d.crdownload", "e.lnk")
	p := w.plan(t)
	if !slices.Equal(names(p), []string{"a.gguf", "b.csv", "c.txt"}) || p.Files[2].Place != "" {
		t.Fatal(names(p))
	}
	have(t, w.places[0].Folder)
	r, err := w.book.Do(p, names(p), w.now)
	if err != nil || r.Moved != 2 || len(r.Left) != 0 {
		t.Fatal(r, err)
	}
	have(t, w.from, "c.txt", "d.crdownload", "e.lnk")
	have(t, w.places[0].Folder, "a.gguf")
	if w.book.CanUndo() != 2 {
		t.Fatal(w.book.CanUndo())
	}
	if r, err = w.book.Undo(); err != nil || r.Moved != 2 {
		t.Fatal(r, err)
	}
	have(t, w.from, "a.gguf", "b.csv", "c.txt", "d.crdownload", "e.lnk")
	if _, err = w.book.Undo(); err == nil {
		t.Error("a second Undo did something")
	}
}

func TestOnlyWhatWasSeen(t *testing.T) {
	w := set(t, "a.gguf", "b.csv", "c.csv", "d.csv", "e.csv")
	os.Mkdir(w.places[1].Folder, 0o755)
	put(t, filepath.Join(w.places[1].Folder, "e.csv"), "mine")
	p := w.plan(t)
	if !p.Files[4].Taken {
		t.Error("a taken name was not seen")
	}
	put(t, filepath.Join(w.from, "b.csv"), "longer than before")
	os.Remove(filepath.Join(w.from, "c.csv")) // another file of the same size takes its name
	put(t, filepath.Join(w.from, "x"), "c.csv")
	keep := filepath.Join(w.from, "keep")
	put(t, keep, "")
	os.Rename(filepath.Join(w.from, "x"), filepath.Join(w.from, "c.csv"))
	now := time.Now().Add(-30 * time.Minute)
	os.Chtimes(filepath.Join(w.from, "c.csv"), now, now)
	put(t, filepath.Join(w.places[1].Folder, "d.csv"), "taken since")
	r, err := w.book.Do(p, []string{"b.csv", "c.csv", "d.csv", "e.csv", "../in/a.gguf"}, w.now)
	if err != nil || r.Moved != 0 || len(r.Left) != 3 {
		t.Fatal(r, err)
	}
	if b, _ := os.ReadFile(filepath.Join(w.places[1].Folder, "d.csv")); string(b) != "taken since" {
		t.Error("a file was replaced")
	}
	if _, err := w.book.Do(p, names(p), w.now.Add(time.Hour)); err == nil {
		t.Error("an old list was used")
	}
}

func TestUndoLeavesChanged(t *testing.T) {
	w := set(t, "a.csv", "b.csv", "c.csv")
	p := w.plan(t)
	w.book.Do(p, names(p), w.now)
	put(t, filepath.Join(w.places[1].Folder, "a.csv"), "worked on since")
	put(t, filepath.Join(w.from, "b.csv"), "new one")
	r, err := w.book.Undo()
	if err != nil || r.Moved != 1 || len(r.Left) != 2 {
		t.Fatal(r, err)
	}
	have(t, w.places[1].Folder, "a.csv", "b.csv")
}

func TestAfterACrash(t *testing.T) {
	w := set(t, "a.csv", "b.csv")
	p := w.plan(t)
	n := 0
	w.book.Move = func(a, b string) error {
		if n++; n == 1 {
			move(a, b)
			panic("the power went")
		}
		return nil
	}
	func() { defer func() { recover() }(); w.book.Do(p, names(p), w.now) }()
	f, _ := os.OpenFile(w.book.Path, os.O_APPEND|os.O_WRONLY, 0o600)
	f.WriteString(`{"run":"x","n":`)
	f.Close()
	w.book.Move = move
	if w.book.CanUndo() != 1 {
		t.Fatal(w.book.CanUndo())
	}
	w.book.Undo()
	have(t, w.from, "a.csv", "b.csv")
}

func TestMoveThatFails(t *testing.T) {
	w := set(t, "a.csv", "b.csv")
	w.book.Move = func(a, b string) error { // the first is copied only, the second is open in a program
		if strings.HasSuffix(a, "a.csv") {
			x, _ := os.ReadFile(a)
			os.WriteFile(b, x, 0o644)
		}
		return errors.New("no")
	}
	p := w.plan(t)
	r, _ := w.book.Do(p, names(p), w.now)
	if r.Moved != 0 || len(r.Left) != 2 || w.book.CanUndo() != 0 {
		t.Fatal(r)
	}
	have(t, w.from, "a.csv", "b.csv")
}

// A file that may still be written to stays, and the list says how many did.
func TestYoungFilesAreCounted(t *testing.T) {
	w := set(t, "a.csv")
	os.WriteFile(filepath.Join(w.from, "new.csv"), []byte("new"), 0o644)
	p := w.plan(t)
	if !slices.Equal(names(p), []string{"a.csv"}) || p.Young != 1 {
		t.Fatal(names(p), p.Young)
	}
}
