package main

import (
	"strings"
	"testing"

	"field/chain"
)

func TestSettleHoldsTheAIToTheWords(t *testing.T) {
	h := &hub{}
	for said, action := range map[string]string{
		"Send a WhatsApp to Sam saying I will be late": "web",
		"keep the pc awake for a while":                "awake",
	} {
		steps, say := []answer{{Action: action, Name: "on"}}, "done"
		got := h.settle(said, &steps, &say)
		if action == "awake" && (got == nil || got.Action != "none") {
			t.Error(said, got)
		}
		if action == "web" && (got != nil || steps[0].Action != "none" || steps[0].Name != "" || !strings.HasPrefix(say, "Nothing was")) {
			t.Error(said, got, steps, say)
		}
	}
	steps, say := []answer{{Action: "quiet", Name: "on"}}, "Quiet is on"
	if got := h.settle("quiet for half an hour", &steps, &say); got != nil || steps[0].Name != "30" || say == "Quiet is on" {
		t.Error(got, steps, say)
	}
}

func TestSettleLeavesOutARefusedSearch(t *testing.T) {
	steps, say := []answer{{Action: "web", Name: "I will be late"}, {Action: "app", Name: "WhatsApp"}}, ""
	if got := (&hub{}).settle("send Sam a WhatsApp saying I will be late", &steps, &say); got != nil || len(steps) != 1 || steps[0].Action != "app" {
		t.Error(got, steps)
	}
}

func TestAnUnclearChangeIsAskedAbout(t *testing.T) {
	h := &hub{}
	step := []chain.Step{{Action: "mute"}}
	if got := h.unsure("mute please", step, nil); got != nil {
		t.Error("clear words were asked about:", got)
	}
	if got := h.unsure("the song is cool", step, nil); got == nil || got.Action == "mute" {
		t.Error("unclear words ran:", got)
	}
	for _, q := range questions.Open() {
		questions.Answer(q.ID, false)
	}
}
