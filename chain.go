//go:build windows

package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"field/chain"
	"field/correct"
)

/* Several things from one sentence, whether the AI took it apart or the page did. Each one goes through the same checks as a click,
   and one that asks first still asks first. The rules are in the package chain. */

var lately chain.Talk // the last few requests, in memory only

var stepper chain.Runner

func (h *hub) startSteps(list []chain.Step) (string, error) {
	if len(list) > 1 {
		job := newJob()
		for i := range list {
			list[i].Job = job
		}
	}
	return stepper.Start(list)
}

// doStep comes back when the step is really over, so that the next one meets what this one left.
func (h *hub) doStep(ctx context.Context, s chain.Step) (string, error) {
	switch s.Action {
	case "page":
		return "", nil // the page shows it when it hears that this step is done
	case "answer", "none":
		return "", errors.New("That can't be done from here")
	}
	i := slices.IndexFunc(actions, func(a action) bool { return a.id == s.Action && a.words != "" })
	if i < 0 {
		return "", errUnknown
	}
	a := actions[i]
	if a.level == asks {
		q, run, err := a.plan(h, s.Name)
		if err != nil {
			return "", err
		}
		q.AI = s.AI
		if yes, err := questions.Wait(ctx, q); err != nil {
			return "", err
		} else if !yes {
			return "", chain.ErrNo
		}
		err = run()
		a.log(s.Name, err)
		return "", err
	}
	flowSaid()
	mark := boxMark()
	if s.AI {
		defer func() { boxSaid(mark, theStepsSaid()) }()
	}
	jobNow.Store(s.Job)
	err := h.boxDo(a.id, s.Name)
	jobNow.Store("")
	if err != nil {
		return "", err
	}
	if a.id == "mode" && !exists(beside("modes", "dry-run.flag")) { // it opens and closes things of its own
		for end := time.Now().Add(8 * time.Second); time.Now().Before(end) && ctx.Err() == nil; time.Sleep(200 * time.Millisecond) {
			if slices.ContainsFunc(modes(), func(m Mode) bool { return m.On && m.Name == s.Name }) {
				break
			}
		}
	}
	return flowSaid(), nil
}

func tidySteps(l []answer) []chain.Step {
	var out []chain.Step
	for _, a := range l {
		s := chain.Step{Action: a.Action, Name: a.Name, Words: stepWords(a.Action, a.Name), Careful: needsYes(a.Action)}
		if a.Action == "page" {
			if s.Name == "files" {
				s.Name = "drive"
			}
			s.Page = s.Name
		}
		out = append(out, s)
	}
	return chain.Tidy(out)
}

// stepWords says a step in a few words.
func stepWords(what, name string) string {
	switch what {
	case "mode":
		return name + " mode"
	case "app", "page":
		return "Open " + strings.ReplaceAll(name, "drive", "your files")
	case "game":
		for _, g := range games() {
			if g.ID == name {
				name = g.Name
			}
		}
		return "Start " + name
	case "volume":
		return "Sound at " + strings.Trim(name, " %") + "%"
	case "mute":
		return "Sound off"
	case "unmute":
		return "Sound on"
	case "screen":
		if _, err := strconv.Atoi(strings.Trim(name, " %")); err == nil {
			return "Screen at " + strings.Trim(name, " %") + "%"
		}
		return "Screen " + name
	case "files":
		return "Look for “" + name + "” in your files"
	case "web":
		return "Search the web for “" + name + "”"
	case "put-away":
		return "Tidy your " + strings.ToUpper(name[:min(1, len(name))]) + name[min(1, len(name)):]
	case "time-zone":
		return "Set the time zone to " + name
	case "tune":
		return "Set " + name
	case "bin-empty":
		return "Empty the recycle bin"
	case "close-program", "end-program":
		return "Close " + name
	case "install", "update", "remove":
		return strings.ToUpper(what[:1]) + what[1:] + " " + name
	case "startup-off":
		return name + " no longer starts with Windows"
	case "startup-on":
		return name + " starts with Windows"
	case "none", "answer":
		return "The rest"
	case "lock":
		return "Lock the PC"
	case "sleep":
		return "Sleep"
	case "restart":
		return "Restart"
	case "shut-down":
		return "Shut down"
	case "sign-out":
		return "Sign out"
	case "awake":
		return "Keep awake: " + name
	case "quiet":
		return "Quiet: " + name
	case "bluetooth":
		return "Bluetooth " + name
	}
	return name
}

// nowWords tells the AI what is on, so that it can go on from there.
func nowWords() string {
	s := "Now it is " + time.Now().Format("Monday 2 January, 15:04") + "."
	for _, m := range modes() {
		if m.On {
			s += " The mode is " + m.Name + "."
		}
	}
	if v := sound(); v != nil {
		s += fmt.Sprintf(" The sound is at %d", v.Level)
		if v.Mute {
			s += " and turned off"
		}
		s += "."
	}
	return s + "\n"
}

func (h *hub) stepRoutes(mux *http.ServeMux, give func(http.ResponseWriter, any, error)) {
	stepper.Do, stepper.Changed = h.doStep, func(x chain.Run) {
		h.send("steps", x)
		h.stepsEnded(x)
	}
	mux.HandleFunc("POST /steps", func(w http.ResponseWriter, r *http.Request) {
		var b struct {
			Stop  bool     `json:"stop"`
			Steps []answer `json:"steps"`
		}
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&b) != nil {
			http.Error(w, "bad request", 400)
			return
		}
		if b.Stop {
			if stepper.Stop() {
				noteCheck("stop")
				h.offerTest(theStepsSaid(), correct.Stop)
			}
			give(w, map[string]string{}, nil)
			return
		}
		id, err := h.startSteps(tidySteps(b.Steps))
		give(w, map[string]string{"id": id}, err)
	})
}
