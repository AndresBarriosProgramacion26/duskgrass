package study

import (
	_ "embed"
	"errors"
	"strconv"
	"strings"
	"sync"
	"time"

	"field/plug"
	"field/yes"
)

//go:embed method.md
var method string

var errAsk = errors.New("This topic is not started. Call study-plan first, with one line: topic | first skill; second skill")

// Tools is what a plugged-in AI gets. path says where the progress is kept, and on refuses while keeping it is switched
// off. An AI may read and add to a topic only after its plan, which the person said yes to, and only until the program
// closes.
func Tools(path func() string, on func() error) []plug.Tool {
	var mu sync.Mutex
	let := map[string]bool{}
	key := func(c plug.Caller, topic string) string { return c.Name + "\x00" + strings.ToLower(name(topic)) }
	checked := func(p plug.Plan) plug.Plan {
		return func(c plug.Caller, arg string) (*yes.Question, func() (string, error), error) {
			if err := on(); err != nil {
				return nil, nil, err
			}
			return p(c, arg)
		}
	}
	return []plug.Tool{
		{Name: "study-method", Does: "How to tutor. Read this first when the person asks to be taught, quizzed or drilled on a topic, not for a one-off question",
			Reads: true, Plan: plug.Read(func(string) (string, error) { return method, nil })},
		{Name: "study-plan", Does: "Start or resume a topic the person is learning, and get their progress on it. Read study-method first. They are asked first",
			Takes: "one line like: Fractions | adding; comparing=2 (topic, a bar, then 1 to 10 skills; =1 to =3 where your first questions showed they know some)",
			Plan: checked(func(c plug.Caller, arg string) (*yes.Question, func() (string, error), error) {
				topic, skills, err := readPlan(arg)
				if err != nil {
					return nil, nil, err
				}
				t, err := Planned(path(), topic, skills)
				if err != nil {
					return nil, nil, err
				}
				run := func() (string, error) {
					t, err := Plan(path(), topic, skills)
					if err != nil {
						return "", err
					}
					mu.Lock()
					let[key(c, t.Name)] = true
					mu.Unlock()
					return strings.Join(t.Lines(time.Now()), "\n") + "\nNow ask ONE question and wait. After each answer call study-answer.", nil
				}
				mu.Lock()
				yet := let[key(c, t.Name)]
				mu.Unlock()
				if yet || c.Local {
					return nil, run, nil
				}
				return &yes.Question{Title: "Let this AI teach you and see your progress on this?",
					Lines: append(t.Lines(time.Now()), "Kept on this PC. Until Duskgrass closes, it can read and add to this topic"), Yes: "Study"}, run, nil
			})},
		{Name: "study-answer", Does: "Note how one answer went, after every answer. Gives back the level and what to do next",
			Takes: "one line: topic | skill | result, where result is right, helped, edge, wrong or told",
			Plan: checked(func(c plug.Caller, arg string) (*yes.Question, func() (string, error), error) {
				f := fields(arg)
				if len(f) != 3 {
					return nil, nil, errResult
				}
				mu.Lock()
				ok := let[key(c, f[0])]
				mu.Unlock()
				if !ok {
					return nil, nil, errAsk
				}
				return nil, func() (string, error) { return Record(path(), f[0], f[1], strings.ToLower(f[2]), time.Now()) }, nil
			})},
		{Name: "study-due", Does: "What the person should be asked again today, over all topics. They see the list first and may say no",
			Reads: true, Plan: checked(plug.Share("Send what is due to study?", func(string) ([]string, error) { return Due(path(), time.Now()) }))},
	}
}

func fields(arg string) []string {
	f := strings.Split(arg, "|")
	for i := range f {
		f[i] = strings.TrimSpace(f[i])
	}
	return f
}

// readPlan reads "topic | skill; skill=2". One plain line, because small models often break JSON inside an argument.
func readPlan(arg string) (string, []Part, error) {
	f := fields(arg)
	if len(f) != 2 {
		return "", nil, errName
	}
	var l []Part
	for _, s := range strings.Split(f[1], ";") {
		if s = strings.TrimSpace(s); s == "" {
			continue
		}
		p := Part{Name: s}
		if n, level, ok := strings.Cut(s, "="); ok { // a level only when a number follows; "toll=3 reeds" is a name
			if v, err := strconv.Atoi(strings.TrimSpace(level)); err == nil {
				p = Part{Name: n, Level: v}
			}
		}
		l = append(l, p)
	}
	return f[0], l, nil
}
