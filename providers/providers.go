// Package providers is the one switch between the AIs Duskgrass can use. Which there are, and which does what by default,
// is read from ai.json, which the person or whatever manages their AI budget writes. Which one the person switched to is
// kept beside it in ai-now.json. Both are read every time, so a change counts at once, with nothing restarted.
package providers

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"field/part"
)

// The kinds of provider there are. Claude Code sends to a cloud; the other two run on this PC.
const (
	Ollama = "ollama"
	OpenAI = "openai" // any other program on this PC that speaks as OpenAI does
	Claude = "claude-code"
)

// The roles a provider can be chosen for.
const (
	Box  = "box"  // the ask box
	Jobs = "jobs" // bigger jobs
)

// Provider is one AI.
type Provider struct {
	Name    string `json:"name"`
	Kind    string `json:"kind"`
	Model   string `json:"model,omitempty"`
	Address string `json:"address,omitempty"`
	Minutes int    `json:"minutes,omitempty"` // the longest one turn of a job may take
	Added   bool   `json:"-"`                 // from a file in data\parts, not from ai.json or built in
}

// Touches is what this AI may reach, for the list of parts.
func (p Provider) Touches() *part.Touches {
	if p.Cloud() {
		return &part.Touches{Net: []string{"internet"}, Run: []string{"claude"}, Leaves: []string{"what you give it"}}
	}
	return &part.Touches{Net: []string{"this-pc"}, Uses: []string{"gpu"}}
}

// Cloud says whether what is given to it leaves this PC.
func (p Provider) Cloud() bool { return p.Kind != Ollama && p.Kind != OpenAI }

// All is what there is and what is chosen.
type All struct {
	List  []Provider        // "local" and "claude" are always there
	Roles map[string]string // the default for each role
	Use   string            // what the person switched to, for every role; empty for the defaults
}

var (
	errSettings = errors.New("ai.json can't be read")
	ErrNone     = errors.New("There is no AI by that name")
)

func readInto(path string, v any) error {
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil || json.Unmarshal(b, v) != nil {
		return errSettings
	}
	return nil
}

// Load reads both files from dir. A damaged ai.json is an error, so that no other AI than the chosen one gets anything.
func Load(dir string) (All, error) {
	a := All{List: []Provider{{Name: "local", Kind: Ollama}, {Name: "claude", Kind: Claude}}, Roles: map[string]string{Box: "local", Jobs: "claude"}}
	var own struct {
		Providers []Provider        `json:"providers"`
		Roles     map[string]string `json:"roles"`
	}
	if err := readInto(filepath.Join(dir, "ai.json"), &own); err != nil {
		return a, err
	}
	for _, p := range own.Providers {
		if p.Name == "" || p.Name == "auto" || p.Kind != Ollama && p.Kind != OpenAI && p.Kind != Claude {
			return a, errSettings
		}
		if i := a.index(p.Name); i >= 0 {
			a.List[i] = p
		} else {
			a.List = append(a.List, p)
		}
	}
	// Models added by a file in data\parts. ai.json, which the person wrote, comes first and keeps its names.
	added, _ := part.Added(dir, a.names()...)
	for _, p := range added {
		if part.On(dir, p.ID) {
			a.List = append(a.List, Provider{Name: p.ID, Kind: p.Talk, Model: p.Model, Address: p.Address, Added: true})
		}
	}
	for role, name := range own.Roles {
		if a.index(name) < 0 {
			return a, errSettings
		}
		a.Roles[role] = name
	}
	var now struct{ Use string }
	if readInto(filepath.Join(dir, "ai-now.json"), &now) == nil && a.index(now.Use) >= 0 {
		a.Use = a.List[a.index(now.Use)].Name
	}
	return a, nil
}

// Own names the AIs that are built in or in ai.json. A file in data\parts must never pass for one of them: it would
// say "talks only within this PC" over the name of one that sends words to a cloud.
func (a All) Own() (l []string) {
	for _, p := range a.List {
		if !p.Added {
			l = append(l, p.Name)
		}
	}
	return l
}

func (a All) names() (l []string) {
	for _, p := range a.List {
		l = append(l, p.Name)
	}
	return l
}

func (a All) index(name string) int {
	return slices.IndexFunc(a.List, func(p Provider) bool { return strings.EqualFold(p.Name, name) })
}

// Named gives the provider of that name.
func (a All) Named(name string) (Provider, error) {
	if i := a.index(name); i >= 0 {
		return a.List[i], nil
	}
	return Provider{}, ErrNone
}

// For gives the one that does this role now.
func (a All) For(role string) Provider {
	name := a.Use
	if name == "" {
		name = a.Roles[role]
	}
	p, _ := a.Named(name)
	return p
}

// Local gives the one for what never leaves this PC: the one switched to if it runs here, else "local".
func (a All) Local() Provider {
	if p, err := a.Named(a.Use); err == nil && !p.Cloud() {
		return p
	}
	p, _ := a.Named("local")
	if p.Cloud() { // ai.json gave the name to something else
		return Provider{Name: "local", Kind: Ollama}
	}
	return p
}

// Switch keeps what the person chose. An empty name goes back to the defaults.
func Switch(dir, name string) error {
	b, err := json.Marshal(map[string]string{"use": name})
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	path := filepath.Join(dir, "ai-now.json")
	if err := os.WriteFile(path+".new", b, 0o600); err != nil {
		return err
	}
	return os.Rename(path+".new", path)
}
