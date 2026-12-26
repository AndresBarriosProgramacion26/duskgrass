//go:build windows

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"field/addon"
	"field/part"
	"field/plug"
	"field/skill"
)

func TestOutsideAIAsksBeforeItSeesSkills(t *testing.T) {
	was := apart
	apart = "Test"
	defer func() { apart = was }()
	t.Setenv("FIELD_ME", t.TempDir())
	from := filepath.Join(t.TempDir(), "quotes")
	os.MkdirAll(from, 0o700)
	os.WriteFile(filepath.Join(from, "SKILL.md"), []byte("---\nname: quotes\ndescription: Write a price quote\n---\nList each price."), 0o600)
	o, err := addon.Look(from, addon.Record{ID: skill.ID("quotes"), Name: "quotes", Kind: "skill", Source: from, Touches: &part.Touches{}})
	if err == nil {
		err = addon.Keep(mine(), from, o)
	}
	if err != nil {
		t.Fatal(err)
	}
	list := skillTools()[0].Plan
	q, run, err := list(plug.Caller{Name: "Example AI"}, "")
	if err != nil || q == nil || len(q.Lines) != 1 || q.Lines[0] != "quotes: Write a price quote" {
		t.Fatalf("it was not asked about with what would go: %+v %v", q, err)
	}
	if got, _ := run(); got != q.Lines[0] {
		t.Fatalf("after the yes something else went: %q", got)
	}
	if q, _, _ := list(plug.Caller{Name: "Example AI", Local: true}, ""); q != nil {
		t.Fatal("the AI on this PC, which sends nothing on, was asked for")
	}
}

func TestManySkillsAreAllNamed(t *testing.T) {
	var kept []keptSkill
	for i := range 60 {
		kept = append(kept, keptSkill{Skill: skill.Skill{Name: fmt.Sprintf("an-example-skill-%02d", i), About: "About it"}})
	}
	l := skillLines(kept)
	if len(l) > 12 || !strings.Contains(l[len(l)-1], "an-example-skill-59") {
		t.Fatal(len(l), l)
	}
	for _, line := range l {
		if len(line) > 200 {
			t.Fatal("too long to be shown whole: " + line)
		}
	}
}
