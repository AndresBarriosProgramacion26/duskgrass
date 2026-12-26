package addon

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"field/part"
)

func write(t *testing.T, file, s string) {
	t.Helper()
	os.MkdirAll(filepath.Dir(file), 0o700)
	if err := os.WriteFile(file, []byte(s), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestKeptOnlyAsSaidYesTo(t *testing.T) {
	dir, from := t.TempDir(), t.TempDir()
	write(t, filepath.Join(from, "a", "SKILL.md"), "one")
	r := Record{ID: "notes", Name: "No\u202etes\nrm", Kind: "skill", Source: "github.com/x/y", Touches: &part.Touches{}}
	o, err := Look(from, r)
	if err != nil {
		t.Fatal(err)
	}
	if o.Question.Title != "Add Notes rm?" || !slices.Contains(o.Question.Lines, "Reaches nothing on this PC or beyond it") {
		t.Fatalf("question: %+v", o.Question)
	}
	write(t, filepath.Join(from, "a", "extra"), "slipped in")
	if Keep(dir, from, o) == nil {
		t.Fatal("kept files that were not offered")
	}
	if l, _ := List(dir); len(l) != 0 {
		t.Fatal("listed after a refused add")
	}
	os.Remove(filepath.Join(from, "a", "extra"))
	if err := Keep(dir, from, o); err != nil {
		t.Fatal(err)
	}
	l, no := List(dir)
	if len(l) != 1 || len(no) != 0 || l[0].Part().ID != "added-notes" {
		t.Fatal(l, no)
	}
	write(t, filepath.Join(Folder(dir, "notes"), "a", "SKILL.md"), "two")
	if l, no := List(dir); len(l) != 0 || len(no) != 1 || !strings.Contains(no[0].Why, "changed") {
		t.Fatal(l, no)
	}
	part.Set(dir, "added-notes", false)
	if err := Remove(dir, "notes"); err != nil {
		t.Fatal(err)
	}
	if l, no := List(dir); len(l)+len(no) != 0 || !part.On(dir, "added-notes") {
		t.Fatal("something of it stayed", l, no)
	}
}

func TestRefused(t *testing.T) {
	from := t.TempDir()
	good := Record{ID: "x", Name: "X", Kind: "skill", Source: "here", Touches: &part.Touches{}}
	if _, err := Look(from, good); err == nil {
		t.Fatal("an empty folder")
	}
	write(t, filepath.Join(from, "f"), "f")
	for _, change := range []func(*Record){
		func(r *Record) { r.ID = "../x" }, func(r *Record) { r.Name = "\n" }, func(r *Record) { r.Touches = nil },
	} {
		r := good
		change(&r)
		if _, err := Look(from, r); err == nil {
			t.Fatalf("offered %+v", r)
		}
	}
	if os.Symlink("/etc", filepath.Join(from, "l")) == nil {
		if _, err := Look(from, good); err == nil {
			t.Fatal("offered a link")
		}
	}
}
