//go:build windows

package main

import (
	"errors"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"field/flow"
	"field/router"
	"field/rules"
	"field/yes"
)

/* "When this, do that", said once in the ask box. The words are read with no AI, a yes to exactly what will happen makes
   the rule, and its steps are only ones that never ask. The rules themselves are in package rules. */

// one book, so that the box and the loop that runs the rules never write over each other
var ownRules = sync.OnceValue(func() *rules.Book { return &rules.Book{Path: data("rules.json")} })

// ruleStep reads one thing a rule may do: what the rules with no AI would do at once, or saying something.
func ruleStep(words string) (rules.Step, bool) {
	if text, ok := strings.CutPrefix(words, "tell me "); ok {
		return rules.Step{Action: "tell", Name: text}, true
	}
	action, name, ok := router.Fixed(words, routerNames())
	if !ok || !router.Plain(action) || needsYes(action) {
		return rules.Step{}, false
	}
	return rules.Step{Action: action, Name: name}, true
}

func ruleWords(s rules.Step) string {
	if s.Action == "tell" {
		return "Tell you: " + s.Name
	}
	return stepWords(s.Action, s.Name)
}

func ruleSteps(r rules.Rule) string {
	l := []string{}
	for _, s := range r.Steps {
		l = append(l, ruleWords(s))
	}
	return strings.Join(l, ", then ")
}

var (
	myRules    = regexp.MustCompile(`(?i)^(?:show )?(?:me )?(?:my )?rules\??$`)
	dropRule   = regexp.MustCompile(`(?i)^(?:remove|stop|delete|forget) rule (\d+)$`)
	rulesSoFar = regexp.MustCompile(`(?i)^what (?:did|have) my rules (?:do|done)\??$`)
)

// rulesSaid answers the words about rules, and is nil for any other words.
func (h *hub) rulesSaid(q string) *answer {
	say := func(s string) *answer { return &answer{Action: "answer", Say: s} }
	failed := func(err error) *answer { return say(err.Error()) }
	switch m := dropRule.FindStringSubmatch(q); {
	case myRules.MatchString(q), rulesSoFar.MatchString(q):
		l, err := ownRules().List()
		if err != nil {
			return failed(err)
		}
		if len(l) == 0 {
			return say("No rules yet. Say one, such as: every weekday at 9am, open Gmail")
		}
		rows := [][]string{}
		for _, r := range l {
			ran := "Not yet"
			if !r.Ran.IsZero() {
				ran = r.Ran.Format("2 Jan 15:04") + ", " + r.How
			}
			rows = append(rows, []string{strconv.Itoa(r.ID), r.Trigger(), ruleSteps(r), ran})
		}
		return h.table("Your rules", []string{"Rule", "When", "Does", "Last run"}, rows)
	case m != nil:
		id, _ := strconv.Atoi(m[1])
		l, err := ownRules().List()
		if err != nil {
			return failed(err)
		}
		i := slices.IndexFunc(l, func(r rules.Rule) bool { return r.ID == id })
		if i < 0 {
			return say("There is no rule with that number")
		}
		if _, err := questions.Ask(yes.Question{Title: "Remove rule " + m[1] + "?", Yes: "Remove it", Done: "Removed",
			Lines: []string{l[i].Trigger() + ": " + ruleSteps(l[i])}}, func() error { return ownRules().Remove(id) }); err != nil {
			return failed(err)
		}
		return say("Answer the question to remove it")
	}
	r, ours, err := rules.Parse(q, ruleStep)
	if !ours {
		return nil
	}
	if err != nil {
		return failed(err)
	}
	if r.When == "mode" {
		i := slices.IndexFunc(modes(), func(m Mode) bool { return strings.EqualFold(m.Name, r.Mode) })
		if i < 0 {
			return say("There is no mode called " + r.Mode)
		}
		r.Mode = modes()[i].Name
	}
	lines := []string{r.Trigger()}
	for _, s := range r.Steps {
		lines = append(lines, ruleWords(s))
	}
	lines = append(lines, "It runs by itself from now on, and not while a game has the screen. “My rules” lists them")
	if _, err := questions.Ask(yes.Question{Title: "Make this a rule?", Lines: lines, Yes: "Make it", Done: "Made"},
		func() error { return ownRules().Add(r, time.Now()) }); err != nil {
		return failed(err)
	}
	return say("Answer the question to make the rule")
}

// waitsNow puts words among what waits on the person, where they stay until ticked off, and flashes them.
func (h *hub) waitsNow(words string) {
	if h.keeps("waiting") {
		now := time.Now()
		flows().Add(flow.Reminder{Text: words, At: now, Set: now}, now)
		h.poke()
	}
	h.mu.Lock()
	hidden := h.set.Hide
	h.mu.Unlock()
	if !hidden {
		h.send("flash", words)
	}
}

// runRule does what one rule says.
func (h *hub) runRule(r rules.Rule) error {
	steps := []answer{}
	for _, s := range r.Steps {
		if s.Action == "tell" {
			h.waitsNow(s.Name)
			continue
		}
		// read again each time: a rule in the file is held to the same bar as one just said
		if !router.Plain(s.Action) || needsYes(s.Action) {
			return errors.New("a step would have to ask first, so it was left")
		}
		steps = append(steps, answer{Action: s.Action, Name: s.Name})
	}
	if len(steps) == 0 {
		return nil
	}
	_, err := h.startSteps(tidySteps(steps))
	return err
}

// watchRules looks a few times a minute for a rule that is due, and once a day for a date in a list that is near.
func (h *hub) watchRules() {
	started, mode := true, ""
	for ; ; time.Sleep(15 * time.Second) {
		if playing() {
			continue // what was due is still done afterwards, within the hour
		}
		h.datesNear(time.Now())
		h.noticeHabit(time.Now())
		on := nowMode()
		n := rules.Now{At: time.Now(), Started: started}
		if on != mode && !started {
			n.Mode = on
		}
		started, mode = false, on
		l, err := ownRules().List()
		if err != nil {
			continue
		}
		for _, r := range l {
			if !r.Due(n) {
				continue
			}
			how := "done"
			if err := h.runRule(r); err != nil {
				how = err.Error()
			}
			ownRules().Ran(r.ID, n.At, how)
			h.poke()
		}
	}
}
