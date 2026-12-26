package main

import (
	"os"
	"path/filepath"
	"testing"
)

// A rename, a move and a text edit are each taken back after a restart, and a file changed since is left alone.
func TestUndoAfterARestart(t *testing.T) {
	dir := t.TempDir()
	old := stepsRecorded
	stepsRecorded = func() bool { return true }
	defer func() { stepsRecorded = old; os.RemoveAll(historyDir()); os.RemoveAll(textsDir()) }()
	os.RemoveAll(historyDir())
	steps.list, steps.last = nil, 0
	at := func(name string) string { return filepath.Join(dir, name) }
	put := func(name, text string) {
		if err := os.WriteFile(at(name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	holds := func(name, want string) {
		t.Helper()
		if b, err := os.ReadFile(at(name)); err != nil || string(b) != want {
			t.Fatalf("%s: %q %v", name, b, err)
		}
	}
	restart := func() { steps.list, steps.last = nil, 0; loadSteps() }
	did := func(what, from, to string, was []byte) {
		p, ok := leftAt(from, to)
		if !ok {
			t.Fatal("not there", to)
		}
		if keepStep(step{what: what, list: []placed{p}, was: was}) == 0 {
			t.Fatal("not kept")
		}
	}

	put("a.txt", "one")
	os.Rename(at("a.txt"), at("b.txt"))
	did("rename", at("a.txt"), at("b.txt"), nil)
	os.Mkdir(at("sub"), 0o700)
	put("m.txt", "moved")
	os.Rename(at("m.txt"), at(`sub\m.txt`))
	did("move", at("m.txt"), at(`sub\m.txt`), nil)
	put("n.txt", "new words")
	did("edit", at("n.txt"), at("n.txt"), []byte("old words"))
	put("c.txt", "three")
	os.Rename(at("c.txt"), at("d.txt"))
	did("rename", at("c.txt"), at("d.txt"), nil)
	put("d.txt", "changed since, by something else")

	restart()
	if len(steps.list) != 4 {
		t.Fatal("steps after a restart:", len(steps.list))
	}
	if err := undo(0); err == nil {
		t.Fatal("a file changed since was undone")
	}
	holds("d.txt", "changed since, by something else")
	restart()
	if len(steps.list) != 3 {
		t.Fatal("a step that was tried is offered again:", len(steps.list))
	}
	if err := undo(0); err != nil {
		t.Fatal(err)
	}
	holds("n.txt", "old words")
	restart()
	for range 2 {
		if err := undo(0); err != nil {
			t.Fatal(err)
		}
	}
	holds("m.txt", "moved")
	holds("a.txt", "one")
	restart()
	if _, id := canUndo(); id != 0 {
		t.Fatal("something is left to undo")
	}

	put("e.txt", "five")
	os.Rename(at("e.txt"), at("f.txt"))
	did("rename", at("e.txt"), at("f.txt"), nil)
	stepsRecorded = func() bool { return false }
	restart()
	if _, id := canUndo(); id != 0 {
		t.Fatal("with the record off, an older line was read")
	}
}
