//go:build windows

package main

// How often the person had to step in: said no to an AI, stopped one, or took something back. One line each in the record,
// holding no name, title or path, so that month can be set beside month.

import (
	"fmt"
	"time"

	changelog "field/history"
	"field/yes"
)

const checkKind = "check"

// noteCheck writes one of yes, no, stop or undo, unless the record is switched off.
func noteCheck(what string) {
	if !stepsRecorded() {
		return
	}
	if _, err := changelog.Add(historyDir(), changelog.Event{Who: "you", Source: "duskgrass", Kind: checkKind, Name: what}); err != nil {
		faultSaid("The record of changes could not be written")
	}
}

// heardAI counts the answer to what an outside AI asked. A result it only shows, closed with Done, is not a question.
func heardAI(q yes.Question, ok bool) {
	if q.Yes == "Done" {
		return
	}
	noteCheck(map[bool]string{true: "yes", false: "no"}[ok])
}

// checksByMonth says this month and the one before, leaving out a month with nothing in it.
func checksByMonth(events []changelog.Event, now time.Time) (out []string) {
	first := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location())
	for _, m := range []struct {
		name       string
		from, till time.Time
	}{{"This month", first, first.AddDate(0, 1, 0)}, {"Last month", first.AddDate(0, -1, 0), first}} {
		n := map[string]int{}
		for _, e := range events {
			if e.Kind == checkKind && !e.At.Before(m.from) && e.At.Before(m.till) {
				n[e.Name]++
			}
		}
		if len(n) > 0 {
			out = append(out, fmt.Sprintf("%s: said no to an AI %d of %d times it asked, stopped one %d, took back %d", m.name, n["no"], n["no"]+n["yes"], n["stop"], n["undo"]))
		}
	}
	return out
}
