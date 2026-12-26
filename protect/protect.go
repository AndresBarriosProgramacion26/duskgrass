// Package protect turns on more of the protection Windows already has and leaves off. Microsoft Defender stays the
// scanner: no open-source one stands in for it here. It only ever adds protection, keeps how each setting was, and puts
// back only what it changed itself.
package protect

import (
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"
)

// Item is one protection. rule is the number of an attack surface rule, and setting the name of any other setting.
type Item struct {
	ID, Title, Why, Lose string
	setting, rule        string
}

// List is what can be turned on, in the order it is shown.
var List = []Item{
	{ID: "unwanted", Title: "Block unwanted programs", Why: "Stops adware and bundled installers", Lose: "A free program that brings extras along may be held back", setting: "PUAProtection"},
	{ID: "network", Title: "Block known bad sites in every program", Why: "Not only in Microsoft's browser", Lose: "A wrongly listed site is blocked too. Windows Home may not act on this one", setting: "EnableNetworkProtection"},
	{ID: "passwords", Title: "Guard the Windows password store", Why: "Stops programs reading sign-ins out of memory", Lose: "A rare tool that reads other programs' memory stops working", rule: "9e6c4e1f-7d60-472f-ba1a-a39ef669e4b2"},
	{ID: "drivers", Title: "Block drivers known to be open to attack", Why: "Malware brings these to switch protection off", Lose: "An old hardware or tuning tool with such a driver may not install", rule: "56a863a9-875e-4185-98a7-b882c64b5ce5"},
	{ID: "hiding", Title: "Stop programs hiding themselves in Windows' own scheduler of events", Why: "A common way to come back after a restart", Lose: "Some company management tools use it", rule: "e6db77e5-3df2-4cf1-b95a-636979351e5b"},
}

const (
	on     = 1
	warn   = 6
	unset  = -1 // a rule that was never set
	Script = `$p = Get-MpPreference; $s = Get-MpComputerStatus; [pscustomobject]@{mode = [string]$s.AMRunningMode; PUAProtection = [int]$p.PUAProtection; EnableNetworkProtection = [int]$p.EnableNetworkProtection; ids = @($p.AttackSurfaceReductionRules_Ids); actions = @($p.AttackSurfaceReductionRules_Actions | ForEach-Object { [int]$_ })} | ConvertTo-Json -Compress`
)

// State is what Windows said when Script ran.
type State struct {
	Mode                    string   `json:"mode"`
	PUAProtection           int      `json:"PUAProtection"`
	EnableNetworkProtection int      `json:"EnableNetworkProtection"`
	IDs                     []string `json:"ids"`
	Actions                 []int    `json:"actions"`
}

var ErrOther = errors.New("Microsoft Defender is not the virus protection in charge on this PC, so these are left to the one that is")

// Read reads what Script wrote.
func Read(out string) (s State, err error) {
	if json.Unmarshal([]byte(strings.TrimSpace(out)), &s) != nil || s.Mode == "" {
		return s, errors.New("Windows did not say how its protection is set")
	}
	if s.Mode != "Normal" {
		return s, ErrOther
	}
	return s, nil
}

// Value is how i is set now.
func (s State) Value(i Item) int {
	switch {
	case i.setting == "PUAProtection":
		return s.PUAProtection
	case i.setting == "EnableNetworkProtection":
		return s.EnableNetworkProtection
	}
	n := slices.IndexFunc(s.IDs, func(id string) bool { return strings.EqualFold(id, i.rule) })
	if n < 0 || n >= len(s.Actions) {
		return unset
	}
	return s.Actions[n]
}

// On says whether i protects now. A rule that warns first counts.
func (s State) On(i Item) bool { v := s.Value(i); return v == on || i.rule != "" && v == warn }

// Missing is what is not on yet.
func (s State) Missing() (l []Item) {
	for _, i := range List {
		if !s.On(i) {
			l = append(l, i)
		}
	}
	return l
}

func (i Item) set(v int) string {
	switch {
	case i.setting != "":
		return "Set-MpPreference -" + i.setting + " " + strconv.Itoa(v)
	case v == unset:
		return "Remove-MpPreference -AttackSurfaceReductionRules_Ids " + i.rule + " -AttackSurfaceReductionRules_Actions 1"
	}
	// Add leaves the other rules as they are; Set would throw them away
	return "Add-MpPreference -AttackSurfaceReductionRules_Ids " + i.rule + " -AttackSurfaceReductionRules_Actions " + strconv.Itoa(v)
}

// TurnOn gives the script that turns l on, and how each was. One failing does not stop the rest.
func (s State) TurnOn(l []Item) (script string, was map[string]int) {
	was = map[string]int{}
	var b []string
	for _, i := range l {
		was[i.ID] = s.Value(i)
		b = append(b, i.set(on))
	}
	return strings.Join(b, "; "), was
}

// PutBack gives the script that undoes what was noted in was. What has been changed since is left as it is now.
func (s State) PutBack(was map[string]int) (script string, l []Item) {
	var b []string
	for _, i := range List {
		v, ours := was[i.ID]
		if !ours || s.Value(i) != on || !slices.Contains([]int{unset, 0, 1, 2, 5, 6}, v) {
			continue
		}
		l = append(l, i)
		b = append(b, i.set(v))
	}
	return strings.Join(b, "; "), l
}
