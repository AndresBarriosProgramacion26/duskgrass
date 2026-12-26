// Package budget holds each AI to the limit that ai.json sets for it. The limits are the person's, or are written there by
// whatever looks after their AI budget. What was used is read from what the AI's own program says after a run, and kept in
// ai-use.json; tokens are also written to ai-use.log, and limit nothing. What can't be read is unknown, never nothing.
package budget

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"
	_ "time/tzdata" // Windows has no list of time zones of its own for Go

	"field/journal"
)

// Limit is for one provider, or for all that are paid by use together.
type Limit struct {
	Unit  string  `json:"unit"`  // "usd", "plan_percent" or "none"
	Limit float64 `json:"limit"` // dollars in a calendar month, or percent of a plan's own window
}

// Settings is "budgets" in ai.json.
type Settings struct {
	Timezone  string           `json:"timezone"`
	Total     Limit            `json:"total"` // over all that are paid by use
	Providers map[string]Limit `json:"providers"`
	WarnAt    float64          `json:"warn_at_percent"`
}

type window struct {
	Used   float64 `json:"used"` // of 1
	Known  bool    `json:"known"`
	Full   bool    `json:"full"` // the provider itself refuses
	Resets int64   `json:"resets"`
}

type used struct {
	Plan    map[string]map[string]window  `json:"plan,omitempty"`    // provider, then window
	Spent   map[string]map[string]float64 `json:"spent,omitempty"`   // month, then provider
	Unknown map[string]map[string]bool    `json:"unknown,omitempty"` // month, then provider: a run did not say what it cost
}

// Book is where the settings and the use are.
type Book struct{ Dir string }

var lock sync.Mutex

// State is how one provider stands.
type State struct {
	Limited bool
	Known   bool
	Percent float64 // of its limit, when known
	Full    bool    // start nothing new on it
	Ask     bool    // ask before each one: it is paid by use and what was used can't be read
	Why     string  // what to tell the person
	Period  string  // which month or plan window this is
}

var errRead = errors.New("The AI budgets can't be read")

func (b Book) settings() (s Settings, there bool, err error) {
	var f struct {
		Budgets *Settings `json:"budgets"`
	}
	data, err := os.ReadFile(filepath.Join(b.Dir, "ai.json"))
	if errors.Is(err, fs.ErrNotExist) {
		return s, false, nil
	}
	if err != nil || json.Unmarshal(data, &f) != nil {
		return s, false, errRead
	}
	if f.Budgets == nil {
		return s, false, nil
	}
	for _, l := range append(slices.Collect(maps.Values(f.Budgets.Providers)), f.Budgets.Total) {
		if l.Unit != "" && l.Unit != "usd" && l.Unit != "plan_percent" && l.Unit != "none" || l.Limit < 0 {
			return s, false, errRead
		}
	}
	return *f.Budgets, true, nil
}

func (b Book) read() (u used, err error) {
	data, err := os.ReadFile(filepath.Join(b.Dir, "ai-use.json"))
	if errors.Is(err, fs.ErrNotExist) {
		return u, nil
	}
	if err != nil || json.Unmarshal(data, &u) != nil {
		return used{}, errRead
	}
	return u, nil
}

func month(s Settings, now time.Time) string {
	if z, err := time.LoadLocation(s.Timezone); err == nil && s.Timezone != "" {
		now = now.In(z)
	}
	return now.Format("2006-01")
}

// Check says how the provider stands now. Without budgets in ai.json nothing is limited.
func (b Book) Check(name string, now time.Time) (State, error) {
	s, there, err := b.settings()
	if err != nil || !there {
		return State{}, err
	}
	l, ok := s.Providers[name]
	if !ok || l.Unit == "none" || l.Unit == "" {
		return State{}, nil
	}
	lock.Lock()
	u, readErr := b.read()
	lock.Unlock()
	st := State{Limited: true}
	if l.Unit == "plan_percent" {
		for _, k := range slices.Sorted(maps.Keys(u.Plan[name])) {
			w := u.Plan[name][k]
			if w.Resets <= now.Unix() {
				continue // that window is over
			}
			until := time.Unix(w.Resets, 0)
			if z, err := time.LoadLocation(s.Timezone); err == nil && s.Timezone != "" {
				until = until.In(z)
			}
			if w.Full {
				st.Known, st.Full, st.Percent, st.Why = true, true, 100, name+"'s plan is used up until "+until.Format("Monday 15:04")
				st.Period = fmt.Sprint(k, " ", w.Resets)
				return st, nil
			}
			if w.Known && (!st.Known || w.Used*10000/max(l.Limit, 1) > st.Percent) {
				st.Known, st.Percent, st.Period = true, w.Used*10000/max(l.Limit, 1), fmt.Sprint(k, " ", w.Resets)
				st.Why = fmt.Sprintf("%.0f%% of %s's plan is used, until %s. The limit set is %.0f%%", w.Used*100, name, until.Format("Monday 15:04"), l.Limit)
			}
		}
		st.Full = st.Known && st.Percent >= 100 // unknown carries on, under the provider's own limit
		return st, nil
	}
	m := month(s, now)
	total, unknown := 0.0, readErr != nil || u.Unknown[m][name]
	for p, v := range u.Spent[m] {
		if s.Providers[p].Unit == "usd" {
			total += v
		}
	}
	share := func(spent, limit float64) float64 {
		if limit <= 0 {
			return 100
		}
		return spent * 100 / limit
	}
	st.Known, st.Period = !unknown, m
	st.Percent, st.Why = share(u.Spent[m][name], l.Limit), fmt.Sprintf("$%.2f of $%.2f used on %s this month", u.Spent[m][name], l.Limit, name)
	if s.Total.Unit == "usd" {
		if p := share(total, s.Total.Limit); p > st.Percent {
			st.Percent, st.Why = p, fmt.Sprintf("$%.2f of $%.2f used on paid AIs this month", total, s.Total.Limit)
		}
	}
	st.Full = st.Percent >= 100
	st.Ask = unknown && !st.Full
	if unknown && !st.Full {
		st.Why = "What " + name + " has cost this month is unknown"
	}
	return st, nil
}

// Warnings are the providers at or over the share to warn at, each with what to say.
func (b Book) Warnings(now time.Time) map[string]State {
	s, there, err := b.settings()
	out := map[string]State{}
	if err != nil || !there {
		return out
	}
	at := s.WarnAt
	if at <= 0 {
		at = 80
	}
	for name := range s.Providers {
		if st, err := b.Check(name, now); err == nil && st.Limited && (st.Known || st.Full) && st.Percent >= at {
			out[name] = st
		}
	}
	return out
}

// Heard takes in one line of what an AI's program said while it worked for the provider: how full a plan is, or what a run
// cost and how many tokens it took.
func (b Book) Heard(name string, line []byte, now time.Time) {
	var m struct {
		Type string   `json:"type"`
		Cost *float64 `json:"total_cost_usd"`
		In   struct {
			In    int `json:"input_tokens"`
			Out   int `json:"output_tokens"`
			Read  int `json:"cache_read_input_tokens"`
			Wrote int `json:"cache_creation_input_tokens"`
		} `json:"usage"`
		Part struct {
			Tokens struct {
				In  int `json:"input"`
				Out int `json:"output"`
			} `json:"tokens"`
		} `json:"part"`
		Info struct {
			Status  string   `json:"status"`
			Kind    string   `json:"rateLimitType"`
			Used    *float64 `json:"utilization"`
			Resets  int64    `json:"resetsAt"`
			Windows map[string]struct {
				Status string   `json:"status"`
				Used   *float64 `json:"utilization"`
				Resets int64    `json:"resetsAt"`
			} `json:"unifiedWindows"`
		} `json:"rate_limit_info"`
	}
	if json.Unmarshal(line, &m) != nil {
		return
	}
	switch m.Type {
	case "rate_limit_event":
		b.change(func(u *used, _ Settings) {
			set := func(k, status string, share *float64, resets int64) {
				if k == "" || resets == 0 {
					return
				}
				w := window{Resets: resets, Full: status == "rejected"}
				if share != nil {
					w.Used, w.Known = *share, true
				}
				if u.Plan == nil {
					u.Plan = map[string]map[string]window{}
				}
				if u.Plan[name] == nil {
					u.Plan[name] = map[string]window{}
				}
				if old := u.Plan[name][k]; !w.Known && !w.Full && old.Resets == resets {
					return // no news about how full it is
				}
				u.Plan[name][k] = w
			}
			for k, w := range m.Info.Windows {
				set(k, w.Status, w.Used, w.Resets)
			}
			if _, ok := m.Info.Windows[m.Info.Kind]; !ok {
				set(m.Info.Kind, m.Info.Status, m.Info.Used, m.Info.Resets)
			}
		})
	case "result":
		b.tokens(name, m.In.In+m.In.Read+m.In.Wrote, m.In.Out, now)
		if m.Cost == nil {
			b.Unsaid(name, now)
			return
		}
		b.change(func(u *used, s Settings) {
			k := month(s, now)
			if u.Spent == nil {
				u.Spent = map[string]map[string]float64{}
			}
			if u.Spent[k] == nil {
				u.Spent[k] = map[string]float64{}
			}
			u.Spent[k][name] += *m.Cost
		})
	case "step_finish":
		b.tokens(name, m.Part.Tokens.In, m.Part.Tokens.Out, now)
	}
}

// Unsaid notes that a run ended without saying what it cost, such as one that was stopped.
func (b Book) Unsaid(name string, now time.Time) {
	b.change(func(u *used, s Settings) {
		k := month(s, now)
		if u.Unknown == nil {
			u.Unknown = map[string]map[string]bool{}
		}
		if u.Unknown[k] == nil {
			u.Unknown[k] = map[string]bool{}
		}
		u.Unknown[k][name] = true
	})
}

// change writes the use anew. A damaged file is left as it is, so that it stays unknown and is not taken for nothing.
func (b Book) change(do func(*used, Settings)) {
	s, _, _ := b.settings()
	lock.Lock()
	defer lock.Unlock()
	u, err := b.read()
	if err != nil {
		return
	}
	do(&u, s)
	data, err := json.Marshal(u)
	if err != nil || os.MkdirAll(b.Dir, 0o700) != nil {
		return
	}
	path := filepath.Join(b.Dir, "ai-use.json")
	if os.WriteFile(path+".new", data, 0o600) == nil {
		os.Rename(path+".new", path)
	}
}

func (b Book) tokens(name string, in, out int, now time.Time) {
	if in == 0 && out == 0 {
		return
	}
	lock.Lock()
	defer lock.Unlock()
	path := filepath.Join(b.Dir, "ai-use.log")
	if i, err := os.Stat(path); err == nil && i.Size() > 1<<20 {
		os.Rename(path, path+".old")
	}
	if f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_RDWR, 0o600); err == nil {
		journal.Append(f, fmt.Appendf(nil, `{"at":%q,"provider":%q,"in":%d,"out":%d}`, now.Format(time.RFC3339), name, in, out))
		f.Close()
	}
}
