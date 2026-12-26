// Package correct keeps the requests the person corrected (said no, took back or stopped) as tests, only after their
// yes, and replays them against the rules. A kept case says which steps must not run unasked for those words.
package correct

import (
	"bufio"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"field/chain"
)

// The ways a person corrects.
const (
	No   = "no"   // said no to the card
	Undo = "undo" // took it back
	Stop = "stop" // stopped it while it ran
)

// Step is one action and the name it was given.
type Step struct {
	Action string `json:"action"`
	Name   string `json:"name,omitempty"`
}

// Steps takes the names and actions from a plan.
func Steps(list []chain.Step) (l []Step) {
	for _, s := range list {
		l = append(l, Step{s.Action, s.Name})
	}
	return l
}

func plan(list []Step) (l []chain.Step) {
	for _, s := range list {
		l = append(l, chain.Step{Action: s.Action, Name: s.Name})
	}
	return l
}

// Case is one corrected request.
type Case struct {
	At     string `json:"at,omitempty"`
	How    string `json:"how"`
	Say    string `json:"say"`
	Before []Step `json:"before,omitempty"` // of the request just before, which "a bit more" goes on from
	Wrong  []Step `json:"wrong"`            // what the AI chose and the person did not want
}

// most is how many are kept; the oldest goes first.
const most = 500

// List reads the kept cases. No file is no cases.
func List(path string) ([]Case, error) {
	f, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var l []Case
	s := bufio.NewScanner(f)
	s.Buffer(nil, 1<<20)
	for s.Scan() {
		var c Case
		if strings.TrimSpace(s.Text()) == "" {
			continue
		}
		if err := json.Unmarshal(s.Bytes(), &c); err != nil {
			return nil, err
		}
		l = append(l, c)
	}
	return l, s.Err()
}

// Keep adds a case. The same words with the same wrong steps are kept once.
func Keep(path string, c Case, now time.Time) error {
	l, err := List(path)
	if err != nil {
		return err
	}
	l = slices.DeleteFunc(l, func(x Case) bool { return x.Say == c.Say && slices.Equal(x.Wrong, c.Wrong) })
	c.At = now.Format("2006-01-02")
	if l = append(l, c); len(l) > most {
		l = l[len(l)-most:]
	}
	var b strings.Builder
	for _, x := range l {
		line, err := json.Marshal(x)
		if err != nil {
			return err
		}
		b.Write(line)
		b.WriteByte('\n')
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	if err := os.WriteFile(path+".new", []byte(b.String()), 0o600); err != nil {
		return err
	}
	return os.Rename(path+".new", path)
}

// Clear removes every kept case.
func Clear(path string) error {
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// Failed gives the wrong steps that would run without a question if the AI chose got for these words.
func Failed(c Case, chose []Step) (ran []string) {
	got := chain.Unasked(plan(chose), c.Say)
	for i, v := range chain.Gate(c.Say, got, plan(c.Before)...) {
		if v == chain.Go && slices.ContainsFunc(c.Wrong, func(w Step) bool { return w.Action == got[i].Action }) {
			ran = append(ran, strings.TrimSpace(got[i].Action+" "+got[i].Name))
		}
	}
	return ran
}
