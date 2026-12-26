//go:build windows

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A made-up job of six changes, among them a rename, a move and a text save. One is changed by hand afterwards.
func TestTakeBackAWholeJob(t *testing.T) {
	dir, to := t.TempDir(), t.TempDir()
	put := func(name, text string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	put("a.txt", "a")
	put("b.txt", "b")
	note := put("note.txt", "before")
	steps.Lock()
	steps.list = nil
	steps.Unlock()
	boxDone.Lock()
	boxDone.list = nil
	boxDone.Unlock()

	job := newJob()
	jobNow.Store(job)
	defer jobNow.Store("")
	do := func(j fileJob) {
		if _, err := j.do(); err != nil {
			t.Fatal(j.What, err)
		}
	}
	do(fileJob{What: "rename", Dir: dir, Names: []string{"a.txt"}, To: "renamed.txt"})
	do(fileJob{What: "move", Dir: dir, Names: []string{"b.txt"}, To: to})
	if err := writeText(note, []byte("after")); err != nil {
		t.Fatal(err)
	}
	at, _ := leftAt("", note)
	keepStep(step{what: "edit", list: []placed{at}, was: []byte("before")})
	do(fileJob{What: "new", Dir: dir, To: "made"})
	level, name := 40, "first"
	h := &hub{last: map[string][]byte{}, subs: map[*sub]bool{}}
	h.boxKeep("Sound to 70", func() error { level = 40; return nil })
	level = 70
	h.boxKeep("Name to second", func() error {
		if name != "second" {
			return errMoved
		}
		name = "first"
		return nil
	})
	name = "second"
	jobNow.Store("")
	do(fileJob{What: "new", Dir: dir, To: "mine"}) // the person's own, after the job
	name = "third"                                 // and two of the job's changed by hand
	if err := os.WriteFile(note, []byte("by hand, later"), 0o600); err != nil {
		t.Fatal(err)
	}

	done, left, err := takeBackJob(job)
	if err != nil || done != 4 || len(left) != 2 || !strings.Contains(left[0]+left[1], "Name to second") || !strings.Contains(left[0]+left[1], "note.txt") || name != "third" || level != 40 {
		t.Fatal(done, left, err, level, name)
	}
	for _, p := range []string{"a.txt", "b.txt", "mine"} {
		if _, err := os.Stat(filepath.Join(dir, p)); err != nil {
			t.Error(p, err)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "made")); err == nil {
		t.Error("the folder the job made is still there")
	}
	if b, _ := os.ReadFile(note); string(b) != "by hand, later" {
		t.Error("note", string(b))
	}
	if _, _, err := takeBackJob(job); err == nil && len(jobChanges(job)) > 0 {
		t.Error("offered twice")
	}
}
