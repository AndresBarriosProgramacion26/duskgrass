//go:build windows

package main

import (
	"maps"
	"slices"
	"time"

	"field/budget"
	"field/flow"
	"field/handoff"
	"field/providers"
	"field/router"
	"field/yes"
)

/* The limits on each AI, from ai.json, in the package budget. Nothing new starts on one that is at its limit, a job that
   is going is left to finish, and the person is asked what to do instead. Another AI is never taken without that yes. */

func budgets() budget.Book { return budget.Book{Dir: mine()} }

// localName is the AI on this PC that stands in when the person says so.
func localName() string {
	a, err := ais()
	if err != nil {
		return handoff.Here
	}
	return a.Local().Name
}

// claudeName is the provider that jobs for Claude are counted under.
func claudeName() string {
	if a, err := ais(); err == nil {
		if p := a.For(providers.Jobs); p.Kind == providers.Claude {
			return p.Name
		}
	}
	return "claude"
}

func heardClaude(agent string, line []byte) {
	name := agent
	if name == "" {
		name = claudeName()
	}
	if line == nil {
		budgets().Unsaid(name, time.Now())
		return
	}
	budgets().Heard(name, line, time.Now())
	if u, ok := router.ClaudeUse(line); ok {
		countUse(name, u)
	}
}

// within lets something new start on the provider if it is inside its limit, and says false. Else it puts the question to
// the person and says true: at the limit whether instead should be done, on this PC, and where what was used can't be read
// whether to go ahead.
func inBudget(name, yesDoes string, goAhead, instead func() error) (asked bool, err error) {
	st, err := budgets().Check(name, time.Now())
	if err != nil {
		return false, err
	}
	q := yes.Question{Title: name + " is at its limit", Yes: "Use this PC's AI", Lines: []string{st.Why,
		yesDoes, "Or leave it, and ask again when the limit allows. The limit is set in ai.json"}}
	run := instead
	switch {
	case st.Ask:
		q = yes.Question{Title: "Use " + name + "?", Yes: "Go ahead", Lines: []string{st.Why, "It is paid by use, so each one is asked about until that can be read"}}
		run = goAhead
	case !st.Full:
		return false, nil
	}
	_, err = questions.Ask(q, run)
	return true, err
}

// budgetLines are the warnings in the list of what waits. Each stays while its limit is near.
func budgetLines() (l []flow.Item) {
	w := budgets().Warnings(time.Now())
	for _, name := range slices.Sorted(maps.Keys(w)) {
		title := name + " is near its limit"
		if w[name].Full {
			title = name + " is at its limit"
		}
		l = append(l, flow.Item{Kind: "offer", Title: title, Note: w[name].Why, Area: "claude"})
	}
	return l
}
