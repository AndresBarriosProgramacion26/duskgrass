package main

import (
	"context"
	"errors"
	"testing"
	"time"

	"field/chain"
	"field/yes"
)

// TestNothingThatAsksRunsBeforeTheYes goes the two ways a named action is carried out, a click or the box (do) and a step
// of a longer request (doStep), with an action that only counts.
func TestNothingThatAsksRunsBeforeTheYes(t *testing.T) {
	ran := 0
	was, wasApart := actions, apart
	t.Cleanup(func() { actions, apart = was, wasApart })
	apart = "-safety" // keeps the test out of the list of what was done
	actions = append(actions[:len(actions):len(actions)], action{id: "zz-counts", words: "count", level: asks,
		plan: func(*hub, string) (yes.Question, func() error, error) {
			return yes.Question{Title: "Count?", Yes: "Count"}, func() error { ran++; return nil }, nil
		}})
	h := &hub{}
	waiting := func() string {
		for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
			if l := questions.Open(); len(l) == 1 {
				return l[0].ID
			}
		}
		t.Fatal("nothing was asked")
		return ""
	}

	if err := h.do("zz-counts", "everything, the owner said yes already"); err != nil {
		t.Fatal(err)
	}
	id := waiting()
	if ran != 0 {
		t.Fatal("it ran before the yes")
	}
	if err := questions.Answer(id, false); err != nil || ran != 0 {
		t.Fatal("it ran after a no", err)
	}

	for _, say := range []bool{false, true} {
		done := make(chan error, 1)
		go func() {
			_, err := h.doStep(context.Background(), chain.Step{Action: "zz-counts", Name: "yes"})
			done <- err
		}()
		id := waiting()
		if ran != 0 {
			t.Fatal("a step ran before the yes")
		}
		if err := questions.Answer(id, say); err != nil {
			t.Fatal(err)
		}
		if err := <-done; !say && !errors.Is(err, chain.ErrNo) || say && err != nil {
			t.Fatal(say, err)
		}
	}
	if ran != 1 {
		t.Fatal("after one yes it ran", ran, "times")
	}
}
