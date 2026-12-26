//go:build windows

package main

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"sync"
	"time"

	"field/chain"
	"field/handoff"
	"field/local"
	"field/providers"
	"field/router"
	"field/yes"

	"golang.org/x/sys/windows"
)

/* The one switch between AIs, from the package providers. The ask box and bigger jobs follow it. Notes and file names go
   only to one that runs on this PC, whatever it says. Before anything goes to one in a cloud, the person says yes, once
   each time Duskgrass starts. */

var cloud struct {
	sync.Mutex
	yes  map[string]bool          // the providers the person let have what is typed in the box
	gave map[string]bool          // the skills the person let go along, by provider and skill
	took map[string]time.Duration // how long each took to answer last
	once map[string]bool          // one more request, which the person allowed while the use could not be read
}

func ais() (providers.All, error) { return providers.Load(mine()) }

func cloudLet(name string) bool {
	cloud.Lock()
	defer cloud.Unlock()
	return cloud.yes[name]
}

// askCloud asks the person whether p may have what is typed in the box, and then does then.
func askCloud(p providers.Provider, then func() error) error {
	_, err := questions.Ask(yes.Question{Title: "Use " + p.Name + " for the box?", Yes: "Use it", Lines: []string{
		"It runs in a cloud, so what you type in the box leaves this PC",
		"With it go the names of your modes, programs and games, the mode and volume now, and the last things said in the box",
		"Notes and file names never go. The answer takes a few seconds longer than on this PC",
		"To stop, type “use local” in the box",
	}}, func() error {
		cloud.Lock()
		if cloud.yes == nil {
			cloud.yes = map[string]bool{}
		}
		cloud.yes[p.Name] = true
		cloud.Unlock()
		return then()
	})
	return err
}

// askSkill asks before a skill's text goes to p with a request: it is one of the person's files, not words they typed.
// It answers true when that yes is already there.
func askSkill(p providers.Provider, skill string) (bool, error) {
	cloud.Lock()
	given := cloud.gave[p.Name+"/"+skill]
	cloud.Unlock()
	if given {
		return true, nil
	}
	_, err := questions.Ask(yes.Question{Title: "Send the skill " + skill + " to " + p.Name + "?", Yes: "Send it", Lines: []string{
		"A skill is a file you added. Its text goes with your request and leaves this PC",
	}}, func() error {
		cloud.Lock()
		defer cloud.Unlock()
		if cloud.gave == nil {
			cloud.gave = map[string]bool{}
		}
		cloud.gave[p.Name+"/"+skill] = true
		return nil
	})
	return false, err
}

// forgetCloudYes takes the yeses back: once the person has switched to an AI on this PC, a cloud one asks again.
func forgetCloudYes() {
	cloud.Lock()
	defer cloud.Unlock()
	cloud.yes, cloud.gave = nil, nil
}

// boxAI is who answers the ask box now.
func boxAI() (providers.Provider, error) {
	a, err := ais()
	if err != nil {
		return providers.Provider{}, err
	}
	return a.For(providers.Box), nil
}

// boxWithin is within for the box: the yes at a limit switches to this PC's AI, and the request is then typed again.
func (h *hub) boxWithin(p providers.Provider) (asked bool, err error) {
	cloud.Lock()
	once := cloud.once[p.Name]
	delete(cloud.once, p.Name)
	cloud.Unlock()
	if once {
		return false, nil
	}
	return inBudget(p.Name, "Yes switches to the AI on this PC. Then ask again", func() error {
		cloud.Lock()
		defer cloud.Unlock()
		if cloud.once == nil {
			cloud.once = map[string]bool{}
		}
		cloud.once[p.Name] = true
		return nil
	}, func() error {
		h.poke()
		return providers.Switch(mine(), localName())
	})
}

// askBox asks one in a cloud once. What was said before goes along as words, so that a switch loses nothing.
func askBox(ctx context.Context, p providers.Provider, system, user string, schema json.RawMessage, before []chain.Turn) (string, error) {
	exe := claudeProgram()
	if exe == "" {
		return "", handoff.ErrNone
	}
	dir := data("claude-box")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	if len(before) > 0 {
		said := "What was said before this, oldest first:\n"
		for _, t := range before {
			said += "Asked: " + t.Asked + "\nAnswered: " + t.Said + "\n"
		}
		user = said + "\nThe request now: " + user
	}
	return p.Ask(ctx, exe, dir, system, user, schema, func(c *exec.Cmd) {
		c.SysProcAttr = &windows.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
	}, func(line []byte) {
		budgets().Heard(p.Name, line, time.Now())
		if u, ok := router.ClaudeUse(line); ok {
			countUse(p.Name, u)
		}
	})
}

func tookFor(name string, d time.Duration) {
	cloud.Lock()
	defer cloud.Unlock()
	if cloud.took == nil {
		cloud.took = map[string]time.Duration{}
	}
	cloud.took[name] = d
}

// aiChoice is what the settings say about one job's AI.
func aiChoice(agent string) (string, time.Duration) {
	a, err := ais()
	if err != nil {
		return "", 0
	}
	p, err := a.Named(agent)
	if agent == "" {
		if p = a.For(providers.Jobs); p.Kind != providers.Claude {
			p, err = a.Named("claude")
		} else {
			err = nil
		}
	}
	if err != nil {
		return "", 0
	}
	model := ""
	if p.Kind == providers.Claude {
		model = p.Model
	}
	return model, time.Duration(p.Minutes) * time.Minute
}

// jobAgent turns the name of a provider, or nothing for the one switched to, into what a job is given to.
func jobAgent(name string) (string, error) {
	a, err := ais()
	if err != nil {
		return "", err
	}
	p := a.For(providers.Jobs)
	if name != "" {
		if p, err = a.Named(name); err != nil {
			return "", err
		}
	}
	if p.Cloud() {
		return "", nil
	}
	return p.Name, nil
}

// answers says whether the AI for the box can be reached: one that leaves the PC is taken to be, one on this PC is tried.
func answers(p providers.Provider) bool {
	if p.Name != "" && p.Cloud() {
		return true
	}
	at := p.Address
	if at == "" {
		at = local.Ollama
	}
	u, err := url.Parse(at)
	if err != nil {
		return false
	}
	c, err := net.DialTimeout("tcp", u.Host, 150*time.Millisecond)
	if err != nil {
		return false
	}
	c.Close()
	return true
}

func (h *hub) aiRoutes(mux *http.ServeMux, hidden func(http.ResponseWriter) bool, give func(http.ResponseWriter, any, error)) {
	mux.HandleFunc("GET /ai", func(w http.ResponseWriter, r *http.Request) {
		if hidden(w) {
			return
		}
		a, err := ais()
		list := []map[string]any{}
		cloud.Lock()
		for _, p := range a.List {
			list = append(list, map[string]any{"name": p.Name, "cloud": p.Cloud(), "ms": cloud.took[p.Name].Milliseconds()})
		}
		cloud.Unlock()
		give(w, map[string]any{"list": list, "use": a.Use, "box": a.For(providers.Box).Name, "ready": answers(a.For(providers.Box)), "jobs": a.For(providers.Jobs).Name}, err)
	})
	mux.HandleFunc("POST /ai/use", func(w http.ResponseWriter, r *http.Request) {
		if hidden(w) {
			return
		}
		var b struct{ Name string }
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&b) != nil {
			http.Error(w, "bad request", 400)
			return
		}
		a, err := ais()
		var p providers.Provider
		if err == nil && b.Name != "" {
			p, err = a.Named(b.Name)
		}
		asked := false
		if err == nil {
			use := func() error {
				if b.Name != "" && !p.Cloud() {
					forgetCloudYes()
				}
				h.poke()
				return providers.Switch(mine(), p.Name)
			}
			switch {
			case b.Name != "" && p.Cloud() && claudeProgram() == "":
				err = handoff.ErrNone
			case b.Name != "" && p.Cloud() && !cloudLet(p.Name):
				asked, err = true, askCloud(p, use)
			default:
				err = use()
			}
			if err == nil && b.Name != "" && !p.Cloud() { // ready for the first question, so that it need not wait for the model
				go warm(p)
			}
		}
		give(w, map[string]any{"asked": asked}, err)
	})
}

var errGame = errors.New("The AI waits while a game has the screen")

// warm has Ollama load the model just switched to. It is skipped in a game, and failing changes nothing.
func warm(p providers.Provider) {
	if playing() || p.Kind != providers.Ollama {
		return
	}
	ctx, stop := context.WithTimeout(context.Background(), time.Minute)
	defer stop()
	if a, err := findLocal(ctx, local.Own{Address: p.Address, Model: p.Model}); err == nil {
		a.Load(ctx)
	}
}
