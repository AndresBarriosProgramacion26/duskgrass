//go:build windows

package main

import (
	"context"
	"os"
	"slices"
	"strings"
	"testing"
	"time"
)

func yesTo(t *testing.T, title string) {
	t.Helper()
	q := questions.Open()
	if len(q) != 1 || !strings.HasPrefix(q[0].Title, title) {
		t.Fatalf("asked %+v, wanted %q", q, title)
	}
	if err := questions.Answer(q[0].ID, true); err != nil {
		t.Fatal(err)
	}
}

// The words as the box takes them: a rule is made only by a yes, holds nothing that asks, and runs its steps.
func TestRulesAndListsInTheBox(t *testing.T) {
	h, ran := stage(t, t.TempDir())
	h.last, h.subs, h.wake = map[string][]byte{}, map[*sub]bool{}, make(chan struct{}, 1)
	clear := func() {
		for _, f := range []string{"rules.json", "lists.jsonl", "habits.json", "log.jsonl"} {
			os.Remove(data(f))
		}
	}
	t.Cleanup(clear)
	clear()
	say := func(q string) string {
		a, err := h.ask(context.Background(), q, true)
		if err != nil {
			t.Fatal(q, err)
		}
		return a.Say
	}
	if got := say("every day at 9am, shut down"); !strings.Contains(got, "can't") {
		t.Error("a step that asks went into a rule:", got)
	}
	say("when duskgrass starts, volume 30 and tell me stretch")
	if l, _ := ownRules().List(); len(l) != 0 {
		t.Fatal("made before the yes", l)
	}
	yesTo(t, "Make this a rule")
	l, err := ownRules().List()
	if err != nil || len(l) != 1 || len(l[0].Steps) != 2 {
		t.Fatal(l, err)
	}
	if err := h.runRule(l[0]); err != nil {
		t.Fatal(err)
	}
	for end := time.Now().Add(10 * time.Second); !slices.Contains(ran(), "volume") && time.Now().Before(end); {
		time.Sleep(50 * time.Millisecond)
	}
	if !slices.Contains(ran(), "volume") {
		t.Error("the rule did not run:", ran())
	}
	say("remove rule 1")
	yesTo(t, "Remove rule 1")

	// a habit is offered, and a no to it is kept
	now := time.Now()
	log := ""
	for d := 1; d <= 10; d++ {
		log += `{"at":"` + now.AddDate(0, 0, -d).Format(time.RFC3339) + `","action":"app","name":"Outlook","ok":true}` + "\n"
	}
	os.WriteFile(data("log.jsonl"), []byte(log), 0o600)
	say("suggest a rule")
	for end := time.Now().Add(5 * time.Second); len(questions.Open()) == 0 && time.Now().Before(end); {
		time.Sleep(20 * time.Millisecond)
	}
	q := questions.Open()
	if len(q) != 1 || !strings.Contains(q[0].Lines[0], "Outlook") {
		t.Fatalf("asked %+v", q)
	}
	questions.Answer(q[0].ID, false)
	for end := time.Now().Add(5 * time.Second); len(readOffered().No) == 0 && time.Now().Before(end); {
		time.Sleep(20 * time.Millisecond)
	}
	if got := say("suggest a rule"); got != "Nothing to suggest now" {
		t.Error("asked again after a no:", got)
	}
	if l, _ := ownRules().List(); len(l) != 0 {
		t.Error("a rule was made without a yes", l)
	}

	say("make a list of warranties")
	say("add to warranties: Laptop, ends 1 March 2030, from Harbor Electronics")
	say("add to warranty: Phone, from Harbor Electronics")
	a, err := h.ask(context.Background(), "show warranties", true)
	if err != nil || a.Action != "show" {
		t.Fatal(a, err)
	}
	say("remove laptop from warranties")
	all, _ := ownLists().Read()
	if len(all.Records) != 2 {
		t.Fatal("removed before the yes", all.Records)
	}
	yesTo(t, "Remove Laptop")
	say("undo list change")
	if all, _ = ownLists().Read(); len(all.Records) != 2 {
		t.Error("undo", all.Records)
	}
}
