//go:build windows

package main

// The sources of the map of everything (package atlas) on Windows: what is installed, what runs and what it talks to,
// services and what they need, drives, devices, settings, what starts with Windows, what changed, accounts, notes and
// the code of the person's projects. All of it is read; none of it is changed here.

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"field/atlas"
	"field/changes"
	digital "field/footprint"
	"field/me"
	"field/pcmap"
)

func (h *hub) mapSources() []atlas.Source {
	var live pcmap.Now
	var once sync.Once
	now := func() pcmap.Now { once.Do(func() { live = pcmap.Live() }); return live }
	return []atlas.Source{
		atlas.Func("programs", func(context.Context) (atlas.Part, error) { return programsPart(installedHere()), nil }),
		atlas.Func("running", func(context.Context) (atlas.Part, error) { return runningPart(now(), installedHere()), nil }),
		atlas.Func("setup", func(context.Context) (atlas.Part, error) {
			return setupPart(standing("Setting", "Device", "Driver", "Graphics driver", "Default printer", "Default speakers", "Default microphone", "DNS")), nil
		}),
		atlas.Func("startup", func(context.Context) (atlas.Part, error) { return startupPart(starts(), installedHere()), nil }),
		atlas.Func("changes", func(context.Context) (atlas.Part, error) {
			if !h.keeps("changed") {
				return atlas.Part{}, errChangesOff
			}
			return changesPart(changes.List(changesPath())), nil
		}),
		atlas.Func("accounts", func(context.Context) (atlas.Part, error) { return accountsPart(network()), nil }),
		atlas.Func("notes", func(context.Context) (atlas.Part, error) { return notesPart(me.Map(knowledgeRoot())), nil }),
		atlas.Code(projectFolders()),
		digital.Source(readProfile),
		theWorld(),
	}
}

func projectFolders() map[string]string {
	out := map[string]string{}
	l, _ := os.ReadDir(projectsRoot())
	for _, d := range l {
		if d.IsDir() && !strings.HasPrefix(d.Name(), ".") {
			out[d.Name()] = filepath.Join(projectsRoot(), d.Name())
		}
	}
	return out
}

func programID(name string) string { return "program:" + strings.ToLower(name) }

func programsPart(l []Installed) (p atlas.Part) {
	for _, x := range l {
		n := atlas.Node{ID: programID(x.Name), Kind: "program", Name: x.Name, In: "programs"}
		if x.Version != "" {
			n.Facts = append(n.Facts, "version "+x.Version)
		}
		if x.Maker != "" {
			n.Facts = append(n.Facts, "by "+x.Maker)
		}
		if x.Size > 0 {
			n.Facts = append(n.Facts, sizeWords(x.Size))
			n.Load = min(1, float64(x.Size)/(20<<30))
		}
		p.Nodes = append(p.Nodes, n)
	}
	return p
}

// installedAt finds the installed program that a file belongs to, by the folder Windows says it was put in.
func installedAt(path string, l []Installed) string {
	path = strings.ToLower(path)
	best, id := 0, ""
	for _, x := range l {
		d := strings.ToLower(strings.Trim(x.dir, `"`))
		d = strings.TrimRight(d, `\`)
		// a folder like C:\Program Files would claim everything under it
		if strings.Count(d, `\`) >= 2 && len(d) > best && strings.HasPrefix(path, d+`\`) {
			best, id = len(d), programID(x.Name)
		}
	}
	return id
}

func runningPart(now pcmap.Now, installed []Installed) (p atlas.Part) {
	apps := map[string]bool{}
	for _, a := range now.Apps {
		id := "app:" + a.ID
		apps[a.ID] = true
		name := a.Title
		if name == "" {
			name = a.ID
		}
		p.Nodes = append(p.Nodes, atlas.Node{ID: id, Kind: "process", Name: name, In: "running", Also: []string{a.ID, a.ID + ".exe"},
			Load: min(1, float64(a.Mem)/(2<<30)), Facts: []string{sizeWords(int64(a.Mem)) + " of memory", map[string]string{"app": "has a window", "background": "in the background", "windows": "part of Windows"}[a.Kind]}})
		if in := installedAt(a.Path, installed); a.Path != "" && in != "" {
			p.Edges = append(p.Edges, atlas.Edge{From: in, To: id, Rel: atlas.Runs})
		}
	}
	for _, a := range now.Apps {
		if apps[a.Parent] {
			p.Edges = append(p.Edges, atlas.Edge{From: "app:" + a.ID, To: "app:" + a.Parent, Rel: atlas.StartedBy})
		}
	}
	world := map[string]string{"internet": "The internet", "lan": "Your home network", "tailnet": "Your Tailscale network"}
	for _, c := range now.Conns {
		to := c.To
		if name := world[to]; name != "" {
			p.Nodes = append(p.Nodes, atlas.Node{ID: "net:" + to, Kind: "network", Name: name, In: "network"})
			to = "net:" + to
		} else if rest, ok := strings.CutPrefix(to, "app:"); !ok || !apps[rest] {
			continue
		}
		p.Edges = append(p.Edges, atlas.Edge{From: "app:" + c.App, To: to, Rel: atlas.TalksTo})
	}
	for _, l := range now.Listen {
		id := fmt.Sprintf("port:%d", l.Port)
		seen := "only this PC can reach it"
		if l.Open {
			seen = "other machines can reach it"
		}
		p.Nodes = append(p.Nodes, atlas.Node{ID: id, Kind: "port", Name: fmt.Sprintf("port %d", l.Port), In: "network", Facts: []string{seen}})
		p.Edges = append(p.Edges, atlas.Edge{From: "app:" + l.App, To: id, Rel: atlas.Listens})
	}
	for _, s := range now.Svcs {
		id := "service:" + strings.ToLower(s.Key)
		state := "stopped"
		if s.Running {
			state = "running"
		}
		p.Nodes = append(p.Nodes, atlas.Node{ID: id, Kind: "service", Name: s.Name, In: "running", Also: []string{s.Key}, Facts: []string{state}})
		for _, d := range s.Needs {
			p.Edges = append(p.Edges, atlas.Edge{From: id, To: "service:" + strings.ToLower(d), Rel: atlas.Needs})
		}
		if apps[s.App] {
			p.Edges = append(p.Edges, atlas.Edge{From: "app:" + s.App, To: id, Rel: atlas.Runs})
		}
	}
	for _, v := range now.Volumes {
		name := v.Label
		if name == "" {
			name = "Drive"
		}
		n := atlas.Node{ID: "drive:" + v.Letter, Kind: "drive", Name: fmt.Sprintf("%s (%s:)", name, v.Letter), In: "files", Also: []string{v.Letter + ":", "drive " + v.Letter}}
		if v.Size > 0 {
			n.Facts, n.Load = []string{sizeWords(int64(v.Free)) + " free of " + sizeWords(int64(v.Size))}, 1-float64(v.Free)/float64(v.Size)
		}
		if v.Remote {
			n.Facts = append(n.Facts, "over the network")
		}
		p.Nodes = append(p.Nodes, n)
		for _, f := range v.Folders {
			id := "folder:" + v.Letter + ":/" + f
			p.Nodes = append(p.Nodes, atlas.Node{ID: id, Kind: "folder", Name: f, In: "drive:" + v.Letter, Private: true})
			p.Edges = append(p.Edges, atlas.Edge{From: id, To: "drive:" + v.Letter, Rel: atlas.StoredOn})
		}
	}
	return p
}

// setupID is a standing fact's place on the map, the same for the fact and for a change of it.
func setupID(kind, key string) string {
	switch kind {
	case "Device":
		return "device:" + key
	case "Driver", "Graphics driver":
		return "driver:" + key
	case "Starts with Windows":
		return "startup:" + strings.ToLower(key)
	}
	return "setting:" + key
}

func setupPart(l []changes.Item) (p atlas.Part) {
	devices := map[string]bool{}
	for _, i := range l {
		if i.Kind == "Device" {
			devices[i.Key] = true
		}
	}
	for _, i := range l {
		n := atlas.Node{ID: setupID(i.Kind, i.Key), Kind: "setting", Name: i.Name, In: "settings", Facts: []string{i.Value}}
		switch i.Kind {
		case "Device":
			n.Kind, n.In = "device", "hardware"
			if i.Value == "has a problem" {
				n.State = "needs_you"
			}
		case "Driver", "Graphics driver":
			n.Kind, n.In, n.Name, n.Facts = "driver", "hardware", i.Name+" driver", []string{"version " + i.Value}
			if devices[i.Key] {
				p.Edges = append(p.Edges, atlas.Edge{From: "device:" + i.Key, To: n.ID, Rel: atlas.Needs})
			}
		}
		p.Nodes = append(p.Nodes, n)
	}
	return p
}

func startupPart(l []Start, installed []Installed) (p atlas.Part) {
	known := map[string]string{}
	for _, x := range installed {
		known[strings.ToLower(x.Name)] = programID(x.Name)
	}
	for _, s := range l {
		id := setupID("Starts with Windows", s.value)
		on := "off"
		if s.On {
			on = "on"
		}
		p.Nodes = append(p.Nodes, atlas.Node{ID: id, Kind: "startup", Name: s.Title + " at sign-in", In: "programs", Also: []string{s.Title}, Facts: []string{"switched " + on}})
		if in := known[strings.ToLower(s.Title)]; in != "" {
			p.Edges = append(p.Edges, atlas.Edge{From: id, To: in, Rel: atlas.Needs})
		}
	}
	return p
}

func changesPart(l []changes.Change) (p atlas.Part) {
	for i, c := range l {
		if i == 100 || !worthShowing(c) {
			continue
		}
		id := "change:" + changeID(c)
		what := c.From + " to " + c.To
		p.Nodes = append(p.Nodes, atlas.Node{ID: id, Kind: "change", Name: "Change of " + c.Name, In: "changes", At: c.Seen, Facts: []string{what, whenWords(c.Since, c.Seen)}, Action: "goback"})
		target := setupID(c.Kind, c.Key)
		if c.Kind == "Program" || c.Kind == "Store app" {
			target = programID(c.Name)
		}
		p.Edges = append(p.Edges, atlas.Edge{From: id, To: target, Rel: atlas.Changed})
	}
	return p
}

func accountsPart(n *Network) (p atlas.Part) {
	if n == nil {
		return p
	}
	for _, a := range n.Accounts {
		x := atlas.Node{ID: "account:" + a.ID, Kind: "account", Name: a.Name, In: "accounts", Private: true, Facts: []string{a.Purpose}}
		if a.Status == "needs_you" {
			x.State, x.Facts = "needs_you", append(x.Facts, a.Note)
		}
		p.Nodes = append(p.Nodes, x)
	}
	for _, l := range n.Links {
		p.Edges = append(p.Edges, atlas.Edge{From: "account:" + l.From, To: "account:" + l.To, Rel: atlas.Uses})
	}
	return p
}

func notesPart(g me.Graph) (p atlas.Part) {
	for _, t := range g.Topics {
		p.Nodes = append(p.Nodes, atlas.Node{ID: "note:" + t.ID, Kind: "note", Name: t.Title, In: "notes", Private: true})
	}
	for _, n := range g.Notes {
		p.Nodes = append(p.Nodes, atlas.Node{ID: "note:" + n.ID, Kind: "note", Name: n.Title, In: "note:" + n.Topic, Private: true})
	}
	for _, l := range g.Links {
		if l[0] < len(g.Notes) && l[1] < len(g.Notes) {
			p.Edges = append(p.Edges, atlas.Edge{From: "note:" + g.Notes[l[0]].ID, To: "note:" + g.Notes[l[1]].ID, Rel: atlas.Mentions})
		}
	}
	return p
}

/* ---------- one reading, kept for half a minute ---------- */

var everything struct {
	sync.Mutex
	m  *atlas.Map
	at time.Time
}

// wholeMap is the map as it is now, or as it was a moment ago.
func (h *hub) wholeMap(ctx context.Context) *atlas.Map {
	everything.Lock()
	defer everything.Unlock()
	if everything.m == nil || time.Since(everything.at) > 30*time.Second {
		ctx, stop := context.WithTimeout(ctx, 20*time.Second)
		defer stop()
		everything.m, everything.at = atlas.Read(ctx, h.mapSources()...), time.Now()
		slices.Sort(everything.m.Failed)
	}
	return everything.m
}

// forgetMap drops the reading, so that what the person just hid or cleared is not kept here.
func forgetMap() {
	everything.Lock()
	everything.m = nil
	everything.Unlock()
}
