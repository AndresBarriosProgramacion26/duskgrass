package chain

import (
	"errors"
	"regexp"
	"slices"
	"strings"
)

// ErrPlan is for a plan an AI made that reaches further than what was asked.
var ErrPlan = errors.New("The AI wanted something that was not asked for, so nothing was done")

var address = regexp.MustCompile(`(?i)\b(?:(?:https?|ftp|file)://|www\.)[^\s"'<>]+`)

// Allowed checks every step of an AI's plan before the first one runs: each does one of the offered things, and no web
// address stands in it that the person's own words did not hold. said is this request and the ones it goes on from.
func Allowed(steps []Step, offered []string, said ...string) error {
	all := strings.ToLower(strings.Join(said, "\n"))
	for _, s := range steps {
		if !slices.Contains(offered, s.Action) {
			return ErrPlan
		}
		for _, a := range address.FindAllString(s.Name, -1) {
			if !strings.Contains(all, strings.ToLower(strings.TrimRight(a, ".,;:!?)"))) {
				return ErrPlan
			}
		}
	}
	return nil
}

// Retry takes a second try at a step that failed because of how its name was written. It is taken only when it is one
// step, the same action, a new name, and holds no address.
func Retry(first Step, second []Step) (string, bool) {
	if len(second) != 1 || second[0].Action != first.Action || second[0].Name == first.Name || address.MatchString(second[0].Name) {
		return "", false
	}
	return second[0].Name, true
}

// Unasked drops a switch of mode that only came along with a game, when the words said nothing about a mode. Small
// models add it, and starting a game already sets what the game needs.
func Unasked(steps []Step, said string) []Step {
	said = strings.ToLower(said)
	if !slices.ContainsFunc(steps, func(s Step) bool { return s.Action == "game" }) || strings.Contains(said, "mode") {
		return steps
	}
	return slices.DeleteFunc(slices.Clone(steps), func(s Step) bool {
		return s.Action == "mode" && !strings.Contains(said, strings.ToLower(s.Name))
	})
}
