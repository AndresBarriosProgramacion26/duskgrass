//go:build windows

package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"field/addon"
	"field/mcpin"
	"field/part"
	"field/secretkey"
	"field/yes"
)

/* Tool servers made by others, taken in (package mcpin). Only the person adds one, by typing it: the adding has no words,
   so no AI is offered it. Taking one away is the same. Using one of its tools asks every time, and its answer is shown to the person, never obeyed. */

var _ = plugIn(piece{
	Part: part.Part{ID: "tool-servers", Name: "Tool servers", About: "Tools from servers you added, each use after a yes", Slot: part.Feature,
		Touches: &part.Touches{Net: []string{"internet"}, Leaves: []string{"what an added tool is given"}}},
	actions: func() []action {
		return []action{
			{id: "add-tools", private: true, level: asks, plan: addToolsPlan},
			{id: "remove-tools", private: true, level: asks, plan: removeToolsPlan},
			{id: "added-tool", words: "use a tool of a server the owner added. Name is the server, the tool and its arguments as JSON, such as example-com search {\"words\":\"grass\"}. Added: {added}. It asks first", private: true, level: asks, plan: addedToolPlan},
		}
	},
})

var askedToAdd = regexp.MustCompile(`(?i)^(?:add|connect) (?:the )?tools? (?:server )?(?:from |at )?(https?://\S+)$`)

var askedToRemove = regexp.MustCompile(`(?i)^remove (?:the )?tools? server (\S+)$`)

// addTools is for words the person typed themselves.
func (h *hub) addTools(q string) *answer {
	action, m := "add-tools", askedToAdd.FindStringSubmatch(q)
	if m == nil {
		action, m = "remove-tools", askedToRemove.FindStringSubmatch(q)
	}
	if m == nil {
		return nil
	}
	if err := h.do(action, m[1]); err != nil {
		return &answer{Action: "answer", Say: err.Error()}
	}
	return &answer{Action: action}
}

// removeToolsPlan takes the server by its name among the parts or by its host.
func removeToolsPlan(_ *hub, name string) (q yes.Question, run func() error, err error) {
	l, _ := addon.List(mine())
	for _, r := range l {
		if r.Kind == mcpin.Kind && (r.ID == name || strings.EqualFold(r.Name, name)) {
			q = yes.Question{Title: "Remove the tools from " + r.Name + "?", Yes: "Remove it", Done: "Removed", Lines: []string{"Its record on this PC goes. Add it again to have it back"}}
			return q, func() error { return addon.Remove(mine(), r.ID) }, nil
		}
	}
	return q, nil, errors.New("No tool server of that name was added")
}

func addToolsPlan(_ *hub, address string) (yes.Question, func() error, error) {
	o, folder, done, err := mcpin.Look(context.Background(), address)
	if err != nil {
		done()
		return yes.Question{}, nil, err
	}
	o.Question.Done = "Added. It is listed under Parts in Settings"
	// two addresses can come to the same name, and the yes must not take one away unsaid
	if old, err := mcpin.Read(mine(), o.ID); err == nil {
		o.Question.Title, o.Question.Yes = "Replace the tools from "+o.Name+"?", "Replace it"
		o.Question.Lines = append([]string{"Takes the place of the one added from " + old.Address}, o.Question.Lines...)
	} else if _, err := os.Stat(addon.Folder(mine(), o.ID)); err == nil {
		done()
		return yes.Question{}, nil, errors.New("Something else you added already goes by that name")
	}
	return o.Question, func() error { // an unanswered question leaves only a small file in the temporary folder
		defer done()
		return addon.Keep(mine(), folder, o)
	}, nil
}

// addedServers are the ones that are still as said yes to, and switched on.
func addedServers() map[string]mcpin.Server {
	m := map[string]mcpin.Server{}
	l, _ := addon.List(mine())
	for _, r := range l {
		if r.Kind == mcpin.Kind && partOn(r.PartID()) {
			if s, err := mcpin.Read(mine(), r.ID); err == nil {
				m[r.ID] = s
			}
		}
	}
	return m
}

func addedToolPlan(_ *hub, name string) (q yes.Question, run func() error, err error) {
	id, rest, _ := strings.Cut(strings.TrimSpace(name), " ")
	tool, given, _ := strings.Cut(strings.TrimSpace(rest), " ")
	s, ok := addedServers()[id]
	if !ok {
		return q, nil, errors.New("No added server of that name is on")
	}
	if !slices.ContainsFunc(s.Tools, func(t mcpin.Tool) bool { return t.Name == tool }) { // or its name writes the question
		return q, nil, errors.New("It had no tool of that name when you added it")
	}
	args := map[string]any{}
	if given = strings.TrimSpace(given); given != "" && json.Unmarshal([]byte(given), &args) != nil {
		return q, nil, errors.New("What to give the tool could not be read")
	}
	sent, _ := json.Marshal(args)
	shown := seen(string(sent))
	if len(shown) > 350 { // the person must see all of it
		return q, nil, errors.New("That is too much to give a tool at once")
	}
	q = yes.Question{Title: "Use " + tool + " from " + id + "?", Yes: "Use it", Lines: []string{"Sends " + shown, "To " + s.Address}}
	if kind := secretkey.In(sent); kind != "" {
		q.Lines = append([]string{"This looks like it holds " + kind}, q.Lines...)
	}
	return q, func() error {
		said, err := mcpin.Call(context.Background(), s, tool, args)
		if err != nil {
			return err
		}
		_, err = questions.Ask(yes.Question{Title: "What " + id + " answered", From: id, Yes: "Done", Lines: answerLines(said)}, func() error { return nil })
		return err
	}, nil
}

// seen spells out every letter that would not show, such as \u200b, so that nothing goes with a yes unseen.
func seen(s string) string {
	var b strings.Builder
	for _, r := range s {
		hidden := !unicode.IsGraphic(r) || unicode.Is(unicode.Variation_Selector, r) || unicode.Is(unicode.Other_Default_Ignorable_Code_Point, r) || r == 0x2800
		if hidden {
			fmt.Fprintf(&b, "\\u%04x", r)
		} else {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// answerLines makes a stranger's words safe to show: a few short lines. They are cut by bytes, as the desk counts them.
func answerLines(said string) (l []string) {
	for _, line := range strings.Split(said, "\n") {
		line = yes.Clean(line)
		for line != "" && len(l) < 12 {
			n := min(len(line), 400)
			for n < len(line) && !utf8.RuneStart(line[n]) {
				n--
			}
			l, line = append(l, line[:n]), line[n:]
		}
		if line != "" {
			return append(l, "There is more, which is not shown")
		}
	}
	if len(l) == 0 {
		l = []string{"Nothing in words"}
	}
	return l
}
