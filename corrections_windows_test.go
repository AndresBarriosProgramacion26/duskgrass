package main

import (
	"os"
	"slices"
	"testing"
	"time"

	changelog "field/history"
	"field/yes"
)

func TestStepsInAreCountedByMonth(t *testing.T) {
	old := stepsRecorded
	stepsRecorded = func() bool { return true }
	os.RemoveAll(historyDir())
	defer func() { stepsRecorded = old; os.RemoveAll(historyDir()) }()
	d := &yes.Desk{Heard: heardAI}
	for _, ok := range []bool{false, true, true} {
		id, _ := d.Ask(yes.Question{Title: "Move it?", Yes: "Move", From: "Example AI"}, func() error { return nil })
		d.Answer(id, ok)
	}
	mine, _ := d.Ask(yes.Question{Title: "Mine?", Yes: "Yes"}, func() error { return nil })
	d.Answer(mine, false) // the person's own click is not an AI being corrected
	box, _ := d.Ask(yes.Question{Title: "Turn it off?", Yes: "Turn it off", AI: true}, func() error { return nil })
	d.Answer(box, false) // what the AI in the ask box chose, from the person's words
	noteCheck("undo")
	want := []string{"This month: said no to an AI 2 of 4 times it asked, stopped one 0, took back 1"}
	if got := checksByMonth(changelog.Read(historyDir()), time.Now()); !slices.Equal(got, want) {
		t.Fatal(got)
	}
	stepsRecorded = func() bool { return false }
	noteCheck("stop")
	if n := len(changelog.Read(historyDir())); n != 5 {
		t.Fatal("written with the record off:", n)
	}
}
