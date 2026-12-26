//go:build windows

package main

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"

	"field/changes"
	"field/flow"
	"field/plug"
	"field/yes"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"golang.org/x/sys/windows"
)

/* Any AI that speaks the Model Context Protocol can plug in here, and uses the same one list of actions as a click and the
   box. The package plug holds the rules. */

// outsideAsks are actions that run at once for the person and the AI on this PC, but not for an AI from outside: each can
// send words off this PC, listen, cut off a keyboard or end what is running.
var outsideAsks = map[string]func(name string) yes.Question{
	"phone": func(name string) yes.Question {
		return yes.Question{Title: "Open this app from your phone?", Lines: []string{name}, Yes: "Open it"}
	},
	"project-stop": func(name string) yes.Question {
		return yes.Question{Title: "Stop this project?", Lines: []string{name}, Yes: "Stop it"}
	},
	"grab": func(string) yes.Question {
		return yes.Question{Title: "Take a picture of a part of the screen?", Lines: []string{"You draw around the part. It is copied and kept on this PC, and does not go to who asked"}, Yes: "Choose the part"}
	},
	"grab-words": func(string) yes.Question {
		return yes.Question{Title: "Copy words from the screen?", Lines: []string{"You draw around them. They are copied on this PC, and do not go to who asked"}, Yes: "Choose the part"}
	},
	"make": func(name string) yes.Question {
		return yes.Question{Title: "Make a new file from the chosen ones like this?", Lines: []string{name}, Yes: "Make it"}
	},
	"draw": func(name string) yes.Question {
		return yes.Question{Title: "Make this picture?", Lines: []string{name}, Yes: "Make it"}
	},
	"finished": func(name string) yes.Question {
		return yes.Question{Title: "Write this into your year as finished?", Lines: []string{name}, Yes: "Write it down"}
	},
	"web": func(name string) yes.Question {
		return yes.Question{Title: "Search the web for this?", Lines: []string{name}, Yes: "Search"}
	},
	"mic":       func(name string) yes.Question { return askOnOff("the microphone", name) },
	"bluetooth": func(name string) yes.Question { return askOnOff("Bluetooth", name) },
	"sleep": func(string) yes.Question {
		return yes.Question{Title: "Put the PC to sleep?", Yes: "Put it to sleep"}
	},
	"close-program": func(name string) yes.Question {
		return yes.Question{Title: "Close this program?", Lines: []string{name}, Yes: "Close it"}
	},
}

// askOnOff asks in plain words. Anything but on and off is an AI's own text, so it stays in a line and never becomes the title.
func askOnOff(what, name string) yes.Question {
	if name == "on" || name == "off" {
		return yes.Question{Title: "Turn " + what + " " + name + "?", Yes: "Turn it " + name}
	}
	return yes.Question{Title: "Change " + what + " like this?", Lines: []string{name}, Yes: "Change it"}
}

// outside marks what an AI plugged in from outside did, wherever it is kept.
const outside = "outside"

// outsidePlans are the questions whose target only the program knows: each is worked out when asked, shown, and it is
// exactly what runs after the yes.
var outsidePlans = map[string]func(h *hub, name string) (yes.Question, func() error, error){
	"close-program": closePlan,
	"make":          makePlan,
}

// noName are the actions that take no name.
var noName = map[string]bool{"protect": true, "net-safe": true, "net-restart": true, "net-forget-lookups": true, "grab": true, "grab-words": true, "mute": true, "unmute": true, "lock": true, "sleep": true, "restart": true, "shut-down": true, "sign-out": true, "bin-empty": true}

func (h *hub) plugTools() []plug.Tool {
	l := []plug.Tool{{
		Name: "names", Does: "The names of the owner's modes, games and programs, for the tools that take one. Other installed programs also start by name",
		Reads: true, Plan: plug.Read(func(string) (string, error) {
			var m, g []string
			for _, x := range modes() {
				m = append(m, x.Name)
			}
			for _, x := range games() {
				g = append(g, x.Name)
			}
			apps, _ := appCommands()
			b, err := json.Marshal(map[string][]string{"modes": m, "games": g, "programs": apps})
			return string(b), err
		}),
	}}
	l = append(l, h.plugReads()...)
	l = append(l, skillTools()...)
	l = append(l, h.studyTools()...)
	l = append(l, browserTools()...)
	there := strings.NewReplacer("{modes}", "see the names tool", "{apps}", "see the names tool", "{games}", "see the names tool", "{added}", "the ones the owner added")
	for _, a := range actions {
		if a.words == "" { // for the page only
			continue
		}
		t := plug.Tool{Name: a.id, Does: there.Replace(a.words)}
		if !noName[a.id] {
			t.Takes = "the name, as the description says"
		}
		shows := a.id == "files" || a.id == "put-away"
		if shows {
			t.Does += ". It is shown to the owner on their screen; what is found does not come back"
		}
		question := outsideAsks[a.id]
		if name, away := farOff(a.id); away && question == nil {
			question = func(string) yes.Question {
				return yes.Question{Title: "Use " + name + "?", Lines: []string{a.id, "It may reach beyond this PC"}, Yes: "Use it"}
			}
		}
		if plan, ok := helperRead(a.id); ok { // what it says goes to the AI, once the owner has seen it
			t.Takes, t.Reads, t.Plan = "", true, plan
			t.Does += ". The owner sees it first and may say no"
			l = append(l, t)
			continue
		}
		if a.id == "download" {
			a.plan = downloadPlan(false)
		}
		switch {
		case a.level == asks:
			t.Plan = plug.Careful(func(name string) (yes.Question, func() error, error) {
				q, run, err := a.plan(h, name)
				if err != nil {
					return q, nil, err
				}
				return q, func() error {
					err := run()
					a.logBy(outside, name, err)
					return err
				}, nil
			})
		case a.id == "app": // a name only the phone has opens on the phone, so it asks as "phone" does
			t.Plan = func(_ plug.Caller, name string) (*yes.Question, func() (string, error), error) {
				if app, ok := onlyOnPhone(name); ok {
					q := outsideAsks["phone"](app.Name)
					return &q, func() (string, error) {
						err := openPhoneNamed(app)
						a.logBy(outside, app.Name, err)
						return "Done", err
					}, nil
				}
				if s, ok := onlyOnWeb(name); ok { // a website is opened for an AI from outside only after a yes
					q := yes.Question{Title: "Open this site in your browser?", Lines: []string{s.Name, s.URL}, Yes: "Open it"}
					return &q, func() (string, error) {
						err := open(s.URL)
						a.logBy(outside, s.Name, err)
						return "Done", err
					}, nil
				}
				return nil, func() (string, error) { return "Done", h.doBy(outside, a.id, name) }, nil
			}
		case outsidePlans[a.id] != nil:
			plan := outsidePlans[a.id]
			t.Plan = plug.Careful(func(name string) (yes.Question, func() error, error) {
				q, run, err := plan(h, name)
				if err != nil {
					return q, nil, err
				}
				return q, func() error {
					err := run()
					a.logBy(outside, name, err)
					return err
				}, nil
			})
			if !strings.Contains(t.Does, "It asks first") {
				t.Does += ". It asks first"
			}
		case question != nil:
			if !strings.Contains(t.Does, "It asks first") {
				t.Does += ". It asks first"
			}
			t.Plan = plug.Careful(func(name string) (yes.Question, func() error, error) {
				return question(name), func() error { return h.doBy(outside, a.id, name) }, nil
			})
		default:
			t.Plan = func(_ plug.Caller, name string) (*yes.Question, func() (string, error), error) {
				return nil, func() (string, error) {
					var err error
					switch a.id { // these keep words or a time of their own, so who asked goes with them
					case "remind":
						err = h.remindBy(outside, name)
					case "session":
						_, err = h.beginBy(outside, name)
					default:
						err = h.doBy(outside, a.id, name)
					}
					if shows && err == nil {
						ask(wmShow)
					}
					said := flowSaid() // such as the time a reminder was really set for
					if said == "" {
						said = "Done"
					}
					return said, err
				}, nil
			}
		}
		l = append(l, t)
	}
	return l
}

func (h *hub) plugHub() *plug.Hub {
	return &plug.Hub{
		Tools: h.plugTools(), Questions: questions, Show: func() { ask(wmShow) }, Log: noteAI,
		Means: []string{
			"It can open programs, games and folders, play your music, change sound, screen and other settings, set reminders, see how busy the PC is, and see the names of your modes, programs and games",
			"Searching the web, the microphone, Bluetooth, sleep, closing a program, and anything that removes, installs or restarts still ask you each time",
			"What waits for you, what changed on this PC, your file names, your study progress and what programs behind Duskgrass report go only after you have seen them and said yes, each time. Your notes never go",
			"In the browser it reads a page once you allow the site, and asks before pressing a button or typing; passwords and card numbers stay yours",
		},
		Busy: func() error {
			h.mu.Lock()
			hide := h.set.Hide
			h.mu.Unlock()
			if hide {
				return errors.New("The owner has details hidden, so AIs wait")
			}
			if playing() {
				return errors.New("AIs wait while a game has the screen")
			}
			return nil
		},
	}
}

// plugReads are what an AI can read. How busy the PC is holds nothing of the person's; the rest is shown to them first.
func (h *hub) plugReads() []plug.Tool {
	return []plug.Tool{
		{Name: "pc", Does: "How busy this PC is: processor, memory, graphics and free disk space", Reads: true, Plan: plug.Read(func(string) (string, error) {
			var cpu cpuMeter
			cpu.read()
			time.Sleep(500 * time.Millisecond)
			p := PC{CPU: cpu.read(), Drives: []Drive{}}
			p.Used, p.Total = memory()
			g := newNVML()
			p.GPU = g.read()
			g.close()
			for _, d := range drives() {
				if !d.cloud {
					d.Label = "" // a name the person gave
					p.Drives = append(p.Drives, d)
				}
			}
			b, err := json.Marshal(p)
			return string(b), err
		})},
		{Name: "waiting", Does: "What waits for the owner now, today and soon, with reminders. The owner sees it first and may say no", Reads: true,
			Plan: plug.Share("Send what waits for you?", func(string) ([]string, error) {
				boot := time.Now().Add(-windows.DurationSinceBoot())
				w, err := flows().Waiting(withCalendars(day(cloudDrive(drives()))), boot, cameUp(), time.Now())
				if err != nil {
					return nil, err
				}
				var lines []string
				for _, part := range []struct {
					when  string
					items []flow.Item
				}{{"Now", w.Now}, {"Today", w.Today}, {"Soon", w.Soon}} {
					for _, i := range part.items {
						line := part.when + ": " + i.Title
						if i.Note != "" {
							line += " (" + i.Note + ")"
						}
						lines = append(lines, line)
					}
				}
				return lines, nil
			})},
		h.mapTool(),
		{Name: "changes", Does: "What changed on this PC (settings, devices, startup programs, installed programs, drivers, the Windows build, the default printer and sound devices, DNS), newest first: ask this first when something that worked has stopped working or got slower. The owner sees the list first and may say no", Reads: true,
			Plan: plug.Share("Send what changed on this PC?", func(string) ([]string, error) {
				list, err := h.lookForChanges()
				return changes.Lines(list), err
			})},
		{Name: "find-files", Does: "Find files and folders on this PC by name. Gives back where they are, not what is in them. The owner sees the list first and may say no",
			Takes: "words from the name", Reads: true,
			Plan: plug.Share("Send these file names?", func(q string) ([]string, error) {
				if q = strings.TrimSpace(q); q == "" || len(q) > 200 {
					return nil, errUnknown
				}
				found, whole := finder.Search(searchRoots(), q, 40)
				var lines []string
				for _, f := range found {
					p := filepath.Join(f.Dir, f.Name)
					if staysHere(filepath.Join(p, "x")) == nil { // notes, private folders, captures and the program's own never go
						lines = append(lines, p)
					}
				}
				if !whole {
					lines = append(lines, "The PC is still reading its file names, so there may be more")
				}
				return lines, nil
			})},
	}
}

// plugFile is where the running program says how to reach it. A test copy has its own.
func plugFile() string { return data("plug" + apart + ".json") }

// bridge is this program started by an AI: it passes the AI's calls to the one that is running.
func bridge(name string) {
	if err := plug.Bridge(context.Background(), plugFile(), name, &mcp.StdioTransport{}); err != nil {
		os.Stderr.WriteString(err.Error() + "\n")
		os.Exit(1)
	}
}

func changesPath() string { return data("changes" + apart + ".json") }

// lookForChanges notes what is different in the PC's setup since the last look, in the data folder.
func (h *hub) lookForChanges() ([]changes.Change, error) {
	if !h.keeps("changed") {
		return nil, errChangesOff
	}
	if crediting.Load() > 0 {
		return changes.List(changesPath()), nil
	}
	return changes.Look(changesPath(), time.Now(), standing())
}
