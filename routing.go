//go:build windows

package main

import (
	"encoding/json"
	"slices"
	"strings"
	"sync"
	"time"

	"field/learn"
	"field/local"
	"field/router"
	"field/yes"
)

/* Each request goes to the cheapest thing that can do it (package router): what was learned, a fixed rule, and only then
   the AI chosen for the box. What each AI used is counted, without a word of any request. */

var spentBook = sync.OnceValue(func() *router.Book { return &router.Book{Path: data("ai-spent.json")} })

// tally writes into the counts, unless the person switched them off. A test copy keeps nothing.
func tally(f func(*router.Book, time.Time) error) {
	if apart == "" && !readSettings().NoSpent {
		f(spentBook(), time.Now())
	}
}

func countUse(name string, u router.Use) {
	tally(func(b *router.Book, now time.Time) error { return b.Used(name, u, now) })
}

func thrown(name string) {
	tally(func(b *router.Book, now time.Time) error { return b.Thrown(name, now) })
}

func counted(a *local.AI, name string) *local.AI {
	a.Spent = func(u local.Use) { countUse(name, router.Use{In: u.In, Out: u.Out}) }
	return a
}

// routerNames are the names of what a rule may open. A game also stands in the Start menu, and is a game.
func routerNames() (n router.Names) {
	for _, m := range modes() {
		n.Modes = append(n.Modes, m.Name)
	}
	for _, g := range games() {
		n.Games = append(n.Games, g.Name)
	}
	apps, _ := appCommands()
	for _, a := range slices.Concat(apps, installedNames()) {
		if !slices.ContainsFunc(n.Games, func(g string) bool { return strings.EqualFold(g, a) }) {
			n.Apps = append(n.Apps, a)
		}
	}
	return n
}

// fixed is the step with no AI, answered as the AI would have. Nil when no rule fits, so the AI gets its turn.
func (h *hub) fixed(q string) *answer {
	action, name, ok := router.Fixed(q, routerNames())
	if !ok || !router.Plain(action) || needsYes(action) || h.boxDo(action, name) != nil {
		return nil
	}
	tally((*router.Book).Free)
	noteRan(learn.Key{Action: action, Name: name})
	said, _ := json.Marshal(map[string]any{"steps": []answer{{Action: action, Name: name}}, "say": ""})
	lately.Add(q, string(said), time.Now()) // so that "that one too" still has something to go on
	return &answer{Action: action, Name: name, Say: stepWords(action, name)}
}

func forgetSpentPlan(*hub, string) (yes.Question, func() error, error) {
	return yes.Question{Title: "Forget what the AIs used?", Lines: []string{"The counts of requests and tokens are removed from this PC"}, Yes: "Forget it", Grave: true},
		andSetAside(func() error { return spentBook().Clear() }), nil
}
