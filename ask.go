//go:build windows

package main

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	"field/awake"
	"field/chain"
	"field/correct"
	"field/flow"
	"field/learn"
	"field/local"
	"field/mcpin"
	"field/quiet"
	"field/router"
	"field/yes"
)

/* Asking in plain words. The AI on this PC only chooses actions from the list below and a name for each;
   every choice then goes through the same checks as a click. Nothing here can send, buy or change security,
   what installs, ends or removes something asks first, and nothing of the question leaves the PC. */

type answer struct {
	Action string `json:"action"`
	Name   string `json:"name"`
	Say    string `json:"say"`
	ID     string `json:"id,omitempty"`    // of several steps, which report as they go
	Going  bool   `json:"going,omitempty"` // of a lesson: what is typed next is an answer
}

// theAI is the model on this PC that answers: the one switched to if it runs here, else "local" from ai.json, which is
// Ollama's unless the person chose another.
func theAI(ctx context.Context, name string) (*local.AI, error) {
	all, err := ais()
	if err != nil {
		return nil, err // rather than use another model than the person chose
	}
	p := all.Local()
	own := local.Own{Kind: p.Kind, Address: p.Address, Model: p.Model}
	if name != "" {
		own.Model = name
	}
	return findLocal(ctx, own)
}

func model(ctx context.Context) (string, error) {
	a, err := theAI(ctx, "")
	if err != nil {
		return "", err
	}
	return a.Model, nil
}

// ask answers a request. own says the words are the person's: only those are recalled or learned from.
func (h *hub) ask(ctx context.Context, q string, own bool) (*answer, error) {
	if q = strings.TrimSpace(q); q == "" || len(q) > 2000 {
		return nil, errUnknown
	}
	if playing() {
		return nil, errGame
	}
	name, rest, named := namedSkill(q)
	if own && !named {
		if a := h.habitSaid(q); a != nil {
			return a, nil
		}
		if a := h.rulesSaid(q); a != nil {
			return a, nil
		}
		if a := h.listsSaid(q); a != nil {
			return a, nil
		}
		if a := h.addTools(q); a != nil {
			return a, nil
		}
		if a, ours, err := h.job(q); ours {
			return a, err
		}
		forgetRan() // "that" is only ever the request just before
		if a, ours, err := h.lesson(ctx, q); ours {
			return a, err
		}
	}
	if a := h.recalled(q, own); a != nil && !named {
		tally((*router.Book).Free)
		return a, nil
	}
	if own { // the rules are for the person's words, not for ones an AI drew on a panel
		if a := h.fixed(q); a != nil {
			return a, nil
		}
	}
	who, err := boxAI()
	if err != nil {
		return nil, err
	}
	if who.Cloud() && !cloudLet(who.Name) { // chosen before Duskgrass last started, or by the settings
		if err := askCloud(who, func() error { return nil }); err != nil {
			return nil, err
		}
		return &answer{Action: "answer", Say: "Say yes to " + who.Name + " first, then ask again"}, nil
	}
	if who.Cloud() {
		if asked, err := h.boxWithin(who); err != nil {
			return nil, err
		} else if asked {
			return &answer{Action: "answer", Say: "Answer the question about " + who.Name + " first"}, nil
		}
	}
	ctx, stop := context.WithTimeout(ctx, 60*time.Second)
	defer stop()
	m := ""
	if named {
		return h.useSkill(ctx, who, name, rest)
	}
	if !who.Cloud() {
		if m, err = model(ctx); err != nil {
			return nil, err
		}
	}
	if h.wantsPanel(ctx, q, m, who) {
		lately.Add(q, `{"steps":[{"action":"show","name":""}],"say":""}`, time.Now())
		return &answer{Action: "show", ID: h.drawPanel(q, who)}, nil
	}
	var modeNames, gameNames []string
	for _, x := range modes() {
		modeNames = append(modeNames, x.Name)
	}
	for _, x := range games() {
		gameNames = append(gameNames, x.Name)
	}
	apps, _ := appCommands()
	join := func(l []string) string { return strings.Join(l, ", ") }
	names := strings.NewReplacer("{modes}", join(modeNames), "{apps}", join(apps), "{games}", join(gameNames))
	added := addedServers()
	rules, ids := "You control a Windows PC for its owner. Choose the action for the request, with its name, and say in one short plain sentence what you do. Most requests are one step, and you never add one the owner did not ask for: starting a game does not switch the mode too. Only when the owner asks for several things, give one step for each, in their order, at most five. A request may go on from the one before it, such as louder, a little more, that one too, or another one instead: then use what was said and what is on now, and change the same thing as before.\n", []string{}
	for _, a := range actions {
		if a.words != "" && (a.id != "added-tool" || len(added) > 0 && !who.Cloud()) { // what was added stays here
			rules, ids = rules+a.id+": "+names.Replace(a.words)+"\n", append(ids, a.id)
		}
	}
	rules = strings.Replace(rules, "{added}", mcpin.Words(added), 1)
	rules += "page: show a page, for any question about the owner's own things, because only the pages know them. Names: waiting (everything that waits for the owner now, today and soon, their notifications, what isn’t working and the morning brief, with reminders), business{business}, personal (events{personal}), games, pc (processor, memory, disks, updates), server (backups{server}), files (folders, downloads, documents, Google Drive), claude (what was given to Claude and its answers), network (all online accounts and which of them need attention), privacy (VPN, firewall, trackers), devices (key lights, mouse, headphones), settings, map (every program on the PC)" + partPages + "\n" +
		"show: draw a panel on the screen. Choose it whenever the owner asks to compare, chart or list something, for a packing list or the steps to do something, to plan something or be asked what is needed, for options to pick from, or for a slider or buttons. A slider is show, not volume or screen, which set a level. Name is empty\n" +
		"answer: only reply, for a question you can answer yourself; put the full answer in say, at most three sentences\n" +
		"none: the request needs something else, such as deleting files, writing or sending a message or an email, buying or changing security; say that you can't do that from here, and do not do something near it instead\n" +
		"map: " + mapWords + "\n" +
		"Use names exactly as listed. Never invent a name."
	for _, page := range []string{"business", "personal", "server"} { // what the person calls them
		var called []string
		for _, a := range profile().Areas {
			if who.Cloud() { // what the person calls the parts of their life stays here
				break
			}
			if slices.Contains(a.DayAreas, page) {
				called = append(called, append([]string{a.Name}, a.Words...)...)
			}
		}
		text := join(called)
		if page == "business" && text != "" {
			text = " (what needs doing, " + text + ")"
		} else if text != "" {
			text = ", " + text
		}
		rules = strings.Replace(rules, "{"+page+"}", text, 1)
	}
	rules, ids = offerSkills(rules, ids)
	enum, _ := json.Marshal(append(ids, "page", "show", "answer", "none", "map"))
	schema := json.RawMessage(`{"type":"object","properties":{"steps":{"type":"array","minItems":1,"maxItems":5,"items":{"type":"object","properties":{"action":{"type":"string","enum":` + string(enum) + `},"name":{"type":"string"}},"required":["action","name"]}},"say":{"type":"string"}},"required":["steps","say"]}`)
	// what is on now goes with the request, so that the rules stay the same from one request to the next and need not be read again
	now := nowWords() + q
	began, said := time.Now(), ""
	history := slices.Clone(lately.Before(time.Now()))
	if who.Cloud() {
		said, err = askBox(ctx, who, rules, now, schema, history)
	} else {
		said, err = chat(ctx, m, rules, now, schema, 6144, history...)
	}
	tookFor(who.Name, time.Since(began))
	if err != nil {
		thrown(who.Name)
		return nil, err
	}
	var all struct {
		Steps []answer `json:"steps"`
		Say   string   `json:"say"`
	}
	if json.Unmarshal([]byte(said), &all) != nil || len(all.Steps) == 0 {
		thrown(who.Name)
		return nil, errors.New("The AI's answer could not be read")
	}
	for _, s := range all.Steps {
		if s.Action == "skill" && slices.Contains(ids, "skill") { // a skill only answers, so it is not one step of several
			return h.useSkill(ctx, who, s.Name, q)
		}
		if s.Action == "map" { // a question about the PC, which only answers: the person's own words are walked
			return h.fromMap(ctx, who, q)
		}
	}
	// every step is checked before the first one runs
	var planned []chain.Step
	for _, a := range all.Steps {
		planned = append(planned, chain.Step{Action: a.Action, Name: a.Name})
	}
	words := []string{q}
	for _, t := range lately.Before(time.Now()) {
		words = append(words, t.Asked)
	}
	if err := chain.Allowed(planned, append(slices.Clone(ids), "page", "show", "answer", "none"), words...); err != nil {
		thrown(who.Name)
		return nil, err
	}
	if held := h.settle(q, &all.Steps, &all.Say); held != nil {
		return held, nil
	}
	// words that lean on what was said before, or that an AI wrote on a panel, teach nothing
	alone := own && len(lately.Before(time.Now())) == 0
	lately.Add(q, said, time.Now())
	if slices.ContainsFunc(all.Steps, func(a answer) bool { return a.Action == "show" }) {
		rest := slices.DeleteFunc(slices.Clone(all.Steps), func(a answer) bool { return a.Action == "show" })
		if len(rest) == 0 {
			return &answer{Action: "show", ID: h.drawPanel(q, who)}, nil
		}
		h.couldNot(q, "A panel has to be asked for on its own")
		all.Steps = rest
	}
	var asked []chain.Step
	for _, x := range all.Steps {
		asked = append(asked, chain.Step{Action: x.Action, Name: x.Name})
	}
	if kept := chain.Unasked(asked, q); len(kept) != len(asked) {
		all.Steps = slices.DeleteFunc(all.Steps, func(x answer) bool {
			return !slices.ContainsFunc(kept, func(s chain.Step) bool { return s.Action == x.Action && s.Name == x.Name })
		})
		all.Say = stepWords(kept[0].Action, kept[0].Name) // what it wrote spoke of what was left out
	}
	list := tidySteps(all.Steps)
	if unsure := h.unsure(q, list, history); unsure != nil {
		return unsure, nil
	}
	if len(list) > 1 {
		if slices.ContainsFunc(list, func(s chain.Step) bool { return s.Action == "none" }) {
			h.couldNot(q, "Part of it is something nothing here does")
		}
		for i := range list {
			list[i].AI = true
		}
		if own {
			setStepsSaid(corrected(q, stepsBefore(history), list))
		} else {
			setStepsSaid(nil)
		}
		id, err := h.startSteps(list)
		if err == nil && own {
			var keys []learn.Key
			for _, s := range list {
				keys = append(keys, learn.Key{Action: s.Action, Name: s.Name})
			}
			if len(all.Steps) == len(planned) { // a part that was left out would be missing for good
				ran.Going(id, keys)
			}
			if alone {
				h.heard(q, keys)
			}
		}
		return &answer{Action: "steps", ID: id}, err
	}
	a := answer{Action: list[0].Action, Name: list[0].Name, Say: all.Say}
	switch a.Action {
	case "answer", "none", "page": // the page shows these itself
		if a.Name == "files" {
			a.Name = "drive"
		}
		if a.Action == "page" && own {
			noteRan(learn.Key{Action: a.Action, Name: a.Name})
		}
		return &a, nil
	}
	if !slices.Contains(ids, a.Action) { // only what it was offered
		return nil, errUnknown
	}
	if needsYes(a.Action) {
		a.Say = "" // the question says it, and nothing has been done yet
	}
	mark := boxMark()
	err = h.boxDo(a.Action, a.Name)
	if !who.Cloud() && misworded(err) {
		err = h.again(ctx, m, rules, now, said, schema, history, &a, err)
	}
	if own {
		boxSaid(mark, corrected(q, stepsBefore(history), list))
	}
	if err == nil && own && len(all.Steps) == len(planned) {
		noteRan(learn.Key{Action: a.Action, Name: a.Name})
	}
	if err == nil && alone {
		h.heard(q, []learn.Key{{Action: a.Action, Name: a.Name}})
	}
	if s := flowSaid(); s != "" { // the time that was really set, not the one the AI names
		a.Say = s
	}
	return &a, err
}

// unsure puts a yes card in front of a change the person's words do not clearly ask for, and gives the answer that
// says so. A step that asks anyway needs no second question.
func doubtLines(q string, list []chain.Step) []string {
	l := []string{"You said: " + q, "It was not clear that you asked for this"}
	if slices.ContainsFunc(list, func(s chain.Step) bool { return slices.Contains(cantUndo, s.Action) }) {
		l = append(l, "This can\u2019t be undone")
	}
	return l
}

func stepsBefore(history []chain.Turn) (before []chain.Step) {
	if len(history) > 0 {
		var last struct {
			Steps []answer `json:"steps"`
		}
		json.Unmarshal([]byte(history[len(history)-1].Said), &last)
		for _, s := range last.Steps {
			before = append(before, chain.Step{Action: s.Action, Name: s.Name})
		}
	}
	return before
}

func (h *hub) unsure(q string, list []chain.Step, history []chain.Turn) *answer {
	before := stepsBefore(history)
	var doubted []string
	for i, v := range chain.Gate(q, list, before...) {
		if v == chain.Ask && !needsYes(list[i].Action) {
			doubted = append(doubted, stepWords(list[i].Action, list[i].Name))
		}
	}
	if len(doubted) == 0 {
		return nil
	}
	said := corrected(q, before, list)
	run := func() error {
		if len(list) > 1 {
			setStepsSaid(said)
			_, err := h.startSteps(list)
			return err
		}
		mark := boxMark()
		err := h.boxDo(list[0].Action, list[0].Name)
		boxSaid(mark, said)
		return err
	}
	ask := yes.Question{Title: "Do this? " + strings.Join(doubted, ", "), Lines: doubtLines(q, list), Yes: "Do it", Refused: func() { h.offerTest(said, correct.No) }}
	if _, err := questions.Ask(ask, run); err != nil {
		return &answer{Action: "none", Say: "Nothing was changed. " + err.Error()}
	}
	return &answer{Action: "answer", Say: "Answer the question first. Nothing has changed"}
}

// misworded says whether an action failed because its name was not written in a way it reads. Such a failure has
// changed nothing.
func misworded(err error) bool {
	return errors.Is(err, errUnknown) || errors.Is(err, quiet.ErrWords) || errors.Is(err, awake.ErrWords)
}

// again tells the AI on this PC what went wrong and lets it write the name once more. Only the same action is taken
// from it, so a second try can never do a different thing from the first. If it still fails, the first error stands.
func (h *hub) again(ctx context.Context, m, rules, now, said string, schema json.RawMessage, history []chain.Turn, a *answer, failed error) error {
	second, err := chat(ctx, m, rules, "That did not work: "+failed.Error()+". Give the same action again, with its name written as the rules say.",
		schema, 6144, append(history, chain.Turn{Asked: now, Said: said})...)
	var all struct {
		Steps []answer `json:"steps"`
	}
	if err != nil || json.Unmarshal([]byte(second), &all) != nil {
		return failed
	}
	var steps []chain.Step
	for _, x := range all.Steps {
		steps = append(steps, chain.Step{Action: x.Action, Name: x.Name})
	}
	name, ok := chain.Retry(chain.Step{Action: a.Action, Name: a.Name}, steps)
	if !ok || h.boxDo(a.Action, name) != nil {
		return failed
	}
	a.Name = name
	return nil
}

// settle puts fixed rules over what the AI chose, from the person's own words. A time they said is counted here, and a
// web search they did not ask for never runs by itself, so the words of a message or a note reach no search site. It
// gives back an answer when nothing is to run.
func (h *hub) settle(q string, steps *[]answer, say *string) *answer {
	refused := -1
	for i, s := range *steps {
		switch s.Action {
		case "awake", "quiet":
			name, ok := flow.Held(s.Name, q)
			if !ok {
				return &answer{Action: "none", Say: "Say for how long, such as 30 minutes or until 18:00"}
			}
			if name != s.Name {
				(*steps)[i].Name, *say = name, stepWords(s.Action, name)
			}
		case "remind": // code reads the time, from the words as they were said and not as the AI wrote them out
			if _, ok, _ := flow.Remind(q, time.Now()); ok && len(*steps) == 1 {
				(*steps)[i].Name = q
			}
		case "web":
			verdict := router.Search(q)
			if verdict == router.SearchRun {
				continue
			}
			if verdict == router.SearchAsk && len(*steps) == 1 {
				name := s.Name
				ask := outsideAsks["web"](name)
				ask.AI = true
				if _, err := questions.Ask(ask, func() error { return h.do("web", name) }); err == nil {
					return &answer{Action: "answer", Say: "Answer the question first. Nothing has been searched"}
				}
			}
			refused, (*steps)[i] = i, answer{Action: "none"}
			*say = "Nothing was searched or sent. To search the web, begin with “search for”"
		}
	}
	if refused >= 0 && len(*steps) > 1 { // the rest still runs: a step that only says no would stop what comes after it
		h.couldNot(q, "A search that was not asked for was left out")
		*steps = slices.DeleteFunc(*steps, func(s answer) bool { return s.Action == "none" && s.Name == "" })
		if len(*steps) == 0 {
			return &answer{Action: "none", Say: *say}
		}
	}
	return nil
}

// chat asks the AI on this PC once and gives back its words, which fit the schema. room is how much text it can hold,
// and before is what was just said, if that matters.
func chat(ctx context.Context, model, system, user string, schema json.RawMessage, room int, before ...chain.Turn) (string, error) {
	a, err := theAI(ctx, model) // looked up again, so that a model that has moved to a cloud is caught
	if err != nil {
		return "", err
	}
	return counted(a, localName()).Chat(ctx, system, user, schema, room, before...)
}
