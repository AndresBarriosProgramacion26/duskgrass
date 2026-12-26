package headless

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"maps"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

/* Starting programs in the background and stopping them again. The rest of the package only knows the Keeper interface,
   so one keeper for every background program on the PC can take this one's place. */

// Own is a keeper for the programs that the descriptions start.
type Own struct {
	Not     func() error             // why nothing may be started now, such as a game on the screen; may be nil
	Adopt   func(*exec.Cmd) func()   // such as tying a program and what it starts to Duskgrass; the func ends all of them
	Prepare func(*exec.Cmd)          // such as giving it no window
	Pipe    func(name string) string // the address of a new pipe
	Dial    func(address string) (Conn, error)
	Entry   func(name string) error // opens a shortcut of the Startup folder
	Drive   func(label string) bool // whether a drive with that label is there

	mu    sync.Mutex
	up    map[string]*running
	turns map[string]*turn
}

// turn lets one asker at a time start a program. The others wait, and then find it there.
type turn struct {
	hold  chan struct{}
	tried time.Time // when its shortcut was last opened without anything coming of it
}

// rest is how long a shortcut that led to nothing is left alone: it may still be on its way.
const rest = 30 * time.Second

type running struct {
	program Program
	cmd     *exec.Cmd
	pipe    string
	end     func()
	ended   chan struct{}
	used    time.Time
}

// mine gives the program if this keeper started it and it still runs.
func (m *Own) mine(id string) *running {
	m.mu.Lock()
	defer m.mu.Unlock()
	r := m.up[id]
	if r == nil {
		return nil
	}
	select {
	case <-r.ended:
		delete(m.up, id)
		return nil
	default:
		return r
	}
}

// Address gives the pipe of a program that this keeper started.
func (m *Own) Address(id string) (string, bool) {
	if r := m.mine(id); r != nil {
		return r.pipe, true
	}
	return "", false
}

// Used begins the program's idle time again.
func (m *Own) Used(id string) {
	if r := m.mine(id); r != nil {
		m.mu.Lock()
		r.used = time.Now()
		m.mu.Unlock()
	}
}

func (m *Own) turn(id string) *turn {
	m.mu.Lock()
	defer m.mu.Unlock()
	t := m.turns[id]
	if t == nil {
		t = &turn{hold: make(chan struct{}, 1)}
		if m.turns == nil {
			m.turns = map[string]*turn{}
		}
		m.turns[id] = t
	}
	return t
}

// there says whether the program answers, whoever started it. A pipe is known only for one that this keeper started.
func (m *Own) there(ctx context.Context, p Program) bool {
	switch {
	case p.Start.Drive != "":
		return m.Drive != nil && m.Drive(p.Start.Drive)
	case p.Talk == "web":
		return answers(ctx, p)
	}
	return false
}

// Ensure starts the program if it has not, once for however many ask at the same time, and waits until it answers.
func (m *Own) Ensure(ctx context.Context, p Program, exe string) (string, error) {
	t := m.turn(p.ID)
	select {
	case t.hold <- struct{}{}:
		defer func() { <-t.hold }()
	case <-ctx.Done():
		return "", errors.New(p.Name + " did not get ready in time")
	}
	if r := m.mine(p.ID); r != nil {
		return r.pipe, nil
	}
	if p.Start == nil {
		return "", errors.New(p.Name + " is not running")
	}
	if m.there(ctx, p) {
		return "", nil
	}
	if m.Not != nil {
		if err := m.Not(); err != nil {
			return "", err
		}
	}
	if p.Start.Entry != "" {
		return "", m.open(ctx, p, t)
	}
	if exe == "" {
		return "", errors.New(p.Name + " is not on this PC")
	}
	address := ""
	if p.Talk == "pipe" {
		b := make([]byte, 12)
		rand.Read(b) // nothing else can guess it
		address = m.Pipe(p.ID + "-" + hex.EncodeToString(b))
	}
	args := []string{}
	for _, x := range p.Start.Args {
		args = append(args, strings.ReplaceAll(x, "{pipe}", address))
	}
	c := exec.Command(exe, args...)
	c.Dir = filepath.Dir(exe)
	if m.Prepare != nil {
		m.Prepare(c)
	}
	if c.Start() != nil {
		return "", errors.New(p.Name + " could not start")
	}
	end := func() {}
	if m.Adopt != nil {
		end = m.Adopt(c)
	}
	r := &running{program: p, cmd: c, pipe: address, end: end, ended: make(chan struct{}), used: time.Now()}
	go func() { c.Wait(); r.end(); close(r.ended) }()
	m.mu.Lock()
	if m.up == nil {
		m.up = map[string]*running{}
	}
	m.up[p.ID] = r
	m.mu.Unlock()
	for {
		ready := false
		if p.Talk == "web" {
			ready = answers(ctx, p)
		} else if conn, err := m.Dial(address); err == nil {
			conn.Close()
			ready = true
		}
		if ready {
			return address, nil
		}
		select {
		case <-r.ended:
			return "", errors.New(p.Name + " closed again as it started")
		case <-ctx.Done():
			m.Stop(p.ID)
			return "", errors.New(p.Name + " did not get ready in time")
		case <-time.After(100 * time.Millisecond):
		}
	}
}

// open starts what has a shortcut in the Startup folder, also when its start with Windows is switched off. What the
// shortcut runs is not this keeper's to stop.
func (m *Own) open(ctx context.Context, p Program, t *turn) error {
	if m.Entry == nil {
		return errors.New(p.Name + " is not on this PC")
	}
	if time.Since(t.tried) > rest {
		if err := m.Entry(p.Start.Entry); err != nil {
			return err
		}
		t.tried = time.Now()
	}
	for {
		select {
		case <-ctx.Done():
			return errors.New(p.Name + " has not answered yet. It may still come")
		case <-time.After(200 * time.Millisecond):
			if m.there(ctx, p) {
				t.tried = time.Time{}
				return nil
			}
		}
	}
}

// Stop ends a program that this keeper started.
func (m *Own) Stop(id string) {
	if r := m.mine(id); r != nil {
		r.end()
		r.cmd.Process.Kill()
		<-r.ended
		m.mu.Lock()
		delete(m.up, id)
		m.mu.Unlock()
	}
}

// Tidy stops what this keeper started and has had nothing to do for its idle time. Call it now and then.
func (m *Own) Tidy(ctx context.Context, now time.Time) {
	m.mu.Lock()
	ids := slices.Collect(maps.Keys(m.up))
	m.mu.Unlock()
	for _, id := range ids {
		r := m.mine(id)
		if r == nil {
			continue
		}
		if m.busy(ctx, r.program, r) {
			m.mu.Lock()
			r.used = now
			m.mu.Unlock()
			continue
		}
		m.mu.Lock()
		idle := now.Sub(r.used)
		m.mu.Unlock()
		if !r.program.Start.Keep && idle >= time.Duration(r.program.Start.IdleMinutes)*time.Minute {
			m.Stop(id)
		}
	}
}

// busy says whether the program still has something to do. One that doesn't answer is not.
func (m *Own) busy(ctx context.Context, p Program, r *running) bool {
	b := p.Start.Busy
	if b == nil {
		return false
	}
	ctx, end := context.WithTimeout(ctx, 2*time.Second)
	defer end()
	if p.Talk == "web" {
		got, err := fetch(ctx, "GET", p.URL+b.Get, nil)
		return err == nil && len(list(got, b.List)) > 0
	}
	l, err := connect(ctx, m.Dial, r.pipe)
	if err != nil {
		return false
	}
	defer l.c.Close()
	v, err := l.send([]any{"get_property", b.Property})
	return err == nil && v == b.Is
}

// Running says whether this keeper has the program running.
func (m *Own) Running(id string) bool { return m.mine(id) != nil }

// Close stops everything this keeper started.
func (m *Own) Close() {
	m.mu.Lock()
	ids := slices.Collect(maps.Keys(m.up))
	m.mu.Unlock()
	for _, id := range ids {
		m.Stop(id)
	}
}
