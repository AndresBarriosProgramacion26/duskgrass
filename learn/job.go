package learn

import (
	"errors"
	"regexp"
	"slices"
	"strings"
	"time"
)

/* Saved jobs: what was just worked out, by an AI or not, kept under a name the person chose. Saying the name does the
   same steps again with no AI. Unlike learned words, a job is made only when the person asks for it, works from the
   first time, is never forgotten by itself, and may hold steps that ask first: those ask on every run. */

// Job is a name of the person's own and the steps it does, in their order.
type Job struct {
	Name  string    `json:"name"`
	Steps []Key     `json:"steps"`
	Last  time.Time `json:"last"`
}

const mostJobs = 50

// repeats are the actions that mean the same every time. What installs, removes, downloads, searches, writes a note or
// makes a file is about one thing on one day, and is left out.
var repeats = map[string]bool{"mode": true, "app": true, "game": true, "server": true, "folder": true, "page": true,
	"mute": true, "unmute": true, "volume": true, "screen": true, "awake": true, "quiet": true, "bluetooth": true,
	"session": true, "close-program": true, "lock": true, "sleep": true, "restart": true, "shut-down": true,
	"sign-out": true, "bin-empty": true}

var naming = regexp.MustCompile(`(?i)^\s*(?:please\s+)?(?:call that job|save those steps as)\s+(.+?)[\s.!?]*$`)

// Naming says whether the words give a name to what was just done, and which name.
func Naming(said string) (string, bool) {
	m := naming.FindStringSubmatch(said)
	if m == nil {
		return "", false
	}
	return strings.Trim(m[1], `"'“”‘’ `), true
}

// SaveJob keeps the steps under the name, in place of an older job of that name.
func SaveJob(path, name string, steps []Key, now time.Time) (replaced bool, err error) {
	n := words(name)
	switch {
	case n == "":
		return false, errors.New("Give it a short name, eight words at most")
	case len(steps) == 0 || len(steps) > 5:
		return false, errors.New("There is nothing to save")
	}
	for _, k := range steps {
		level := k.Action == "volume" || k.Action == "screen"
		if !repeats[k.Action] || level && strings.Trim(k.Name, "0123456789 %") != "" {
			return false, errors.New("That can't be saved, because it would not mean the same next time")
		}
	}
	full := false
	err = change(path, now, func(b *Book) bool {
		j := Job{Name: n, Steps: slices.Clone(steps), Last: now}
		if i := b.job(n); i >= 0 {
			b.Jobs[i], replaced = j, true
		} else if len(b.Jobs) >= mostJobs {
			full = true
			return false
		} else {
			b.Jobs = append(b.Jobs, j)
		}
		return true
	})
	if err == nil && full {
		err = errors.New("There are 50 saved jobs. Forget one first")
	}
	return replaced, err
}

func (b *Book) job(name string) int {
	return slices.IndexFunc(b.Jobs, func(j Job) bool { return j.Name == name })
}

// FindJob gives the job whose name is exactly what was said.
func FindJob(path, said string, now time.Time) (name string, steps []Key, ok bool) {
	b, err := Open(path, now)
	if err != nil {
		return "", nil, false
	}
	i := b.job(words(said))
	if i < 0 {
		return "", nil, false
	}
	j := b.Jobs[i]
	for _, k := range j.Steps { // checked here too, so that a book written by anything else can't name more than SaveJob keeps
		if !repeats[k.Action] {
			return "", nil, false
		}
	}
	return j.Name, j.Steps, len(j.Steps) > 0 && len(j.Steps) <= 5
}

// Ran counts a job that ran without the AI.
func Ran(path, name string, now time.Time) error {
	return change(path, now, func(b *Book) bool {
		i := b.job(name)
		if i < 0 {
			return false
		}
		b.Jobs[i].Last = now
		b.Saved++
		return true
	})
}

// ForgetJob takes a saved job away.
func ForgetJob(path, name string, now time.Time) error {
	return change(path, now, func(b *Book) bool {
		b.Jobs = slices.DeleteFunc(b.Jobs, func(j Job) bool { return j.Name == words(name) })
		return true
	})
}
