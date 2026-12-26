// Package part is the one way a model, tool or whole new technology plugs into Duskgrass. A part says what it is, which
// place it fills, how it is spoken to and what it may touch. It can be switched off, and a part that is only a description
// is added by putting one file in data\parts and removed by taking it away, both at once, with nothing restarted.
//
// It adds no protocol of its own: a model is spoken to as Ollama or OpenAI is, a program as its description says.
package part

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
)

// The places a part can fill.
const (
	Model   = "model"   // an AI that answers
	Program = "program" // another program run behind Duskgrass
	Feature = "feature" // something Duskgrass does itself
)

// Part is what every part says of itself.
type Part struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	About   string   `json:"about"`
	Slot    string   `json:"slot"`
	Talk    string   `json:"talk,omitempty"` // how it is spoken to
	Address string   `json:"address,omitempty"`
	Model   string   `json:"model,omitempty"`
	Touches *Touches `json:"touches"` // must be said, even when it is nothing
}

// Touches is everything a part may reach. What is not named here it may not.
type Touches struct {
	Net    []string `json:"net,omitempty"`    // "this-pc", a host by name, or "internet" for any host
	Files  []string `json:"files,omitempty"`  // a folder by name, with ":write" when it changes things there
	Run    []string `json:"run,omitempty"`    // the programs and shortcuts it starts
	Uses   []string `json:"uses,omitempty"`   // "clipboard", "gpu", "mic", "camera", "sound", "network-settings", "drive"
	Leaves []string `json:"leaves,omitempty"` // what of the person's leaves this PC, in plain words
}

var (
	nets = map[string]string{"this-pc": "talks only within this PC", "internet": "reaches the internet", "this-network": "talks to devices on your own network"}
	uses = map[string]string{"clipboard": "reads and sets what is copied", "gpu": "uses the graphics card", "mic": "listens to the microphone",
		"camera": "uses the camera", "sound": "plays sound", "network-settings": "changes how the PC is connected", "drive": "adds a drive"}
	ident  = regexp.MustCompile(`^[a-z][a-z0-9-]{0,39}$`)
	host   = regexp.MustCompile(`^([a-z0-9-]+\.)+[a-z]{2,}$`)
	folder = regexp.MustCompile(`^[a-z][a-z-]{0,39}(:write)?$`)
)

// Check refuses a declaration with a word nobody knows, because nothing could hold the part to it.
func (t *Touches) Check() error {
	if t == nil {
		return errors.New("it does not say what it touches")
	}
	for _, n := range t.Net {
		if nets[n] == "" && !host.MatchString(n) {
			return fmt.Errorf("unknown network %q", n)
		}
	}
	for _, u := range t.Uses {
		if uses[u] == "" {
			return fmt.Errorf("unknown use %q", u)
		}
	}
	for _, f := range t.Files {
		if !folder.MatchString(f) {
			return fmt.Errorf("unknown folder %q", f)
		}
	}
	for _, r := range t.Run {
		if r == "" || strings.ContainsAny(r, `\/`) {
			return fmt.Errorf("a program is named without its folder, not %q", r)
		}
	}
	if len(t.Leaves) > 0 && !t.Away() {
		return errors.New("what leaves this PC needs the internet")
	}
	return nil
}

// Away says whether it may reach anything beyond this PC.
func (t *Touches) Away() bool {
	return t != nil && slices.ContainsFunc(t.Net, func(n string) bool { return n != "this-pc" })
}

// Words is the declaration as lines for the person.
func (t *Touches) Words() []string {
	l := []string{}
	if t == nil {
		return l
	}
	for _, n := range t.Net {
		l = append(l, cmp.Or(nets[n], "reaches "+n))
	}
	for _, f := range t.Files {
		name, writes := strings.CutSuffix(f, ":write")
		if writes {
			l = append(l, "changes your "+name+" folder")
		} else {
			l = append(l, "reads your "+name+" folder")
		}
	}
	if len(t.Run) > 0 {
		l = append(l, "starts "+strings.ReplaceAll(strings.Join(t.Run, ", "), ".lnk", "")) // a shortcut goes by its name
	}
	for _, u := range t.Uses {
		l = append(l, uses[u])
	}
	for _, s := range t.Leaves {
		l = append(l, "sends "+s+" off this PC")
	}
	return l
}

// Action is one thing a part does: "reads", "runs" at once, or "asks" the person first.
type Action struct {
	ID    string `json:"id"`
	Level string `json:"level"`
}

// Info is a part as the person sees it.
type Info struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	About   string   `json:"about"`
	Slot    string   `json:"slot"`
	Touches []string `json:"touches"`           // in words, for the person
	Access  Touches  `json:"access"`            // the same as data, to hold it to: what is not here it may not
	Actions []Action `json:"actions,omitempty"` // what it can be told to do, and how freely
	On      bool     `json:"on"`
	Added   bool     `json:"added,omitempty"` // from data\parts, not built in
}

// Info gives the part as the person sees it, with its switch as dir keeps it.
func (p Part) Info(dir string) Info {
	i := Info{ID: p.ID, Name: p.Name, About: p.About, Slot: p.Slot, Touches: p.Touches.Words(), On: On(dir, p.ID)}
	if p.Touches != nil {
		i.Access = *p.Touches
	}
	return i
}

/* The switch. What is off is kept in one file, read every time, so a change counts at once. */

var turning sync.Mutex

func switches(dir string) string { return filepath.Join(dir, "parts-off.json") }

func off(dir string) ([]string, error) {
	var l []string
	b, err := os.ReadFile(switches(dir))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil || json.Unmarshal(b, &l) != nil {
		return nil, errors.New("parts-off.json can't be read")
	}
	return l, nil
}

// On says whether a part is switched on. When the switches can't be read, nothing is, because one of them may have been
// turned off for a reason.
func On(dir, id string) bool {
	l, err := off(dir)
	return err == nil && !slices.Contains(l, id)
}

// Set switches a part on or off.
func Set(dir, id string, on bool) error {
	turning.Lock()
	defer turning.Unlock()
	l, err := off(dir)
	if err != nil {
		return err
	}
	l = slices.DeleteFunc(l, func(x string) bool { return x == id })
	if !on {
		l = append(l, id)
	}
	b, err := json.Marshal(append([]string{}, l...))
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	if err := os.WriteFile(switches(dir)+".new", b, 0o600); err != nil {
		return err
	}
	return os.Rename(switches(dir)+".new", switches(dir))
}

/* Parts added by a file. Only a model that already runs on this PC can be added this way: nothing gets run because a file
   says so, and nothing new can send words elsewhere. */

const (
	mostFiles = 50
	mostBytes = 8 << 10
)

// Refused is a file in the parts folder that was not taken in, and why.
type Refused struct {
	File string `json:"file"`
	Why  string `json:"why"`
}

// Added reads the folder parts in dir. taken names are those already in use, which a file can't take over.
func Added(dir string, taken ...string) (l []Part, no []Refused) {
	names, _ := filepath.Glob(filepath.Join(dir, "parts", "*.json"))
	slices.Sort(names)
	seen := map[string]bool{}
	for _, t := range taken {
		seen[strings.ToLower(t)] = true
	}
	for i, n := range names {
		file := filepath.Base(n)
		if i >= mostFiles {
			no = append(no, Refused{file, "there are too many files here"})
			break
		}
		p, err := read(n)
		if err == nil && seen[p.ID] {
			err = errors.New("that name is taken")
		}
		if err != nil {
			no = append(no, Refused{file, err.Error()})
			continue
		}
		seen[p.ID] = true
		l = append(l, p)
	}
	return l, no
}

func read(file string) (p Part, err error) {
	f, err := os.Open(file)
	if err != nil {
		return p, errors.New("it can't be read")
	}
	defer f.Close()
	d := json.NewDecoder(io.LimitReader(f, mostBytes))
	d.DisallowUnknownFields() // a word this version doesn't know may be one it must hold the part to
	if d.Decode(&p) != nil {
		return p, errors.New("it is not a part description")
	}
	if !ident.MatchString(p.ID) || p.ID == "auto" || p.Name == "" {
		return p, errors.New("it needs an id and a name")
	}
	if p.Slot != Model || p.Talk != "ollama" && p.Talk != "openai" {
		return p, errors.New("only a model on this PC, spoken to as Ollama or OpenAI is, can be added by a file")
	}
	u, err := url.Parse(p.Address)
	if err != nil || u.Scheme != "http" || u.User != nil || u.Path != "" && u.Path != "/" || u.RawQuery != "" {
		return p, errors.New("it needs an address on this PC, such as http://127.0.0.1:1234")
	}
	if ip := net.ParseIP(u.Hostname()); u.Hostname() != "localhost" && (ip == nil || !ip.IsLoopback()) {
		return p, errors.New("its address is not on this PC")
	}
	if err := p.Touches.Check(); err != nil {
		return p, err
	}
	t := p.Touches
	if !slices.Equal(t.Net, []string{"this-pc"}) || len(t.Files)+len(t.Run)+len(t.Leaves) > 0 || slices.ContainsFunc(t.Uses, func(u string) bool { return u != "gpu" }) {
		return p, errors.New("an added model touches this PC's own network and at most the graphics card")
	}
	return p, nil
}
