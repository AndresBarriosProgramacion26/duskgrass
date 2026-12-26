//go:build windows

package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/sys/windows"

	"field/eta"
	"field/flow"
	"field/handoff"
	"field/local"
	"field/providers"
	"field/secretkey"
	"field/vitals"

	"field/yes"
)

/* Bigger jobs for Claude, started only by the person. Their notes never go with one. The rules are in the package handoff. */

var claudeJobs = sync.OnceValue(func() *handoff.Desk {
	dir := data("claude")
	if apart != "" { // a test has jobs of its own
		dir = filepath.Join(mine(), "claude-test")
	}
	return &handoff.Desk{Dir: dir, Program: claudeProgram, Refuse: staysHere, Local: localAgent, Choice: aiChoice, Heard: heardClaude, Note: func(who, how string) { noteAI(who, "job", how) }, Ready: func(c *exec.Cmd) {
		c.SysProcAttr = &windows.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW | windows.BELOW_NORMAL_PRIORITY_CLASS}
	}}
})

// claudeProgram is Claude Code as Anthropic installs it, signed in with the person's own plan. claude.json can name another place.
func claudeProgram() string {
	var own struct{ Program string }
	json.Unmarshal(small(filepath.Join(mine(), "claude.json")), &own)
	home, _ := os.UserHomeDir()
	for _, p := range []string{own.Program, filepath.Join(home, `.local\bin\claude.exe`), filepath.Join(os.Getenv("APPDATA"), `npm\node_modules\@anthropic-ai\claude-code\bin\claude.exe`)} {
		if p != "" && filepath.IsAbs(p) && strings.EqualFold(filepath.Ext(p), ".exe") && exists(p) {
			return p
		}
	}
	if p, err := exec.LookPath("claude.exe"); err == nil && filepath.IsAbs(p) {
		return p
	}
	return ""
}

// localAgent is OpenCode where it is installed, with the model of the provider named.
func localAgent(name string) (handoff.Other, error) {
	exe := openCode()
	if exe == "" {
		return handoff.Other{}, handoff.ErrNoLocal
	}
	ctx, stop := context.WithTimeout(context.Background(), 20*time.Second) // Ollama may have to start first
	defer stop()
	all, err := ais()
	if err != nil {
		return handoff.Other{}, err
	}
	p, err := all.Named(name)
	if err != nil || p.Cloud() {
		return handoff.Other{}, providers.ErrNone
	}
	a, err := findLocal(ctx, local.Own{Kind: p.Kind, Address: p.Address, Model: p.Model})
	if err != nil {
		return handoff.Other{}, err
	}
	if !a.Tools(ctx) {
		return handoff.Other{}, errors.New("The model on this PC, " + a.Model + ", can't use tools, so it can't do jobs")
	}
	return handoff.Other{Program: exe, Address: a.Address(), Model: a.Model}, nil
}

func openCode() string {
	home, _ := os.UserHomeDir()
	for _, p := range []string{filepath.Join(os.Getenv("APPDATA"), `npm\node_modules\opencode-ai\bin\opencode.exe`), filepath.Join(home, `.opencode\bin\opencode.exe`), filepath.Join(home, `scoop\shims\opencode.exe`)} {
		if filepath.IsAbs(p) && exists(p) {
			return p
		}
	}
	if p, err := exec.LookPath("opencode.exe"); err == nil && filepath.IsAbs(p) {
		return p
	}
	return ""
}

func inside(dir, path string) bool {
	if real, err := filepath.EvalSymlinks(dir); err == nil {
		dir = real
	}
	rel, err := filepath.Rel(dir, path)
	return dir != "" && err == nil && rel != ".." && !strings.HasPrefix(rel, `..\`)
}

// staysHere refuses files that may never leave this PC: the notes, anything in a folder called Private, captures and Duskgrass's own data.
func staysHere(path string) error {
	own := []string{data("")}
	if root := notesFolder(cloudDrive(drives())); root != "" {
		own = append(own, root)
	} else if k := profile().Knowledge; k != "" && strings.Contains(strings.ToLower(path), `\my drive\`) {
		return errors.New("Your notes can't be told apart right now, so nothing from Google Drive goes to Claude")
	}
	if p, err := windows.KnownFolderPath(windows.FOLDERID_Documents, 0); err == nil {
		own = append(own, filepath.Join(p, "Captures"))
	}
	for _, d := range own {
		if inside(d, path) {
			return errors.New(filepath.Base(path) + " is one of your private notes, and those stay on this PC")
		}
	}
	for _, part := range strings.Split(filepath.Dir(path), `\`) {
		if strings.EqualFold(part, "private") {
			return errors.New(filepath.Base(path) + " is in a private folder, and those stay on this PC")
		}
	}
	return nil
}

// keyWarnings says which of what is about to leave looks like it holds a key, so that the yes is given knowing it.
func keyWarnings(words string, files []handoff.File) (l []string) {
	if kind := secretkey.In([]byte(words)); kind != "" {
		l = append(l, "What you wrote looks like it holds "+kind)
	}
	for _, f := range files {
		if kind := secretkey.In(f.Head(1 << 20)); kind != "" { // a settings or key file has it near the top
			l = append(l, f.Name+" looks like it holds "+kind)
		}
	}
	return l
}

func (h *hub) startClaude() {
	var had sync.Mutex
	unseen := len(finishedJobs())
	going := map[string]*eta.Trip{} // the jobs seen at work, so that the time of each turn is written down once
	claudeJobs().Changed = func() {
		list := claudeJobs().List()
		had.Lock()
		now := time.Now()
		for _, j := range list {
			t := going[j.ID]
			switch {
			case j.State == "going" && t == nil:
				going[j.ID] = eta.New(nil, 0, now)
				turnBegan.Store(j.ID, now)
			case j.State != "going" && t != nil:
				if j.State == "done" {
					vitals.Ran(paceOfAI(j.Agent), t.Ran(now))
				}
				delete(going, j.ID)
				turnBegan.Delete(j.ID)
			}
		}
		n := len(finishedJobs())
		ring := n > unseen && !playing() && !holding() && apart == ""
		unseen = n
		had.Unlock()
		if ring {
			chime(0x40, "A job has finished")
		}
		h.claudeChanged()
	}
}

func paceOfAI(agent string) string {
	if agent != "" {
		return "ai.here"
	}
	return "ai.claude"
}

// usualFor says, for each job at work, how much longer jobs like it have taken past this point: the earliest and latest
// time it should be done, or that it is past all of them. Jobs differ far more than copies do, so it is often a span.
func usualFor(list []handoff.Job, past func(string) []eta.Run, now time.Time) map[string]map[string]any {
	out := map[string]map[string]any{}
	for _, j := range list {
		if j.State != "going" {
			continue
		}
		// a job carried on was last started some time after it began, which only the list of this run of Duskgrass knows
		began := j.Began
		if at, ok := turnBegan.Load(j.ID); ok {
			began = at.(time.Time)
		}
		l := eta.New(past(paceOfAI(j.Agent)), 0, began).Left(now)
		switch {
		case l.Late:
			out[j.ID] = map[string]any{"late": true}
		case l.Known:
			out[j.ID] = map[string]any{"early": now.Add(l.Low).UnixMilli(), "ends": now.Add(l.Mid).UnixMilli(), "latest": now.Add(l.High).UnixMilli()}
		}
	}
	return out
}

// turnBegan is when each job at work began its present turn.
var turnBegan sync.Map

// claudeChanged only says that there is something new; the page then asks, unless details are hidden.
func (h *hub) claudeChanged() {
	h.mu.Lock()
	h.given++
	n := h.given
	h.mu.Unlock()
	h.send("claude", n)
	h.poke()
}

// finishedJobs are the ones the person hasn't looked at yet.
func finishedJobs() (l []flow.Item) {
	for _, j := range claudeJobs().List() {
		if j.Seen || j.State == "going" {
			continue
		}
		note := j.Who() + " has finished"
		if j.State == "asks" {
			note = j.Who() + " wants your yes before it starts"
		} else if j.State != "done" {
			note = j.Why
		}
		l = append(l, flow.Item{Kind: "job", Title: j.Name(), Note: note, Area: "claude"})
	}
	return l
}

func (h *hub) claudeRoutes(mux *http.ServeMux, hidden func(http.ResponseWriter) bool, give func(http.ResponseWriter, any, error)) {
	mux.HandleFunc("GET /claude", func(w http.ResponseWriter, r *http.Request) {
		if !hidden(w) {
			list := claudeJobs().List()
			give(w, map[string]any{"ready": claudeProgram() != "", "local": openCode() != "", "list": list,
				"usual": usualFor(list, func(kind string) []eta.Run { return vitals.Runs(healthPath(), kind) }, time.Now())}, nil)
		}
	})
	mux.HandleFunc("POST /claude/do", func(w http.ResponseWriter, r *http.Request) {
		if hidden(w) {
			return
		}
		var b struct {
			What, ID, Text, Agent string
			Files                 []string
		}
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<17)).Decode(&b) != nil {
			http.Error(w, "bad request", 400)
			return
		}
		d, id, asked := claudeJobs(), b.ID, false
		dir, kept := "", ""
		var err error
		switch b.What {
		case "start":
			var agent string
			if agent, err = jobAgent(b.Agent); err != nil {
				break
			}
			var files []handoff.File
			if len(b.Files) > 0 {
				if files, err = d.Files(b.Files); err != nil {
					break
				}
			}
			show := func(id string, err error) error { // after a yes, the page goes to the job
				if err == nil {
					h.send("page", "job "+id)
					h.claudeChanged()
				}
				return err
			}
			sendFiles := func() error {
				if claudeProgram() == "" {
					return handoff.ErrNone
				}
				lines := []string{}
				for _, f := range files {
					lines = append(lines, f.Name)
				}
				title := "Send these " + howMany(len(files), "file") + " to Claude?"
				if len(files) == 1 {
					title = "Send this file to Claude?"
				}
				lines = append(keyWarnings(b.Text, files), lines...)
				_, err := questions.Ask(yes.Question{Title: title, Lines: append(lines, "They leave this PC, together with what you wrote. Claude works on copies and can't use the web for this job"), Yes: "Send"}, func() error {
					return show(d.Start(b.Text, files, time.Now()))
				})
				return err
			}
			if agent == "" {
				asked, err = inBudget(claudeName(), "Yes does this one with the AI on this PC instead", func() error {
					if len(files) > 0 {
						return sendFiles()
					}
					return show(d.Start(b.Text, nil, time.Now()))
				}, func() error { return show(d.StartWith(localName(), b.Text, files, time.Now())) })
				if asked || err != nil {
					break
				}
				if len(files) > 0 {
					asked, err = true, sendFiles()
					break
				}
			}
			id, err = d.StartWith(agent, b.Text, files, time.Now()) // on this PC there is nothing to ask
		case "more": // with the AI switched to, if the person switched, else the one the job has
			l := d.List()
			i := slices.IndexFunc(l, func(j handoff.Job) bool { return j.ID == b.ID })
			if i < 0 {
				err = handoff.ErrGone
				break
			}
			j, agent := l[i], l[i].Agent
			var all providers.All
			if all, err = ais(); err != nil {
				break
			}
			if all.Use != "" {
				if agent, err = jobAgent(all.Use); err != nil {
					break
				}
			}
			if agent != "" || j.State == "going" {
				err = d.MoreWith(b.ID, agent, b.Text)
				break
			}
			carry := func() error {
				err := d.MoreWith(b.ID, "", b.Text)
				h.claudeChanged()
				return err
			}
			if j.Agent != "" { // from this PC to a cloud: what was said and the files go with it, so the person is asked
				lines := []string{"What was asked and answered in this job"}
				lines = append(append(lines, j.Given...), j.Made...)
				send := func() error {
					_, err := questions.Ask(yes.Question{Title: "Carry this job on with Claude?", Lines: append(lines, "They leave this PC. Claude works on copies and can't use the web for this job"), Yes: "Send"}, carry)
					return err
				}
				carry = send
			}
			asked, err = inBudget(claudeName(), "Yes carries it on with the AI on this PC instead", carry, func() error {
				err := d.MoreWith(b.ID, localName(), b.Text)
				h.claudeChanged()
				return err
			})
			if !asked && err == nil {
				asked, err = j.Agent != "", carry()
			}
		case "stop":
			err = d.Stop(b.ID)
		case "see":
			err = d.See(b.ID)
		case "open":
			var p string
			if p, err = d.Path(b.ID, b.Text); err == nil {
				if !slices.Contains(openable, strings.ToLower(filepath.Ext(p))) { // only its folder: anything else could run
					err = errors.New("Programs are not opened from here")
				} else {
					err = open(p)
				}
			}
		case "link": // only an address that stands in its answer
			if u, bad := url.Parse(b.Text); bad != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || !d.Said(b.ID, b.Text) {
				err = handoff.ErrGone
			} else {
				err = open(b.Text)
			}
		case "keep": // what it made, among the person's own files
			var to string
			if to, err = windows.KnownFolderPath(windows.FOLDERID_Downloads, 0); err == nil {
				kept, err = d.Keep(b.ID, to)
			}
			dir = to
		case "remove":
			l := d.List()
			i := slices.IndexFunc(l, func(j handoff.Job) bool { return j.ID == b.ID })
			if i < 0 {
				err = handoff.ErrGone
				break
			}
			lines := []string{"The answer goes with it"}
			if n := len(l[i].Made); n > 0 {
				lines = []string{"The answer and the " + howMany(n, "file") + " made for it go with it"}
			}
			asked = true
			_, err = questions.Ask(yes.Question{Title: "Remove “" + l[i].Name() + "”?", Lines: lines, Yes: "Remove it", Grave: true}, func() error {
				err := d.Remove(b.ID)
				h.claudeChanged()
				return err
			})
		case "signin": // Claude's own sign-in, in its own window and the browser
			if p := claudeProgram(); p == "" {
				err = handoff.ErrNone
			} else {
				err = run(p, "auth", "login")
			}
		default:
			err = errUnknown
		}
		if !slices.Contains([]string{"open", "link", "keep", "signin"}, b.What) {
			h.claudeChanged()
		}
		give(w, map[string]any{"id": id, "asked": asked, "dir": dir, "name": kept}, err)
	})
}

func howMany(n int, what string) string {
	if n == 1 {
		return "1 " + what
	}
	return strconv.Itoa(n) + " " + what + "s"
}
