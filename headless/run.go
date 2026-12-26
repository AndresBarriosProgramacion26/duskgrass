package headless

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"maps"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
)

// Manager drives the programs. Starting and stopping the ones that run in the background is the keeper's work.
type Manager struct {
	Programs []Program
	Keeper   Keeper
	Folders  map[string]func() string // the person's folders that files are picked from, by name
	Prepare  func(*exec.Cmd)          // such as giving a command no window
	Dial     func(address string) (Conn, error)
	Find     func(Program) string // where the program is; the default looks at its places and the path
	Off      func(id string) bool // the person switched this part off

	mu  sync.Mutex
	one map[string]*sync.Mutex // one thing at a time for each program
}

// Keeper starts programs in the background and stops them again. It never stops one that it did not start.
type Keeper interface {
	// Ensure starts the program if it has not, waits until it answers, and gives its pipe's address.
	Ensure(ctx context.Context, p Program, exe string) (pipe string, err error)
	Address(id string) (pipe string, started bool) // of one that this keeper started and that still runs
	Used(id string)                                // it was just asked for something, so its idle time begins again
	Stop(id string)
	Running(id string) bool
}

// Conn is one end of a pipe.
type Conn interface {
	io.ReadWriteCloser
	SetDeadline(time.Time) error
}

var (
	ErrNone    = errors.New("That is not on the list")
	ErrArg     = errors.New("That is not something this can take")
	errNoFiles = errors.New("Nothing in your Music folder matches that")
)

const (
	long      = 30 * time.Second // the longest one exchange may take
	mostBytes = 2 << 20
	mostFiles = 200
)

var variable = regexp.MustCompile(`%([A-Za-z0-9_()]+)%`)

// Where gives the program's full path, or "" when it is not on this PC.
func Where(p Program) string {
	for _, place := range p.Places {
		missing := false
		s := variable.ReplaceAllStringFunc(place, func(v string) string {
			got := os.Getenv(v[1 : len(v)-1])
			missing = missing || got == ""
			return got
		})
		if i, err := os.Stat(s); !missing && err == nil && i.Mode().IsRegular() && filepath.IsAbs(s) {
			return s
		}
	}
	if s, err := exec.LookPath(p.Exe); err == nil && filepath.IsAbs(s) {
		return s
	}
	return ""
}

func (m *Manager) where(p Program) string {
	if m.Find != nil {
		return m.Find(p)
	}
	return Where(p)
}

// Get finds a program and one of its abilities.
func (m *Manager) Get(program, ability string) (Program, Ability, error) {
	for _, p := range m.Programs {
		if p.ID == program {
			if a, ok := p.Ability(ability); ok {
				return p, a, nil
			}
		}
	}
	return Program{}, Ability{}, ErrNone
}

var errOff = errors.New("That part is switched off, in Settings")

func (m *Manager) off(id string) bool { return m.Off != nil && m.Off(id) }

func (m *Manager) lock(id string) func() {
	m.mu.Lock()
	if m.one == nil {
		m.one = map[string]*sync.Mutex{}
	}
	l := m.one[id]
	if l == nil {
		l = &sync.Mutex{}
		m.one[id] = l
	}
	m.mu.Unlock()
	l.Lock()
	return l.Unlock
}

// Do carries out one ability and gives back a card. An ability that asks must only be called after the yes.
func (m *Manager) Do(ctx context.Context, program, ability, arg string) (Card, error) {
	p, a, err := m.Get(program, ability)
	if err != nil {
		return Card{}, err
	}
	if m.off(p.ID) {
		return Card{}, errOff
	}
	// The argument is checked before anything is started.
	var chosen []string
	switch t := a.Takes; {
	case t == nil:
		if arg != "" {
			return Card{}, ErrArg
		}
	case t.Files != nil:
		if chosen, err = m.pick(t.Files, arg); err != nil {
			return Card{}, err
		}
	case !t.match.MatchString(arg):
		return Card{}, ErrArg
	}
	if p.Talk == "none" {
		if err := m.Wake(ctx, p.ID); err != nil {
			return Card{}, err
		}
		return Card{Program: p.Heading(), Title: cmp.Or(a.Done, "Done"), Rows: []Row{}, Buttons: []Button{}}, nil
	}
	exe := m.where(p)
	if exe == "" {
		return Card{}, errors.New(p.Name + " is not on this PC. Say “install " + p.Name + "” and you are asked before it is")
	}
	defer m.lock(p.ID)()
	ctx, end := context.WithTimeout(ctx, long)
	defer end()
	said := Card{Program: p.Heading(), Title: cmp.Or(a.Done, "Done"), Rows: []Row{}, Buttons: []Button{}}
	stopped := func() (Card, error) {
		c := said
		c.Title = cmp.Or(a.Stopped, p.Name+" is not running")
		if a.Show != nil {
			for _, id := range a.Show.Buttons {
				if a.Show.When[id] == "" {
					c.Buttons = append(c.Buttons, p.button(id, ""))
				}
			}
		}
		return c, nil
	}
	var got map[string]any
	switch p.Talk {
	case "command":
		got, err = m.command(ctx, exe, a, arg)
	case "web":
		if !answers(ctx, p) {
			if !a.Starts {
				return stopped()
			}
			if _, err := m.Keeper.Ensure(ctx, p, exe); err != nil {
				return Card{}, err
			}
		}
		got, err = web(ctx, p, a, arg)
	case "pipe":
		address, started := m.Keeper.Address(p.ID)
		if !started {
			if !a.Starts {
				return stopped()
			}
			if address, err = m.Keeper.Ensure(ctx, p, exe); err != nil {
				return Card{}, err
			}
		}
		if a.Quits {
			m.Keeper.Stop(p.ID)
			return said, nil
		}
		got, err = m.pipe(ctx, address, a, chosen)
	}
	if err != nil {
		return Card{}, err
	}
	m.Keeper.Used(p.ID)
	if a.Show != nil {
		return p.card(a.Show, got), nil
	}
	return said, nil
}

// Wake has a program ready for a part of Duskgrass that speaks to it itself, such as the box to the AI on this PC.
func (m *Manager) Wake(ctx context.Context, program string) error {
	i := slices.IndexFunc(m.Programs, func(p Program) bool { return p.ID == program })
	if i < 0 {
		return ErrNone
	}
	p := m.Programs[i]
	if m.off(p.ID) {
		return errOff
	}
	ctx, end := context.WithTimeout(ctx, long)
	defer end()
	if p.Talk != "web" || !answers(ctx, p) {
		exe := ""
		if p.Exe != "" {
			exe = m.where(p)
		}
		if _, err := m.Keeper.Ensure(ctx, p, exe); err != nil {
			return err
		}
	}
	m.Keeper.Used(p.ID)
	return nil
}

func with(s, name string) string { return strings.ReplaceAll(s, "{name}", name) }

/* ---------- a command line ---------- */

type capped struct {
	b    bytes.Buffer
	over bool
}

func (c *capped) Write(p []byte) (int, error) {
	if room := mostBytes - c.b.Len(); len(p) > room {
		c.over = true
		c.b.Write(p[:room])
	} else {
		c.b.Write(p)
	}
	return len(p), nil
}

func (m *Manager) command(ctx context.Context, exe string, a Ability, arg string) (map[string]any, error) {
	got := map[string]any{}
	for _, s := range a.Steps {
		args := []string{}
		for _, x := range s.Args {
			args = append(args, with(x, arg)) // each is one argument: no shell reads them
		}
		c := exec.CommandContext(ctx, exe, args...)
		var out, bad capped
		c.Stdout, c.Stderr = &out, &bad
		c.WaitDelay = time.Second
		if m.Prepare != nil {
			m.Prepare(c)
		}
		if err := c.Run(); err != nil {
			if ctx.Err() != nil {
				return nil, errors.New("It took too long and was stopped. Its own app may be waiting for you")
			}
			line, _, _ := strings.Cut(strings.TrimSpace(bad.b.String()), "\n")
			if r := []rune(line); len(r) > mostText {
				line = string(r[:mostText])
			}
			return nil, errors.New(cmp.Or(line, "It did not work"))
		}
		if a.Show != nil {
			if out.over || json.Unmarshal(out.b.Bytes(), &got) != nil {
				return nil, errors.New("Its answer could not be read. A newer version may say it another way")
			}
		}
	}
	return got, nil
}

/* ---------- a web interface on this PC ---------- */

var client = &http.Client{
	// nothing on this PC is reached through a proxy, and an answer may not send the question elsewhere
	Transport:     &http.Transport{Proxy: nil, DisableKeepAlives: true},
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

func fetch(ctx context.Context, method, address string, body any) (map[string]any, error) {
	var r io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		r = bytes.NewReader(b)
	}
	q, err := http.NewRequestWithContext(ctx, method, address, r)
	if err != nil {
		return nil, err
	}
	res, err := client.Do(q)
	if err != nil {
		return nil, errors.New("It did not answer")
	}
	defer res.Body.Close()
	b, err := io.ReadAll(io.LimitReader(res.Body, mostBytes))
	if res.StatusCode != 200 || err != nil {
		return nil, errors.New("It would not do that")
	}
	got := map[string]any{}
	if json.Unmarshal(b, &got) != nil {
		return nil, errors.New("Its answer could not be read. A newer version may say it another way")
	}
	return got, nil
}

func answers(ctx context.Context, p Program) bool {
	ctx, end := context.WithTimeout(ctx, 2*time.Second)
	defer end()
	path := "/"
	if p.Start != nil && p.Start.Ready != "" {
		path = p.Start.Ready
	}
	_, err := fetch(ctx, "GET", p.URL+path, nil)
	return err == nil
}

func web(ctx context.Context, p Program, a Ability, arg string) (map[string]any, error) {
	got := map[string]any{}
	for _, s := range a.Steps {
		var one map[string]any
		var err error
		if s.Post != "" {
			body := map[string]any{}
			for k, v := range s.Body {
				if t, ok := v.(string); ok {
					v = with(t, arg)
				}
				body[k] = v
			}
			one, err = fetch(ctx, "POST", p.URL+s.Post, body)
		} else {
			one, err = fetch(ctx, "GET", p.URL+s.Get, nil)
		}
		if err != nil {
			return nil, err
		}
		maps.Copy(got, one)
	}
	return got, nil
}

/* ---------- a pipe ---------- */

type line struct {
	c    Conn
	read *bufio.Reader
	n    int
}

func connect(ctx context.Context, dial func(string) (Conn, error), address string) (*line, error) {
	c, err := dial(address)
	if err != nil {
		return nil, err
	}
	end, ok := ctx.Deadline()
	if !ok {
		end = time.Now().Add(long)
	}
	c.SetDeadline(end)
	return &line{c: c, read: bufio.NewReader(io.LimitReader(c, mostBytes))}, nil
}

// send gives one command and waits for its own reply: events in between are passed over.
func (l *line) send(command []any) (data any, err error) {
	l.n++
	b, err := json.Marshal(map[string]any{"command": command, "request_id": l.n})
	if err != nil {
		return nil, err
	}
	if _, err := l.c.Write(append(b, '\n')); err != nil {
		return nil, errors.New("It did not answer")
	}
	for {
		s, err := l.read.ReadBytes('\n')
		if err != nil {
			return nil, errors.New("It did not answer")
		}
		var r struct {
			ID    int    `json:"request_id"`
			Error string `json:"error"`
			Data  any    `json:"data"`
		}
		if json.Unmarshal(s, &r) != nil || r.ID != l.n {
			continue
		}
		if r.Error != "success" {
			return nil, errRefused
		}
		return r.Data, nil
	}
}

var errRefused = errors.New("It would not do that")

func (m *Manager) pipe(ctx context.Context, address string, a Ability, chosen []string) (map[string]any, error) {
	l, err := connect(ctx, m.Dial, address)
	if err != nil {
		return nil, errors.New("It did not answer")
	}
	defer l.c.Close()
	got := map[string]any{}
	for _, s := range a.Steps {
		if s.Each != nil {
			for i, f := range chosen {
				words := s.Each
				if i == 0 && a.First != nil {
					words = a.First
				}
				command := []any{}
				for _, w := range words {
					command = append(command, strings.ReplaceAll(w, "{file}", f))
				}
				if _, err := l.send(command); err != nil {
					return nil, err
				}
			}
			continue
		}
		v, err := l.send(s.Send)
		// a property that has no value yet, such as the artist of a song without one, is just left out
		if err != nil && !(errors.Is(err, errRefused) && a.Level == "reads") {
			return nil, err
		}
		if s.As != "" && err == nil {
			got[s.As] = v
		}
	}
	return got, nil
}

/* ---------- picking files ---------- */

// pick finds the files whose path inside the folder holds every word.
func (m *Manager) pick(f *Files, words string) ([]string, error) {
	dir := ""
	if g := m.Folders[f.Folder]; g != nil {
		dir = g()
	}
	want := strings.Fields(strings.ToLower(words))
	if len(want) == 0 || len(words) > 200 || !filepath.IsAbs(dir) {
		return nil, errNoFiles
	}
	if len(want) == 1 && want[0] == f.All {
		want = nil
	}
	var l []string
	seen := 0
	filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if seen++; seen > 100000 || len(l) >= mostFiles {
			return fs.SkipAll
		}
		if err != nil || !d.Type().IsRegular() || !slices.Contains(f.Kinds, strings.ToLower(filepath.Ext(path))) {
			return nil
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return nil
		}
		rel = strings.ToLower(strings.TrimSuffix(rel, filepath.Ext(rel)))
		for _, w := range want {
			if !strings.Contains(rel, w) {
				return nil
			}
		}
		l = append(l, path)
		return nil
	})
	if len(l) == 0 {
		return nil, errNoFiles
	}
	return l, nil
}
