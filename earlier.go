//go:build windows

package main

import (
	"cmp"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"
	"unsafe"

	"field/past"
	"field/procs"
	"field/yes"

	"golang.org/x/sys/windows"
)

/* What slowed the PC spells. Every 15 seconds Duskgrass reads three numbers. Only while one of them is high does it look which
   programs are behind it. The file is written when a slow time is over, at most every ten minutes, and stays on this PC. */

const pastFile = "earlier.json"

var spells struct {
	sync.Mutex
	past.Log
	since time.Time // when Duskgrass began to look
	saved time.Time
	fresh bool // something is not in the file yet
	stop  bool
}

type pastStore struct {
	Since  int64        `json:"since"`
	Spells []past.Spell `json:"spells"`
}

func (h *hub) watchPast() {
	loadPast(time.Now())
	var cpu cpuMeter
	cpu.read()
	disks, crowd := diskMeter{}, crowd{titles: map[string]string{}}
	disks.read()
	for last := time.Now(); ; {
		time.Sleep(past.Every)
		used, total := memory()
		v := past.Load{Processor: cpu.read(), Memory: float64(used) * 100 / float64(max(total, 1)), Disk: disks.read(), Stuck: crowd.stuck()}
		h.notice(v)
		now := time.Now()
		h.tendYear(now, now.Sub(last))
		last = now
		var who map[string][]past.Who
		spells.Lock()
		slow := spells.Slow(v)
		spells.Unlock()
		keeping := h.keeps("slowed")
		if slow && keeping {
			who = crowd.look(now)
		}
		spells.Lock()
		if spells.stop {
			spells.Unlock()
			return
		}
		var ended bool
		if keeping {
			ended = spells.Add(now, v, func(what string) []past.Who { return who[what] })
		} else {
			ended = spells.End() // a slow time seen before it was switched off is closed
		}
		if spells.fresh = spells.fresh || ended; spells.fresh && now.Sub(spells.saved) > 10*time.Minute {
			savePast(now)
		}
		calm := !slow && len(v.Stuck) == 0
		spells.Unlock()
		if calm {
			crowd.rest()
		}
	}
}

func loadPast(now time.Time) {
	spells.Lock()
	defer spells.Unlock()
	spells.since = now
	b, err := os.ReadFile(data(pastFile))
	if err != nil || apart != "" { // a test leaves the person's record alone
		return
	}
	var s pastStore
	if json.Unmarshal(b, &s) == nil {
		spells.Done = s.Spells
		if t := time.UnixMilli(s.Since); t.Before(now) {
			spells.since = t
		}
	}
}

func savePast(now time.Time) { // with spells locked
	spells.saved, spells.fresh = now, false
	if apart != "" {
		return
	}
	b, _ := json.Marshal(pastStore{spells.since.UnixMilli(), spells.Done})
	writeFile(data(pastFile), b)
}

// leavePast stores what is not in the file yet, because Duskgrass ends.
func leavePast() {
	spells.Lock()
	defer spells.Unlock()
	spells.stop = true
	if spells.End() || spells.fresh {
		savePast(time.Now())
	}
}

/* ---------- who is behind it ---------- */

// crowd compares the programs of two looks. It holds nothing while the PC is calm.
type crowd struct {
	last   []procs.Proc
	at     time.Time
	paths  map[uint32]procs.Proc
	titles map[string]string
}

func (c *crowd) rest() { c.last, c.paths = nil, nil; clear(c.titles) }

func (c *crowd) title(path string) string {
	t, ok := c.titles[path]
	if !ok {
		t = describe(path)
		c.titles[path] = t
	}
	return t
}

// look gives the programs that use most of each thing. How much they work and write shows only from the second look on.
func (c *crowd) look(now time.Time) map[string][]past.Who {
	l, game := processes(), playing()
	seen := make(map[uint32]procs.Proc, len(l))
	for i := range l {
		p := &l[i]
		if old, ok := c.paths[p.PID]; ok && old.Start == p.Start {
			p.Path = old.Path
		} else if !game { // while a game has the screen no process is opened, not even to read its name
			p.Path = pathOf(p.PID)
		}
		if p.Path != "" {
			seen[p.PID] = *p
		}
	}
	before, took := c.last, now.Sub(c.at)
	c.last, c.at, c.paths = l, now, seen
	if took > time.Minute {
		before = nil
	}
	programs := procs.Group(l, before, took, runtime.NumCPU(), whoAmI(), c.title)
	type mark struct {
		pid   uint32
		start int64
	}
	was := make(map[mark]uint64, len(before))
	for _, p := range before {
		was[mark{p.PID, p.Start}] = p.Moved
	}
	disk := func(g procs.Program) (n float64) {
		for _, p := range g.Procs {
			if w, ok := was[mark{p.PID, p.Start}]; ok && p.Moved > w {
				n += float64(p.Moved-w) / took.Seconds()
			}
		}
		return n
	}
	top := func(much func(procs.Program) float64, least float64) []past.Who {
		w := []past.Who{}
		for _, g := range programs {
			if m := much(g); m >= least {
				w = append(w, past.Who{Title: g.Title, Much: m})
			}
		}
		slices.SortFunc(w, func(a, b past.Who) int { return cmp.Compare(b.Much, a.Much) })
		return w[:min(len(w), 5)]
	}
	return map[string][]past.Who{
		"processor": top(func(g procs.Program) float64 { return g.CPU }, 2),
		"memory":    top(func(g procs.Program) float64 { return float64(g.Mem) }, 1<<28),
		"disk":      top(disk, 1<<20),
	}
}

// stuck names the programs with a window that no longer answers.
func (c *crowd) stuck() (l []string) {
	hung := user32.NewProc("IsHungAppWindow")
	for _, w := range topWindows() {
		if v, _ := call(hung, uintptr(w)); v == 0 || !onTaskbar(w) {
			continue
		}
		if playing() { // it may be the game
			return nil
		}
		var pid uint32
		windows.GetWindowThreadProcessId(w, &pid)
		path := pathOf(pid)
		if path == "" {
			continue
		}
		t := cmp.Or(c.title(path), strings.TrimSuffix(filepath.Base(path), filepath.Ext(path)))
		if !slices.Contains(l, t) {
			l = append(l, t)
		}
	}
	return l
}

/* ---------- how busy the disks are ---------- */

type diskMeter struct{ last [8]diskCount }

type diskCount struct { // as Windows gives it
	read, written, readTime, writeTime, idle int64
	reads, writes, queue, splits             uint32
	at                                       int64
	number                                   uint32
	name                                     [8]uint16
	_                                        uint32
}

// read gives how busy the busiest disk was since the last call, in percent.
func (m *diskMeter) read() (most float64) {
	const performance = 0x70020
	for i := range m.last {
		h, err := windows.CreateFile(u16(`\\.\PhysicalDrive`+string(rune('0'+i))), 0, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, nil, windows.OPEN_EXISTING, 0, 0)
		if err != nil {
			m.last[i] = diskCount{}
			continue
		}
		var c diskCount
		var n uint32
		err = windows.DeviceIoControl(h, performance, nil, 0, (*byte)(unsafe.Pointer(&c)), uint32(unsafe.Sizeof(c)), &n, nil)
		windows.CloseHandle(h)
		if err != nil {
			c = diskCount{}
		}
		was := m.last[i]
		m.last[i] = c
		took, moved := c.at-was.at, c.read+c.written-was.read-was.written
		if was.at == 0 || took <= 0 || moved < 1<<20 { // a disk that doesn't count its idle time would look busy
			continue
		}
		most = max(most, min(100, 100*(1-float64(c.idle-was.idle)/float64(took))))
	}
	return most
}

/* ---------- the page ---------- */

func forgetPastPlan(*hub, string) (q yes.Question, run func() error, err error) {
	return yes.Question{Title: "Forget what slowed the PC?", Yes: "Forget it", Grave: true, Lines: []string{"The list is emptied. Duskgrass goes on looking for new slow times"}}, andSetAside(func() error {
		spells.Lock()
		defer spells.Unlock()
		spells.Log, spells.since, spells.fresh = past.Log{}, time.Now(), false
		if apart != "" {
			return nil
		}
		if err := os.Remove(data(pastFile)); err != nil && !os.IsNotExist(err) {
			return errors.New("Windows did not let Duskgrass remove the list")
		}
		return nil
	}), nil
}

func pastRoutes(mux *http.ServeMux, hidden func(http.ResponseWriter) bool, give func(http.ResponseWriter, any, error)) {
	mux.HandleFunc("GET /earlier", func(w http.ResponseWriter, r *http.Request) {
		if hidden(w) {
			return
		}
		spells.Lock()
		since := spells.since
		if old := time.Now().Add(-past.Keeps); since.Before(old) {
			since = old
		}
		v := pastStore{since.UnixMilli(), spells.All()}
		spells.Unlock()
		give(w, v, nil)
	})
}
