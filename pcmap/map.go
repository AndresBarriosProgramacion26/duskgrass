//go:build windows

// Package pcmap is the live map of this PC. It reads only while the map is open.
package pcmap

import (
	"embed"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"runtime/debug"
	"sync"
	"time"

	"golang.org/x/sys/windows"
)

//go:embed web
var web embed.FS

// Slow holds what rarely changes; Fast is sent every tick.
type Slow struct {
	Machine  Machine   `json:"machine"`
	Volumes  []Volume  `json:"volumes"`
	Devices  []Device  `json:"devices"`
	Displays []Display `json:"displays"`
	Settings []Setting `json:"settings"`
	Startup  []Startup `json:"startup"`
	Services []Service `json:"services"`
	Library  []Item    `json:"library"`
	Extra    Extra     `json:"extra"`
}
type Fast struct {
	T       int64    `json:"t"`
	CPU     float64  `json:"cpu"`
	MHz     float64  `json:"mhz"`
	Cores   []Core   `json:"cores"`
	Mem     Mem      `json:"mem"`
	GPU     *GPU     `json:"gpu"`
	Disks   []Disk   `json:"disks"`
	Nets    []Net    `json:"nets"`
	Apps    []*App   `json:"apps"`
	Conns   []Conn   `json:"conns"`
	Listen  []Listen `json:"listen"`
	Audio   Audio    `json:"audio"`
	Sensors []Sensor `json:"sensors"`
	Self    uint64   `json:"self"` // memory of this collector
}

type collector struct {
	procs   procCollector
	cores   *coreCollector
	net     netCollector
	vols    volumeCollector
	gpu     *nvml
	pdh     *pdh
	audio   *audioCollector
	disks   []Disk
	mach    Machine
	lib     []Item
	base    float64
	owner   map[uint32]string
	devSeen time.Time
	devs    []Device
}

func newCollector() *collector {
	windows.CoInitializeEx(0, windows.COINIT_MULTITHREADED)
	c := &collector{cores: newCores(), gpu: newNVML(), pdh: newPDH(), audio: newAudio(), disks: physicalDisks(), mach: machine(), lib: library()}
	c.procs.cores = runtime.NumCPU()
	if v, ok := regInt(windows.HKEY_LOCAL_MACHINE, `HARDWARE\DESCRIPTION\System\CentralProcessor\0`, "~MHz"); ok {
		c.base = float64(v)
	}
	return c
}

func (c *collector) fast() Fast {
	f := Fast{T: time.Now().UnixMilli()}
	c.pdh.collect()
	f.CPU, f.Cores = c.cores.read()
	f.Mem = memory()
	f.GPU = c.gpu.read()
	c.pdh.disks(c.disks)
	f.Disks = append([]Disk{}, c.disks...)
	f.Nets = c.net.read()
	if c.pdh != nil {
		c.pdh.array(c.pdh.perf, func(_ string, v float64) { f.MHz = c.base * v / 100 })
	}
	use, mem := c.pdh.gpuByPid()
	f.Apps, c.owner = c.procs.apps(use, mem)
	f.Conns, f.Listen = connections(c.owner, f.Nets)
	f.Audio = c.audio.read(c.owner)
	f.Sensors = hwinfo()
	for _, a := range f.Apps {
		for _, p := range a.Pids {
			if p == uint32(os.Getpid()) {
				f.Self = a.Mem
			}
		}
	}
	return f
}

func (c *collector) slow() Slow {
	if time.Since(c.devSeen) > 9*time.Second {
		c.devs, c.mach.GPUs = devices()
		c.devSeen = time.Now()
	}
	ollama := false
	for _, id := range c.owner {
		ollama = ollama || id == "ollama"
	}
	return Slow{c.mach, c.vols.read(), c.devs, displays(), settings(), startup(), services(c.owner), c.lib, extra(ollama)}
}

/* ---------- one stream to one window ---------- */

type hub struct {
	mu        sync.Mutex
	subs      map[chan []byte]bool
	slow      []byte
	hidden    bool
	everSeen  bool
	leftAt    time.Time
	wake      chan struct{}
	startedAt time.Time
}

func (h *hub) send(name string, v any) {
	b, err := json.Marshal(v)
	if err != nil {
		return
	}
	msg := []byte("event: " + name + "\ndata: " + string(b) + "\n\n")
	h.mu.Lock()
	defer h.mu.Unlock()
	if name == "slow" {
		if string(msg) == string(h.slow) {
			return
		}
		h.slow = msg
	}
	for ch := range h.subs {
		select {
		case ch <- msg:
		default: // a stalled page misses a tick instead of building a queue
		}
	}
}
func (h *hub) watched() bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.subs) > 0 && !h.hidden
}

func (h *hub) run() {
	runtime.LockOSThread()
	c := newCollector()
	c.fast()
	tick := time.NewTicker(2 * time.Second)
	for n := 0; ; {
		if h.watched() {
			h.send("fast", c.fast())
			if n%5 == 0 {
				h.send("slow", c.slow())
			}
			if n++; n == 3 { // hand back what loading the drivers' libraries needed
				debug.FreeOSMemory()
				call(kernel32.NewProc("SetProcessWorkingSetSize"), uintptr(windows.CurrentProcess()), ^uintptr(0), ^uintptr(0))
			}
		}
		select {
		case <-tick.C:
		case <-h.wake:
		}
	}
}

var settingsURI = regexp.MustCompile(`^ms-settings:[a-z-]+$`)

// Handler serves the map. Who may ask is checked by the program around it. Nothing is read before the map is first opened.
func Handler() http.Handler {
	h := &hub{subs: map[chan []byte]bool{}, wake: make(chan struct{}, 1), startedAt: time.Now()}
	var once sync.Once
	mux := http.NewServeMux()
	page := func(name, typ string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			b, _ := web.ReadFile("web/" + name)
			w.Header().Set("Content-Type", typ)
			w.Write(b)
		}
	}
	mux.HandleFunc("GET /{$}", page("index.html", "text/html; charset=utf-8"))
	mux.HandleFunc("GET /app.js", page("app.js", "text/javascript; charset=utf-8"))
	mux.HandleFunc("GET /icon.png", page("icon.png", "image/png"))
	mux.HandleFunc("GET /events", func(w http.ResponseWriter, r *http.Request) {
		once.Do(func() { go h.run() })
		ch := make(chan []byte, 8)
		h.mu.Lock()
		h.subs[ch], h.everSeen, h.hidden = true, true, false
		if h.slow != nil {
			ch <- h.slow
		}
		h.mu.Unlock()
		defer func() {
			h.mu.Lock()
			delete(h.subs, ch)
			h.leftAt = time.Now()
			h.mu.Unlock()
		}()
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-store")
		fmt.Fprint(w, ": hello\n\n")
		http.NewResponseController(w).Flush()
		h.poke()
		for {
			select {
			case m := <-ch:
				if _, err := w.Write(m); err != nil {
					return
				}
				http.NewResponseController(w).Flush()
			case <-r.Context().Done():
				return
			}
		}
	})
	mux.HandleFunc("POST /hidden", func(w http.ResponseWriter, r *http.Request) {
		h.mu.Lock()
		h.hidden = r.URL.Query().Get("v") == "1"
		h.mu.Unlock()
		h.poke()
		if r.URL.Query().Get("v") == "1" {
			go debug.FreeOSMemory()
		}
	})
	mux.HandleFunc("GET /ls", func(w http.ResponseWriter, r *http.Request) {
		p, ok := cleanPath(r.URL.Query().Get("p"))
		if !ok {
			http.Error(w, "bad path", 400)
			return
		}
		es, ok := listFolder(p)
		if !ok {
			http.Error(w, "could not read", 502)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(es)
	})
	mux.HandleFunc("POST /open", func(w http.ResponseWriter, r *http.Request) {
		// Shows things in Explorer or Settings. Nothing here can run a program.
		q := r.URL.Query()
		if u := q.Get("uri"); settingsURI.MatchString(u) {
			windows.ShellExecute(0, u16("open"), u16(u), nil, nil, windows.SW_SHOWNORMAL)
			return
		}
		p, ok := cleanPath(q.Get("p"))
		if !ok {
			http.Error(w, "bad path", 400)
			return
		}
		if _, err := os.Stat(p); err != nil {
			http.Error(w, "not found", 404)
			return
		}
		c := exec.Command(filepath.Join(windowsDir(), "explorer.exe"))
		c.SysProcAttr = &windows.SysProcAttr{CmdLine: `explorer.exe /select,"` + p + `"`}
		if c.Start() == nil {
			go c.Wait()
		}
	})
	return mux
}
func (h *hub) poke() {
	select {
	case h.wake <- struct{}{}:
	default:
	}
}
