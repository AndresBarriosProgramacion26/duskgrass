// Package study keeps how far a person has got with what they are learning, so that any AI that plugs in can teach them and
// the next one can carry on. The AI asks the questions; the rules for moving up and for when to ask again are here. The
// method follows Jane Street's socratic-tutor (MIT, see method.md), and the dates come from FSRS (go-fsrs, MIT).
package study

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"field/yes"

	fsrs "github.com/open-spaced-repetition/go-fsrs/v4"
)

// Skill is one part of a topic, at a level from 0 (never met it) to 5 (can teach it).
type Skill struct {
	Name   string    `json:"name"`
	Level  int       `json:"level"`
	Right  int       `json:"right,omitempty"`  // right answers since the level last changed
	Alone  int       `json:"alone,omitempty"`  // of those, without help
	Misses int       `json:"misses,omitempty"` // wrong in a row
	Days   []string  `json:"days,omitempty"`   // the last two days with a right answer without help
	Asked  string    `json:"asked,omitempty"`  // the day the next date was last set
	Card   fsrs.Card `json:"card"`
}

// Topic is what is being learned, in up to ten parts.
type Topic struct {
	Name   string   `json:"name"`
	Skills []*Skill `json:"skills"`
}

// Part names one skill when a topic is planned. Level is where the first questions placed the person, at most 3.
type Part struct {
	Name  string
	Level int
}

// The results an answer can have.
const (
	Right  = "right"  // right without help
	Helped = "helped" // right after a hint, an example or being told
	Edge   = "edge"   // handled an unusual or trick case and explained why
	Wrong  = "wrong"
	Told   = "told" // they asked to be told
)

const (
	topics = 100
	parts  = 10
	long   = 120 // letters in a name
	misses = 3   // wrong answers in a row before the answer is given
)

var (
	errName    = errors.New("Nothing was saved. Call study-plan again with one line like this: Fractions | adding; comparing=2")
	errMany    = errors.New("100 topics are kept already; clear study progress in Settings to start again")
	errUnknown = errors.New("That topic or skill is not there; plan it first")
	errResult  = errors.New("Write one line like this: topic | skill | wrong (or right, helped, edge, told)")
)

var mu sync.Mutex

func name(s string) string {
	s = strings.Join(strings.Fields(yes.Clean(s)), " ")
	if len([]rune(s)) > long {
		return ""
	}
	return s
}

func load(path string) ([]*Topic, error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	var l []*Topic
	if err == nil {
		err = json.Unmarshal(b, &l)
	}
	if err != nil {
		return nil, errors.New("The study progress can't be read, so nothing was changed")
	}
	return l, nil
}

func save(path string, l []*Topic) error {
	b, err := json.Marshal(l)
	if err != nil {
		return err
	}
	if err = os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	if err = os.WriteFile(path+".new", b, 0o600); err != nil {
		return err
	}
	return os.Rename(path+".new", path)
}

func find(l []*Topic, topic string) *Topic {
	for _, t := range l {
		if strings.EqualFold(t.Name, name(topic)) {
			return t
		}
	}
	return nil
}

func (t *Topic) skill(s string) *Skill {
	for _, k := range t.Skills {
		if strings.EqualFold(k.Name, name(s)) {
			return k
		}
	}
	return nil
}

// Planned gives the topic as it would be with these parts, without writing anything. A skill that has had an answer keeps
// its level.
func Planned(path, topic string, wanted []Part) (Topic, error) {
	mu.Lock()
	defer mu.Unlock()
	_, t, err := planned(path, topic, wanted)
	if err != nil {
		return Topic{}, err
	}
	return *t, nil
}

func planned(path, topic string, wanted []Part) ([]*Topic, *Topic, error) {
	l, err := load(path)
	if err != nil {
		return nil, nil, err
	}
	t := find(l, topic)
	if t == nil {
		if len(l) >= topics {
			return nil, nil, errMany
		}
		t = &Topic{Name: name(topic)}
		l = append(l, t)
	}
	for _, p := range wanted {
		n := name(p.Name)
		if n == "" {
			return nil, nil, errName
		}
		level := min(max(p.Level, 0), 3)
		if k := t.skill(n); k == nil {
			t.Skills = append(t.Skills, &Skill{Name: n, Level: level})
		} else if k.Card.Reps == 0 && level > 0 { // placed by the first questions, before any answer was noted
			k.Level = level
		}
	}
	if t.Name == "" || len(t.Skills) == 0 || len(t.Skills) > parts {
		return nil, nil, errName
	}
	return l, t, nil
}

// Plan writes the topic down.
func Plan(path, topic string, wanted []Part) (Topic, error) {
	mu.Lock()
	defer mu.Unlock()
	l, t, err := planned(path, topic, wanted)
	if err != nil {
		return Topic{}, err
	}
	return *t, save(path, l)
}

var schedule = func() *fsrs.FSRS {
	p := fsrs.DefaultParam()
	p.EnableShortTerm = false // whole days: the point is to come back another time
	return fsrs.NewFSRS(p)
}()

// Record takes down one answer and says what to do next.
func Record(path, topic, skill, result string, now time.Time) (string, error) {
	mu.Lock()
	defer mu.Unlock()
	l, err := load(path)
	if err != nil {
		return "", err
	}
	t := find(l, topic)
	if t == nil || t.skill(skill) == nil {
		return "", errUnknown
	}
	k := t.skill(skill)
	grade := map[string]fsrs.Rating{Right: fsrs.Good, Helped: fsrs.Hard, Edge: fsrs.Easy, Wrong: fsrs.Again, Told: fsrs.Again}[result]
	if grade == 0 {
		return "", errResult
	}
	today := now.Format(time.DateOnly)
	review := k.Card.Reps > 0 && k.Asked != today && !now.Before(k.Card.Due)
	// The next date follows the first answer of a day. A later one the same day shows little about memory.
	if k.Asked != today {
		if k.Card.Reps == 0 {
			k.Card = fsrs.NewCard(now)
		}
		next, err := schedule.Next(k.Card, now, grade)
		if err != nil {
			return "", err
		}
		k.Card, k.Asked = next.Card, today
	}
	var say string
	switch result {
	case Wrong:
		k.Right, k.Alone = 0, 0
		k.Misses++
		if review && k.Level > 0 {
			k.Level--
		}
		if k.Misses >= misses {
			k.Misses = 0
			say = "That is three misses. Give the answer, explain it shortly, then ask the same idea another way."
		} else if k.Level < 2 {
			say = "Show a worked example of a similar problem, then ask again. Do not solve this one for them."
		} else {
			say = "Do not give the answer. Ask a narrower question that shows where their reasoning breaks."
		}
	case Told:
		k.Right, k.Alone, k.Misses = 0, 0, 0
		say = "Give the answer and explain it shortly. Ask the same idea another way later."
	default:
		k.Misses = 0
		k.Right++
		if result != Helped {
			k.Alone++
			if !slices.Contains(k.Days, today) {
				k.Days = append(k.Days, today)
				k.Days = k.Days[max(0, len(k.Days)-2):]
			}
		}
		if k.Right >= 2 && k.Alone >= 1 && k.may(result) {
			k.Level++
			k.Right, k.Alone = 0, 0
		}
		say = teach(k.Level)
	}
	return fmt.Sprintf("%s is at level %d of 5. %s", k.Name, k.Level, say), save(path, l)
}

// may says whether the next level is open. 4 and up need right answers on two different days, and 5 an edge case.
func (k *Skill) may(result string) bool {
	switch {
	case k.Level < 3:
		return true
	case k.Level == 3:
		return len(k.Days) >= 2
	case k.Level == 4:
		return result == Edge
	}
	return false
}

func teach(level int) string {
	switch {
	case level < 2:
		return "New to them: show a worked example of a similar problem, then have them do the next one."
	case level < 4:
		return "Ask first, one question, and wait."
	}
	return "They can do this alone: try an edge case or a trick claim, or move to another skill."
}

// Lines is the topic as it is shown: one line for each skill.
func (t Topic) Lines(now time.Time) []string {
	l := []string{t.Name}
	for _, k := range t.Skills {
		line := fmt.Sprintf("%s: level %d of 5", k.Name, k.Level)
		if k.Card.Reps > 0 {
			if !now.Before(k.Card.Due) {
				line += ", due again"
			} else {
				line += ", again on " + k.Card.Due.In(now.Location()).Format("2 January")
			}
		}
		l = append(l, line)
	}
	return l
}

// Due lists what should be asked again now.
func Due(path string, now time.Time) ([]string, error) {
	mu.Lock()
	defer mu.Unlock()
	l, err := load(path)
	if err != nil {
		return nil, err
	}
	var due []string
	for _, t := range l {
		var names []string
		for _, k := range t.Skills {
			if k.Card.Reps > 0 && !now.Before(k.Card.Due) {
				names = append(names, k.Name)
			}
		}
		if len(names) > 0 {
			due = append(due, t.Name+": "+strings.Join(names, ", "))
		}
	}
	return due, nil
}

// Clear removes all of it.
func Clear(path string) error {
	mu.Lock()
	defer mu.Unlock()
	for _, p := range []string{path, path + ".new"} {
		if err := os.Remove(p); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	return nil
}
