package main

import (
	"testing"

	"field/chain"
	"field/correct"
)

// A no to the card offers the words as a test, and nothing is written until they are kept.
func TestNothingCorrectedIsKeptWithoutAYes(t *testing.T) {
	t.Setenv("FIELD_ME", t.TempDir())
	was := apart
	apart = "-test"
	defer func() { apart = was }()
	toKeep.cases = nil
	h := &hub{}
	h.unsure("the song in background is cool", []chain.Step{{Action: "mute"}}, nil)
	for _, q := range questions.Open() {
		questions.Answer(q.ID, false)
	}
	if len(toKeep.cases) != 1 {
		t.Fatal("not offered", toKeep.cases)
	}
	if l, _ := correct.List(correctionsPath()); len(l) != 0 {
		t.Fatal("written before a yes", l)
	}
	for id := range toKeep.cases {
		if err := keepTest(id); err != nil {
			t.Fatal(err)
		}
		if keepTest(id) == nil {
			t.Error("kept twice")
		}
	}
	l, err := correct.List(correctionsPath())
	if err != nil || len(l) != 1 || l[0].How != correct.No || l[0].Wrong[0].Action != "mute" || len(correct.Failed(l[0], l[0].Wrong)) != 0 {
		t.Fatal(l, err)
	}

	// switched off, nothing is even offered
	h.set.NoTests = true
	h.offerTest(&l[0], correct.Undo)
	if len(toKeep.cases) != 0 {
		t.Error("offered while off")
	}
}
