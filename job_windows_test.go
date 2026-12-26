package main

import (
	"context"
	"strings"
	"testing"

	"field/learn"
)

// The whole way of a saved job through the box, with no AI running.
func TestJobThroughTheBox(t *testing.T) {
	h, ctx := &hub{}, context.Background()
	defer learn.Clear(learnedPath())
	forgetRan() // what an earlier test did is not this one's
	if _, err := h.ask(ctx, "call that job setup", true); err == nil {
		t.Error("saved with nothing just done")
	}
	noteRan(learn.Key{Action: "page", Name: "settings"})
	a, err := h.ask(ctx, "call that job setup", true)
	if err != nil || !strings.HasPrefix(a.Say, "Saved.") {
		t.Fatal(a, err)
	}
	if a, err = h.ask(ctx, "Setup.", true); err != nil || a.Action != "page" || a.Name != "settings" {
		t.Fatal(a, err)
	}
	// a step whose thing is gone stops the whole job before the first one
	noteRan(learn.Key{Action: "page", Name: "settings"}, learn.Key{Action: "mode", Name: "No such mode"})
	if _, err = h.ask(ctx, "call that job broken", true); err != nil {
		t.Fatal(err)
	}
	if _, err = h.ask(ctx, "broken", true); err == nil || !strings.Contains(err.Error(), "Nothing was done") {
		t.Error(err)
	}
}
