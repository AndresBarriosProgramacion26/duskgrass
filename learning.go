//go:build windows

package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"field/chain"
	"field/flow"
	"field/learn"
	"field/router"
	"field/yes"
)

/* Duskgrass learns how the person uses it. The rules are in the package learn: what is usual at this hour or after what
   was just done, counted from the list of what was done, and what the person's own short words meant. No AI is given any
   of it, nothing leaves the PC, and nothing runs that the person did not choose or say. */

func learnedPath() string { return data("learned.json") }

func doneLists() []string { return []string{data("log-old.jsonl"), data("log.jsonl")} }

// learns says whether learning is on. A test copy keeps nothing.
func (h *hub) learns() bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return !h.set.NoLearn && apart == ""
}

// realKey puts the real program's name in place of the AI's word for it, so that the yes shows, and later opens, that
// program and no other. ok is false when no one program fits.
func realKey(k learn.Key) (learn.Key, bool) {
	if k.Action != "app" { // the other names are only taken as they are listed
		return k, true
	}
	own, _ := appCommands()
	name, ok := learn.Named(k.Name, own, installedNames())
	k.Name = name
	return k, ok
}

// spoken is how a thing is said, for the patterns.
func spoken(k learn.Key) string {
	if k.Action == "game" {
		for _, g := range games() {
			if g.ID == k.Name {
				return plainName(g.Name)
			}
		}
		return ""
	}
	return k.Name
}

func plainName(n string) string {
	return strings.TrimPrefix(strings.NewReplacer("®", "", "™", "").Replace(n), "Tom Clancy's ")
}

// findNamed gives the mode, program or game of that name, if there is one.
func findNamed(action, name string) (learn.Key, bool) {
	var all []string
	switch action {
	case "mode":
		for _, m := range modes() {
			all = append(all, m.Name)
		}
	case "app":
		names, _ := appCommands()
		all = append(names, installedNames()...)
	case "game":
		for _, g := range games() {
			if strings.EqualFold(plainName(g.Name), name) {
				return learn.Key{Action: action, Name: g.ID}, true
			}
		}
	}
	for _, n := range all {
		if strings.EqualFold(n, name) {
			return learn.Key{Action: action, Name: n}, true
		}
	}
	return learn.Key{}, false
}

// stepping is the words whose steps are on their way, so that they go back to the AI if one of them fails.
var stepping struct {
	sync.Mutex
	id, said string
}

// stepsEnded hears how a list of steps went.
func (h *hub) stepsEnded(x chain.Run) {
	if x.Over {
		ran.Ended(x.ID, !slices.ContainsFunc(x.List, func(s chain.Step) bool { return s.State != "done" }), time.Now())
	}
	stepping.Lock()
	defer stepping.Unlock()
	if !x.Over || x.ID != stepping.id {
		return
	}
	if slices.ContainsFunc(x.List, func(s chain.Step) bool { return s.State == "failed" }) {
		learn.Drop(learnedPath(), stepping.said, time.Now())
	}
	stepping.id, stepping.said = "", ""
}

// recalled does what a fixed function the person said yes to makes of the words, without asking an AI. One that does not
// work is left to the AI, which gets its turn.
func (h *hub) recalled(q string, own bool) *answer {
	if !own || !h.learns() {
		return nil
	}
	now := time.Now()
	keys, ok := learn.Recall(learnedPath(), q, now)
	by := ""
	if !ok {
		var k learn.Key
		if k, by, ok = learn.Match(learnedPath(), q, spoken, findNamed, now); !ok {
			return nil
		}
		keys = []learn.Key{k}
	}
	if own, _ := appCommands(); by == "" && learn.Gone(keys, own, installedNames()) {
		// said here and ended, or the AI would be asked and could open the other program under the old name
		learn.Unsaved(learnedPath(), now) // the words stay, in case it comes back
		i := slices.IndexFunc(keys, func(k learn.Key) bool { return k.Action == "app" && !learn.Still(k.Name, own, installedNames()) })
		return &answer{Action: "none", Say: keys[i].Name + " is not installed any more, so nothing was opened"}
	}
	for _, k := range keys { // what was learned is held to the same rules as what an AI says now
		if k.Action == "web" && router.Search(q) != router.SearchRun {
			return nil
		}
		if k.Action == "awake" || k.Action == "quiet" {
			if name, ok := flow.Held(k.Name, q); !ok || name != k.Name {
				return nil
			}
		}
	}
	var list []answer
	for _, k := range keys {
		list = append(list, answer{Action: k.Action, Name: k.Name})
	}
	var a *answer
	switch {
	case slices.ContainsFunc(keys, func(k learn.Key) bool { return needsYes(k.Action) }):
		learn.Drop(learnedPath(), q, now)
		return nil
	case len(keys) > 1:
		stepping.Lock()
		defer stepping.Unlock()
		id, err := h.startSteps(tidySteps(list))
		if err != nil { // something else is still going: the AI's way says so
			return nil
		}
		stepping.id, stepping.said = id, q
		ran.Going(id, keys)
		a = &answer{Action: "steps", ID: id}
	default:
		if h.boxDo(keys[0].Action, keys[0].Name) != nil {
			if by != "" {
				learn.Failed(learnedPath(), by, now)
			} else {
				learn.Drop(learnedPath(), q, now)
			}
			return nil
		}
		a = &answer{Action: keys[0].Action, Name: keys[0].Name, Say: stepWords(keys[0].Action, keys[0].Name)}
	}
	if len(keys) == 1 {
		noteRan(keys...)
	}
	said, _ := json.Marshal(map[string]any{"steps": list, "say": ""})
	lately.Add(q, string(said), now) // so that "that one too" still has something to go on
	return a
}

// heard notes what the AI chose, and asks the person about a function that could start now. Only a yes starts one.
func (h *hub) heard(q string, keys []learn.Key) {
	if len(keys) == 0 || !h.learns() {
		return
	}
	keys = slices.Clone(keys)
	for i, k := range keys {
		var ok bool
		if keys[i], ok = realKey(k); !ok {
			return
		}
	}
	now := time.Now()
	learn.Heard(learnedPath(), q, keys[0], now, keys[1:]...)
	p, ok := learn.Propose(learnedPath(), spoken, now)
	if !ok {
		return
	}
	ask := yes.Question{Yes: "Use it", Lines: []string{"It runs on this PC with no AI", "Take it away any time under What it has learned"}}
	if f := p.Like; f != nil {
		ask.Title = "Do “" + strings.TrimSpace(f.Before+" … "+f.After) + "” without the AI from now on?"
		ask.Lines = append([]string{"Made from: " + strings.Join(f.From, ", ")}, ask.Lines...)
	} else {
		var does []string
		for _, k := range p.Words.Keys() {
			does = append(does, stepWords(k.Action, k.Name))
		}
		ask.Title = "Do “" + p.Words.Said + "” without the AI from now on?"
		ask.Lines = append([]string{strings.Join(does, ", then ")}, ask.Lines...)
	}
	askWhenSeen(keys, func() { questions.Ask(ask, func() error { return learn.Use(learnedPath(), p.ID, time.Now()) }) })
}

// ran is what the request just before this one did, once it has worked, so that the person can give it a name.
var ran learn.Last

// noteRan is for something that is done. What only asked so far counts after its yes.
func noteRan(keys ...learn.Key) {
	if len(keys) == 1 && needsYes(keys[0].Action) {
		ran.Asked(keys[0])
		return
	}
	ran.Done(keys, time.Now())
}

func forgetRan() { ran.Forget() }

var errLearnOff = errors.New("Learning is off, so nothing is kept. Turn it on in Settings")

// job takes what was typed, if it names the last thing done or is the name of a saved job. Both are the person's words
// only, and neither goes near an AI.
func (h *hub) job(q string) (*answer, bool, error) {
	now := time.Now()
	if name, ok := learn.Naming(q); ok {
		a, err := h.saveJob(name, now)
		return a, true, err
	}
	if !h.learns() {
		return nil, false, nil
	}
	name, keys, ok := learn.FindJob(learnedPath(), q, now)
	if !ok {
		return nil, false, nil
	}
	forgetRan()
	a, err := h.runJob(name, keys)
	if err == nil {
		learn.Ran(learnedPath(), name, time.Now())
		said, _ := json.Marshal(map[string]any{"steps": jobSteps(keys), "say": ""})
		lately.Add(q, string(said), time.Now())
	}
	return a, true, err
}

func (h *hub) saveJob(name string, now time.Time) (*answer, error) {
	if !h.learns() {
		return nil, errLearnOff
	}
	if _, _, ok := router.Fixed(name, routerNames()); ok {
		return nil, errors.New("“" + name + "” already means something. Choose another name")
	}
	keys, err := ran.Take(now)
	if err != nil {
		return nil, err
	}
	var does []string
	for i, k := range keys {
		if k.Action == "app" { // kept by the real program's name, so that the job opens that one and no other
			real, ok := realKey(k)
			if !ok {
				return nil, errors.New("I can't tell which program “" + k.Name + "” is")
			}
			keys[i], k = real, real
		}
		does = append(does, stepWords(k.Action, k.Name))
	}
	replaced, err := learn.SaveJob(learnedPath(), name, keys, now)
	if err != nil {
		return nil, err
	}
	say := "Saved. “" + name + "” now does: " + strings.Join(does, ", then ") + ". No AI needed"
	if replaced {
		say = "Replaced. “" + name + "” now does: " + strings.Join(does, ", then ") + ". No AI needed"
	}
	if slices.ContainsFunc(keys, func(k learn.Key) bool { return needsYes(k.Action) }) {
		say += ". What asks first still asks every time"
	}
	return &answer{Action: "answer", Say: say}, nil
}

// savedJobs is the saved jobs as the person reads them.
func savedJobs(jobs []learn.Job) []map[string]string {
	l := []map[string]string{}
	for _, j := range jobs {
		var does []string
		for _, k := range j.Steps {
			does = append(does, stepWords(k.Action, k.Name))
		}
		l = append(l, map[string]string{"name": j.Name, "does": strings.Join(does, ", then ")})
	}
	return l
}

func jobSteps(keys []learn.Key) []answer {
	var l []answer
	for _, k := range keys {
		l = append(l, answer{Action: k.Action, Name: k.Name})
	}
	return l
}

// missingFor says what a step needs that is no longer there. It is checked for all steps before the first one runs.
func missingFor(k learn.Key) string {
	if k.Action != "page" && !slices.ContainsFunc(actions, func(a action) bool { return a.id == k.Action && a.words != "" }) {
		return "something it does is no longer offered"
	}
	switch k.Action {
	case "mode":
		if !slices.ContainsFunc(modes(), func(m Mode) bool { return m.Name == k.Name }) {
			return "the mode " + k.Name + " is gone"
		}
	case "app": // the very program it was saved with, not another one with that in its name
		own, _ := appCommands()
		if !learn.Still(k.Name, own, installedNames()) {
			return "the program " + k.Name + " is gone"
		}
	case "game":
		if !slices.ContainsFunc(games(), func(g Game) bool { return g.ID == k.Name || strings.EqualFold(g.Name, k.Name) }) {
			return "the game " + k.Name + " is gone"
		}
	}
	return ""
}

func (h *hub) runJob(name string, keys []learn.Key) (*answer, error) {
	for _, k := range keys {
		if why := missingFor(k); why != "" {
			return nil, errors.New("“" + name + "” did not run, because " + why + ". Nothing was done")
		}
	}
	list := tidySteps(jobSteps(keys))
	for i := range list {
		list[i].Whole = true
	}
	if len(list) > 1 {
		id, err := h.startSteps(list)
		return &answer{Action: "steps", ID: id}, err
	}
	k := keys[0]
	if k.Action == "page" {
		return &answer{Action: "page", Name: k.Name}, nil
	}
	flowSaid()
	if err := h.do(k.Action, k.Name); err != nil {
		return nil, err
	}
	a := &answer{Action: k.Action, Name: k.Name}
	if !needsYes(k.Action) { // otherwise the question says it, and nothing has been done yet
		a.Say = stepWords(k.Action, k.Name)
	}
	if s := flowSaid(); s != "" {
		a.Say = s
	}
	return a, nil
}

func (h *hub) learnRoutes(mux *http.ServeMux, hidden func(http.ResponseWriter) bool, give func(http.ResponseWriter, any, error)) {
	mux.HandleFunc("GET /usual", func(w http.ResponseWriter, r *http.Request) {
		if hidden(w) {
			return
		}
		list := []learn.Key{}
		if h.learns() {
			b, err := learn.Open(learnedPath(), time.Now())
			if err == nil { // without the book, what was turned down is not known
				list = append(list, learn.Usual(learn.Read(doneLists()...), time.Now(), b.Never)...)
			}
		}
		give(w, map[string]any{"list": list}, nil)
	})
	mux.HandleFunc("GET /learned", func(w http.ResponseWriter, r *http.Request) {
		if hidden(w) {
			return
		}
		now := time.Now()
		b, err := learn.Open(learnedPath(), now)
		l := learn.Read(doneLists()...)
		give(w, map[string]any{"on": h.learns(), "saved": b.Saved, "functions": append([]learn.Function{}, b.Functions(spoken, now)...), "words": append([]learn.Phrase{}, b.Known()...), "jobs": savedJobs(b.Jobs), "never": append([]learn.Key{}, b.Never...),
			"usual": append([]learn.Key{}, learn.Usual(l, now, b.Never)...), "record": learn.Check(l, now, b.Never)}, err)
	})
	mux.HandleFunc("POST /learned/", func(w http.ResponseWriter, r *http.Request) {
		if hidden(w) {
			return
		}
		var b body
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&b) != nil {
			http.Error(w, "bad request", 400)
			return
		}
		var err error
		asked := false
		switch r.URL.Path {
		case "/learned/forget":
			err = learn.Forget(learnedPath(), b.Name, time.Now())
		case "/learned/use":
			err = learn.Use(learnedPath(), b.Name, time.Now())
		case "/learned/job/forget":
			err = learn.ForgetJob(learnedPath(), b.Name, time.Now())
		case "/learned/remove":
			err = learn.Remove(learnedPath(), b.Name, time.Now())
		case "/learned/never":
			err = learn.Never(learnedPath(), learn.Key{Action: b.What, Name: b.Name}, time.Now())
		case "/learned/clear":
			k, _ := keptBy("learn")
			err = h.askForget(k)
			asked = err == nil
		default:
			err = errUnknown
		}
		give(w, map[string]any{"asked": asked}, err)
	})
}
