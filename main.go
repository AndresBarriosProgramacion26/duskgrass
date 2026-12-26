//go:build windows

// Duskgrass: an OS over Windows' core. This program serves the page to this PC only,
// reads what the page shows, and opens what is chosen on it.
package main

import (
	"crypto/rand"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"field/browse"
	"field/details"
	"field/fallback"
	"field/me"
	"field/names"
	"field/pcmap"
	"field/plug"
	"field/setup"
	"field/vitals"

	"golang.org/x/sys/windows"
)

//go:embed web
var web embed.FS

const (
	title = "Duskgrass"
)

// How long a build has: to run with its page before it counts as good (longer when it broke that day), to say it is ready
// before the guard stops it, and to get its page.
var proveAfter, proveAfterBreak, readyIn, pageIn = 10 * time.Minute, time.Hour, 150 * time.Second, 60 * time.Second

func readyEvent(pid int) string { return `Local\DuskgrassReady` + strconv.Itoa(pid) }

var apart string // set for a test that runs beside the real one: names and web view of its own

func quitEvent() string { return `Local\FieldQuit` + apart }
func showEvent() string { return `Local\FieldShow` + apart }
func oneOnly() string   { return `Local\FieldWallpaper` + apart }

/* ---------- one stream to one page ---------- */

type hub struct {
	lookOnce sync.Once // for look, the lookup of missing details
	look     *details.Service

	mu        sync.Mutex
	toShow    string // a file to show as soon as a page is there
	subs      map[*sub]bool
	last      map[string][]byte
	open      bool // the page shows readings, not only the calm view
	set       settings
	trial     bool
	measure   bool // only when started for testing
	everSeen  bool
	mains     int  // the pages over the grass that listen now; the bar is not one
	mainSeen  bool // one has listened
	barSeen   bool // the bar's page has listened
	given     int
	leftAt    time.Time
	startedAt time.Time
	plugged   http.Handler // where AIs plug in
	aiHub     *plug.Hub    // who is let in there
	wake      chan struct{}
	quit      chan struct{}
	once      sync.Once
}

func (h *hub) send(name string, v any) {
	b, err := json.Marshal(v)
	if err != nil {
		return
	}
	msg := []byte("event: " + name + "\ndata: " + string(b) + "\n\n")
	h.mu.Lock()
	defer h.mu.Unlock()
	if name != "pc" && name != "box" && name != "heard" && name != "page" && name != "programs" && name != "steps" && name != "back" && name != "leaving" && name != "flash" && name != "did" && name != "keeptest" { // these are sent when they change, and to every new page
		if string(msg) == string(h.last[name]) {
			return
		}
		h.last[name] = msg
	}
	for s := range h.subs {
		s.put(name, msg)
	}
}

// sub is one page that listens. A slow page skips older readings of a kind, but always gets the newest one.
type sub struct {
	next  map[string][]byte
	ready chan struct{}
}

func (s *sub) put(name string, msg []byte) { // the hub is locked
	s.next[name] = msg
	select {
	case s.ready <- struct{}{}:
	default:
	}
}
func (h *hub) poke() {
	select {
	case h.wake <- struct{}{}:
	default:
	}
}

// run reads quickly while the page shows readings, and hardly at all while it is calm.
func (h *hub) run() {
	name, _ := windows.ComputerName()
	boot := time.Now().Add(-windows.DurationSinceBoot()).Truncate(time.Minute).UnixMilli()
	var cpu cpuMeter
	var gpu *nvml
	var ds []Drive
	var gs []Game
	var drivesAt, gamesAt, privacyAt time.Time
	var pv *Privacy
	for {
		h.mu.Lock()
		open, set := h.open, h.set
		h.mu.Unlock()
		if ds == nil || open && time.Since(drivesAt) > time.Minute || time.Since(drivesAt) > 30*time.Minute {
			ds, drivesAt = drives(), time.Now()
		}
		if gs == nil || open && time.Since(gamesAt) > time.Minute {
			gs, gamesAt = games(), time.Now()
		}
		if open && time.Since(privacyAt) > 20*time.Second {
			_, s := privacy()
			pv, privacyAt = &s, time.Now()
		}
		cloud := cloudDrive(ds)
		names, _ := appCommands()
		var places []browse.Place
		if !set.Hide {
			places = browse.Places(data("browser-tabs.json"), data("browser-favourites.json"), data("browser-history.json"))
		}
		h.send("state", State{Places: places, Name: name, Boot: boot, Hide: set.Hide, Trial: h.trial, Day: flows().Day(withCalendars(day(cloud)), time.Now(), cameUp()...), Brief: briefFile(cloud) != "", Modes: modes(), Apps: names, Games: gs, Drive: cloud, Network: network().counts(), Privacy: pv,
			Notes: notesFolder(cloud) != "", Warmup: exists(beside("modes", "ModeExtras.exe")) && !exists(beside("modes", "dry-run.flag")), Capture: exists(beside("capture", "Capture.exe")),
			Options: options(set), First: firstDay(), Devices: exists(devicesExe()), Web: true, Sound: sound(), Areas: areaNames(), Talk: talkers(), Taken: keysTaken()})
		wait := 30 * time.Second
		if open {
			if gpu == nil {
				gpu = newNVML()
			}
			p := PC{CPU: cpu.read(), GPU: gpu.read(), Drives: []Drive{}}
			p.Used, p.Total = memory()
			for _, d := range ds {
				if !d.cloud {
					p.Drives = append(p.Drives, d)
				}
			}
			h.send("pc", p)
			wait = 2 * time.Second
		} else {
			if gpu != nil {
				gpu.close()
				gpu = nil
			}
			cpu.read() // so the first number after opening covers the time since now
			debug.FreeOSMemory()
		}
		select {
		case <-time.After(wait):
		case <-h.wake:
		}
	}
}

// frontMoved says that another window came to the front.
var frontMoved = make(chan struct{}, 1)

// watch keeps the list of open windows and the sound current for the page and the bar.
func (h *hub) watch() {
	go func() { // on its own, so that a slow sound device never holds up the windows
		for ; ; time.Sleep(2800 * time.Millisecond) {
			if h.listing() {
				h.send("sound", sound())
				h.send("signs", signsNow())
			}
		}
	}()
	for i := 0; ; i++ {
		switched := false
		select { // at once when another window comes to the front, so the bar answers a switch as it happens
		case <-time.After(700 * time.Millisecond):
		case <-frontMoved:
			switched = true
		}
		if h.listing() {
			began := time.Now()
			l := openWindows()
			h.send("windows", l)
			if switched {
				vitals.Took("bar.switch", time.Since(began))
			}
			if i%43 == 0 { // twice a minute
				keepPlaces(l)
			}
		}
	}
}

// saveAndStand keeps a switch that only acts where Duskgrass is the desktop. Turned on in a window copy, it hands over to
// that copy at once, the one a sign-in would start, so that nobody has to sign in again to see it work.
func (h *hub) saveAndStand(s settings, on bool) error {
	if err := s.save(); err != nil || !on || !h.trial || h.measure {
		return err
	}
	g, err := os.Executable()
	if err == nil {
		args := []string{"--wallpaper", "--again", "--show"}
		if apart != "" {
			args = append(args, "--apart")
		}
		err = exec.Command(g, args...).Start()
	}
	if err != nil {
		return errors.New("It could not start now. Sign in to Windows again to get it")
	}
	h.once.Do(func() { close(h.quit) }) // the new one waits for this one to leave
	return nil
}

func (h *hub) listing() bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.open || h.set.Bar && !h.trial
}

func handler(h *hub, key string) http.Handler {
	mux := http.NewServeMux()
	types := map[string]string{".html": "text/html; charset=utf-8", ".js": "text/javascript; charset=utf-8", ".css": "text/css; charset=utf-8", ".jpg": "image/jpeg", ".woff2": "font/woff2"}
	mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimPrefix(r.URL.Path, "/")
		if name == "" {
			name = "index.html"
		}
		b, err := web.ReadFile("web/" + name)
		if err != nil {
			http.Error(w, "not found", 404)
			return
		}
		w.Header().Set("Content-Type", types[filepath.Ext(name)])
		w.Write(b)
	})
	mux.HandleFunc("GET /favicon.ico", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) })
	mux.HandleFunc("GET /events", func(w http.ResponseWriter, r *http.Request) {
		s := &sub{map[string][]byte{}, make(chan struct{}, 1)}
		h.mu.Lock()
		h.subs[s], h.everSeen = true, true
		bar := r.URL.Query().Has("bar")
		if !bar {
			h.open, h.mainSeen = false, true
			h.mains++
		} else {
			h.barSeen = true
		}
		for name, m := range h.last {
			s.put(name, m)
		}
		if !bar && h.toShow != "" { // a file opened before there was a page
			b, _ := json.Marshal("file " + h.toShow)
			s.put("page", []byte("event: page\ndata: "+string(b)+"\n\n"))
			h.toShow = ""
		}
		h.mu.Unlock()
		defer func() {
			h.mu.Lock()
			delete(h.subs, s)
			if !bar {
				h.mains--
				h.leftAt = time.Now()
			}
			h.mu.Unlock()
		}()
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-store")
		fmt.Fprint(w, ": hello\n\n")
		http.NewResponseController(w).Flush()
		for {
			select {
			case <-s.ready:
				h.mu.Lock()
				now := s.next
				s.next = map[string][]byte{}
				h.mu.Unlock()
				for _, m := range now {
					if _, err := w.Write(m); err != nil {
						return
					}
				}
				http.NewResponseController(w).Flush()
			case <-r.Context().Done():
				return
			}
		}
	})
	mux.HandleFunc("GET /network", func(w http.ResponseWriter, r *http.Request) {
		h.mu.Lock()
		hide := h.set.Hide
		h.mu.Unlock()
		n := network()
		if hide || n == nil {
			http.Error(w, "nothing to show", 404)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		json.NewEncoder(w).Encode(n)
	})
	pc := http.StripPrefix("/map", pcmap.Handler())
	theMap := func(w http.ResponseWriter, r *http.Request) {
		h.mu.Lock()
		hide := h.set.Hide
		h.mu.Unlock()
		if hide { // the map names programs, files and places
			http.Error(w, "nothing to show", 404)
			return
		}
		pc.ServeHTTP(w, r)
	}
	mux.HandleFunc("GET /map/", theMap)
	mux.HandleFunc("POST /map/", theMap)
	mux.HandleFunc("GET /devices", func(w http.ResponseWriter, r *http.Request) {
		l, err := listDevices()
		if err != nil {
			http.Error(w, err.Error(), 502)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		json.NewEncoder(w).Encode(l)
	})
	mux.HandleFunc("POST /device", func(w http.ResponseWriter, r *http.Request) {
		var b struct {
			ID    string          `json:"id"`
			Value json.RawMessage `json:"value"`
		}
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&b) != nil {
			http.Error(w, "bad request", 400)
			return
		}
		c, err := setDevice(b.ID, b.Value)
		if err != nil {
			http.Error(w, err.Error(), 422)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(c)
	})
	mux.HandleFunc("GET /binds", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		json.NewEncoder(w).Encode(appKeys.View())
	})
	mux.HandleFunc("GET /privacy", func(w http.ResponseWriter, r *http.Request) {
		checks, _ := privacy()
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		json.NewEncoder(w).Encode(checks)
	})
	if h.measure {
		mux.HandleFunc("GET /memory", func(w http.ResponseWriter, r *http.Request) {
			var m runtime.MemStats
			runtime.ReadMemStats(&m)
			json.NewEncoder(w).Encode(map[string]any{"goSys": m.Sys >> 10, "heapSys": m.HeapSys >> 10, "heapReleased": m.HeapReleased >> 10, "heapInuse": m.HeapInuse >> 10, "stacks": m.StackSys >> 10, "gcSys": m.GCSys >> 10, "other": (m.OtherSys + m.MSpanSys + m.MCacheSys + m.BuckHashSys) >> 10, "goroutines": runtime.NumGoroutine()})
		})
	}
	post := func(path string, f func(b body) error) {
		mux.HandleFunc("POST "+path, func(w http.ResponseWriter, r *http.Request) {
			var b body
			if json.NewDecoder(http.MaxBytesReader(w, r.Body, 65536)).Decode(&b) != nil {
				http.Error(w, "bad request", 400)
				return
			}
			if err := f(b); err != nil {
				http.Error(w, err.Error(), 422)
			}
		})
	}
	hidden := func(w http.ResponseWriter) bool {
		h.mu.Lock()
		defer h.mu.Unlock()
		if h.set.Hide {
			http.Error(w, "Details are hidden", 404)
		}
		return h.set.Hide
	}
	mux.HandleFunc("GET /lists", func(w http.ResponseWriter, r *http.Request) { // the names only, so that the box knows them
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(h.listNames())
	})
	mux.HandleFunc("GET /links", func(w http.ResponseWriter, r *http.Request) {
		l := links()
		h.mu.Lock()
		if h.set.Hide { // a network's name can say where the person is
			l.Wifi = nil
		}
		h.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		json.NewEncoder(w).Encode(l)
	})
	mux.HandleFunc("GET /brief", func(w http.ResponseWriter, r *http.Request) {
		if hidden(w) {
			return
		}
		f := briefFile(cloudDrive(drives()))
		if f == "" {
			http.Error(w, "No brief has arrived yet", 404)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		json.NewEncoder(w).Encode(map[string]string{"day": briefDay(f), "text": string(small(f))})
	})
	mux.HandleFunc("GET /files", func(w http.ResponseWriter, r *http.Request) {
		if hidden(w) {
			return
		}
		f, err := listFolder(r.URL.Query().Get("dir"))
		if err != nil {
			http.Error(w, err.Error(), 422)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		json.NewEncoder(w).Encode(f)
	})
	mux.HandleFunc("POST /files", func(w http.ResponseWriter, r *http.Request) {
		if hidden(w) {
			return
		}
		var j fileJob
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&j) != nil {
			http.Error(w, "bad request", 400)
			return
		}
		id, err := j.do()
		if err != nil {
			if id != 0 { // a part of it was done, and that part can be taken back
				w.Header().Set("X-Undo", strconv.Itoa(id))
			}
			http.Error(w, err.Error(), 422)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]int{"undo": id})
	})
	give := func(w http.ResponseWriter, v any, err error) {
		if err != nil {
			http.Error(w, err.Error(), 422)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		json.NewEncoder(w).Encode(v)
	}
	mux.HandleFunc("POST /drag", func(w http.ResponseWriter, r *http.Request) {
		if hidden(w) {
			return
		}
		var j fileJob
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&j) != nil {
			http.Error(w, "bad request", 400)
			return
		}
		dir, err := folderPath(j.Dir)
		var paths []string
		if err == nil {
			paths, err = pathsIn(dir, j.Names)
		}
		if err == nil {
			err = dragOut(paths)
		}
		if err != nil {
			http.Error(w, err.Error(), 422)
		}
	})
	mux.HandleFunc("POST /eject", func(w http.ResponseWriter, r *http.Request) {
		if hidden(w) {
			return
		}
		var j fileJob
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&j) != nil {
			http.Error(w, "bad request", 400)
			return
		}
		if err := eject(j.Dir); err != nil {
			http.Error(w, err.Error(), 422)
		}
	})
	mux.HandleFunc("GET /trayicon", func(w http.ResponseWriter, r *http.Request) {
		b := tray.picture(r.URL.Query().Get("id"))
		if b == nil {
			http.Error(w, "gone", 404)
			return
		}
		w.Header().Set("Content-Type", "image/png")
		w.Header().Set("Cache-Control", "no-store")
		w.Write(b)
	})
	mux.HandleFunc("POST /away/", func(w http.ResponseWriter, r *http.Request) {
		var b struct {
			Name  string   `json:"name"`
			ID    string   `json:"id"`
			Names []string `json:"names"`
		}
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&b) != nil {
			http.Error(w, errUnknown.Error(), 400)
			return
		}
		switch r.URL.Path {
		case "/away/plan":
			v, err := h.planAway(r.Context(), b.Name)
			give(w, v, err)
		case "/away/do":
			v, err := h.putAway(b.ID, b.Names)
			give(w, v, err)
		case "/away/undo":
			v, err := h.bringBack()
			give(w, v, err)
		default:
			http.NotFound(w, r)
		}
	})
	mux.HandleFunc("GET /apps", func(w http.ResponseWriter, r *http.Request) { give(w, installedNames(), nil) })
	mux.HandleFunc("GET /find", func(w http.ResponseWriter, r *http.Request) {
		if q := r.URL.Query().Get("q"); !hidden(w) {
			q = q[:min(200, len(q))]
			l, whole := []names.File(nil), false
			if r.URL.Query().Has("all") {
				l, whole = finder.Everywhere(searchRoots(), wholeDrives(), q, 200)
			} else {
				l, whole = finder.Search(searchRoots(), q, 6)
			}
			give(w, map[string]any{"files": l, "whole": whole}, nil)
		}
	})
	mux.HandleFunc("GET /inside", func(w http.ResponseWriter, r *http.Request) {
		if hidden(w) {
			insideFiles.End()
			return
		}
		q := r.URL.Query().Get("q")
		give(w, insideFiles.Ask(q[:min(200, len(q))], insideSource()), nil)
	})
	mux.HandleFunc("GET /card", func(w http.ResponseWriter, r *http.Request) {
		if !hidden(w) {
			c, err := h.card(r.URL.Query().Get("area"))
			give(w, c, err)
		}
	})
	mux.HandleFunc("GET /page", func(w http.ResponseWriter, r *http.Request) {
		if hidden(w) {
			return
		}
		p := me.Open(notesFolder(cloudDrive(drives())), profile().Area(r.URL.Query().Get("area")), r.URL.Query().Get("id"))
		if p == nil {
			http.Error(w, "That page is not there any more", 422)
			return
		}
		give(w, map[string]any{"page": p, "text": p.Text}, nil)
	})
	mux.HandleFunc("POST /asknotes", func(w http.ResponseWriter, r *http.Request) {
		if hidden(w) {
			return
		}
		var b body
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&b) != nil {
			http.Error(w, "bad request", 400)
			return
		}
		a, err := h.askNotes(r.Context(), b.What, b.Name)
		give(w, a, err)
	})
	h.flowRoutes(mux, hidden, give)
	h.claudeRoutes(mux, hidden, give)
	h.missedRoutes(mux, hidden, give)
	h.keptRoutes(mux, hidden, give)
	h.detailRoutes(mux, hidden, give)
	h.libraryRoutes(mux, hidden, give)
	h.aiSeenRoutes(mux, hidden, give)
	h.healthRoutes(mux)
	h.reportRoutes(mux, give)
	h.learnRoutes(mux, hidden, give)
	h.lessonRoutes(mux)
	h.aiRoutes(mux, hidden, give)
	h.stepRoutes(mux, give)
	serverRoutes(mux, hidden, give)
	h.hostingRoutes(mux, hidden, give)
	h.knowledgeRoutes(mux, hidden, give)
	mux.HandleFunc("POST /ask", func(w http.ResponseWriter, r *http.Request) {
		var b body
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&b) != nil {
			http.Error(w, "bad request", 400)
			return
		}
		a, err := h.ask(r.Context(), b.Name, b.From == "")
		h.keepMissed(b.Name, a, err)
		if err != nil && r.Context().Err() != nil {
			noteCheck("stop") // the person pressed Stop while the AI was still working on it
		}
		if err != nil {
			http.Error(w, err.Error(), 422)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(a)
	})
	post("/look", func(b body) error {
		h.mu.Lock()
		h.open = b.Open
		h.mu.Unlock()
		h.poke()
		return nil
	})
	post("/hide", func(b body) error {
		h.mu.Lock()
		h.set.Hide = b.Hide
		lately.Forget()
		forgetMap()
		forgetRan()
		if b.Hide {
			go forgetSheet()
		}
		forgetPanel()
		s := h.set
		h.mu.Unlock()
		h.poke()
		return s.save()
	})
	post("/set", func(b body) error {
		if b.What == "bar" {
			h.mu.Lock()
			h.set.Bar = b.Name == "on"
			s := h.set
			h.mu.Unlock()
			if !s.Bar {
				ask(wmBarOff)
			} else {
				ask(wmBarOn)
			}
			h.poke()
			return h.saveAndStand(s, s.Bar)
		}
		if b.What == "tray" {
			h.mu.Lock()
			h.set.Tray = b.Name == "on"
			s := h.set
			h.mu.Unlock()
			withTray.Store(s.Tray)
			if s.Tray {
				tray.open(h.send)
			} else {
				tray.close()
			}
			return s.save()
		}
		if b.What == "share-usage" {
			return h.setSharing(b.Name == "on")
		}
		if b.What == "plain" {
			h.mu.Lock()
			h.set.Plain = b.Name == "on"
			s := h.set
			h.mu.Unlock()
			h.poke()
			return s.save()
		}
		if k, ok := keptBy(b.What); ok {
			return h.keep(k, b.Name == "on")
		}
		if b.What == "updates" {
			h.mu.Lock()
			h.set.NoUpdates = b.Name != "on"
			s := h.set
			h.mu.Unlock()
			if s.NoUpdates {
				newRelease.Store("")
			}
			h.poke()
			return s.save()
		}
		if b.What == "release" {
			return open(releasePage())
		}
		if b.What == "details" {
			return h.setDetails(b.Name == "on")
		}
		if b.What == "offers" {
			h.mu.Lock()
			h.set.NoOffers = b.Name != "on"
			s := h.set
			h.mu.Unlock()
			h.poke()
			return s.save()
		}
		if b.What == "binds" {
			err := appKeys.SetOn(b.Name == "on")
			ask(wmFront)
			return err
		}
		if b.What == "startKey" {
			h.mu.Lock()
			h.set.StartKey = b.Name == "on"
			s := h.set
			h.mu.Unlock()
			keepStart.Store(!s.StartKey)
			h.poke()
			return h.saveAndStand(s, s.StartKey)
		}
		err := setOption(b.What, b.Name)
		h.poke()
		return err
	})
	mux.HandleFunc("POST /note", func(w http.ResponseWriter, r *http.Request) {
		var n struct {
			Text    string `json:"text"`
			Picture []byte `json:"picture"` // PNG
			Here    bool   `json:"here"`
		}
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 40<<20)).Decode(&n) != nil || n.Picture != nil && !strings.HasPrefix(string(n.Picture), "\x89PNG\r\n") {
			http.Error(w, "That is too large to save", 400)
			return
		}
		if err := saveNote(n.Text, n.Picture, n.Here); err != nil {
			http.Error(w, err.Error(), 422)
		}
	})
	h.partRoutes(mux, hidden, give)
	h.putBackRoutes(mux, hidden, give)
	post("/do", func(b body) error {
		if b.What == "away" {
			ask(wmAway)
			return nil
		}
		if b.What == "close" && h.trial {
			h.once.Do(func() { close(h.quit) })
			return nil
		}
		err := h.do(b.What, b.Name)
		if err == nil && h.trial && !needsYes(b.What) {
			go stepAside()
		}
		return err
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/mcp" && h.plugged != nil { // AIs have their own key and their own checks
			h.plugged.ServeHTTP(w, r)
			return
		}
		// Only this PC, only under this address, only with this run's key.
		host, _, _ := net.SplitHostPort(r.Host)
		ck, _ := r.Cookie("k")
		inURL := (r.URL.Path == "/" || r.URL.Path == "/bar.html" || r.URL.Path == "/wheel.html") && r.URL.Query().Get("k") == key
		if host != "127.0.0.1" || !inURL && (ck == nil || ck.Value != key) || r.Method == "POST" && r.Header.Get("X-Field") == "" {
			http.Error(w, "forbidden", 403)
			return
		}
		if inURL {
			http.SetCookie(w, &http.Cookie{Name: "k", Value: key, HttpOnly: true, SameSite: http.SameSiteStrictMode, Path: "/"})
		}
		w.Header().Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; frame-ancestors 'self'")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		mux.ServeHTTP(w, r)
	})
}

type body struct {
	Open bool   `json:"open"`
	Hide bool   `json:"hide"`
	What string `json:"what"`
	Name string `json:"name"`
	From string `json:"from"` // "panel": the words are a button or form an AI drew, not the person's own
}

/* ---------- start and stop ---------- */

// stepAside lets what was just opened be seen, because it lies under the windows.
func stepAside() {
	time.Sleep(700 * time.Millisecond)
	if w := window(); w != 0 {
		call(user32.NewProc("ShowWindow"), uintptr(w), swMinimise)
	}
}

// bringForward puts the new window in front: Windows leaves it behind when the program that opened Duskgrass was not in front itself.
func bringForward() {
	front := func(w windows.HWND) bool { return windows.GetForegroundWindow() == w }
	for i := 0; i < 60; i++ {
		time.Sleep(250 * time.Millisecond)
		w := window()
		if w == 0 {
			continue
		}
		time.Sleep(500 * time.Millisecond) // it usually comes forward by itself
		if !front(w) {
			call(user32.NewProc("SetForegroundWindow"), uintptr(w))
			time.Sleep(200 * time.Millisecond)
		}
		if !front(w) { // minimising and restoring brought it forward when asking did not
			call(user32.NewProc("ShowWindow"), uintptr(w), swMinimise)
			call(user32.NewProc("ShowWindow"), uintptr(w), swRestore)
			call(user32.NewProc("SetForegroundWindow"), uintptr(w))
		}
		return
	}
}

func fail(msg string) {
	faultSaid(msg)
	faulted()
	windows.MessageBox(0, u16(msg), u16(title), windows.MB_ICONERROR)
	os.Exit(noReturn)
}

var revive bool // the guard starts Duskgrass again when it breaks

func main() {
	runtime.GOMAXPROCS(2) // it has little to do, and every extra worker keeps memory of its own
	debug.SetGCPercent(40)
	debug.SetMemoryLimit(48 << 20)
	urlFile, extra, behind, again, show := "", []string{}, false, false, false
	if slices.Contains(os.Args[1:], "--apart") {
		apart = "Test"
	}
	signin := slices.Contains(os.Args[1:], "--signin")
	if exe, err := os.Executable(); err == nil && len(os.Args) == 1 && setup.Download(exe) {
		offerInstall()
		return
	}
	opening := "" // a file opened from Windows
	of := ""
	revive = apart == "" || slices.Contains(os.Args[1:], "--revive")
	for _, a := range os.Args[1:] {
		if v, ok := strings.CutPrefix(a, "--serve="); ok { // no window, the address goes to a file, for testing
			urlFile = v
		}
		if v, ok := strings.CutPrefix(a, "--open="); ok {
			opening = v
		}
		if v, ok := strings.CutPrefix(a, "--mcp="); ok { // an AI starts this to plug in
			bridge(v)
			return
		}
		if v, ok := strings.CutPrefix(a, "--of="); ok { // whom a guard stands for
			of = v
		}
		if v, ok := strings.CutPrefix(a, "--guard="); ok {
			guard(v, of)
			return
		}
		if v, ok := strings.CutPrefix(a, "--lighten="); ok { // started by lighter.go with more rights: it changes that and ends
			os.Exit(int(lighten(v)))
		}
		if a == "--all-back" { // before Duskgrass is removed
			if err := allBack(); err != nil {
				os.Exit(1)
			}
			return
		}
		link, linked := strings.CutPrefix(a, "--browse-open=") // a web link opened from another program
		if a == "--browse" || a == "--browse-try" || linked {  // the browser screen, on its own
			if err := browseScreen(a == "--browse-try", link); err != nil {
				fail(err.Error())
			}
			return
		}
		if a == "--quit" { // asks the running one to stop
			if e, err := windows.OpenEvent(windows.EVENT_MODIFY_STATE, false, u16(quitEvent())); err == nil {
				windows.SetEvent(e)
			} else {
				returnTaskbar() // none runs: if all were ended at once, nothing has brought the taskbar back yet
			}
			return
		}
		if a == "--install" || a == "--uninstall" {
			setUp(a == "--uninstall", slices.Contains(os.Args[1:], "--quiet"))
			return
		}
		if a == "--setup" { // put in place for good: with the bar, and from sign-in. Both can be turned off in Settings
			s := readSettings()
			s.Bar = true
			if err := s.save(); err != nil {
				fail("The settings could not be saved: " + err.Error())
			}
			if err := setOption("start", "on"); err != nil {
				fail(err.Error())
			}
		}
		show = show || a == "--show"                         // over the open windows at first, so the person sees it
		again = again || a == "--again"                      // started by the one before it, which is about to leave
		behind = behind || a == "--wallpaper"                // behind the desktop icons instead of in a window
		if v, ok := strings.CutPrefix(a, "--browser="); ok { // more switches for the web view, for testing
			extra = strings.Fields(v)
		}
	}
	if urlFile == "" {
		m, err := windows.CreateMutex(nil, false, u16(oneOnly()))
		for i := 0; err == windows.ERROR_ALREADY_EXISTS && again && i < 50; i++ {
			windows.CloseHandle(m)
			time.Sleep(200 * time.Millisecond)
			m, err = windows.CreateMutex(nil, false, u16(oneOnly()))
		}
		if err == windows.ERROR_ALREADY_EXISTS && signin { // already there
			return
		}
		if err == windows.ERROR_ALREADY_EXISTS {
			call(user32.NewProc("AllowSetForegroundWindow"), ^uintptr(0))
			if opening != "" {
				if p, err := filepath.Abs(opening); err != nil || !handOver(p) {
					openWith(opening) // an older Duskgrass is running
					return
				}
			}
			if e, err := windows.OpenEvent(windows.EVENT_MODIFY_STATE, false, u16(showEvent())); err == nil && (!behind || show) { // it lies behind the icons: bring it over
				windows.SetEvent(e)
			} else if w := window(); w != 0 {
				call(user32.NewProc("ShowWindow"), uintptr(w), swRestore)
				call(user32.NewProc("SetForegroundWindow"), uintptr(w))
			}
			return
		}
		defer windows.CloseHandle(m)
		restoreWaiting()
		if apart == "" {
			takeOverStart()
		}
	} else {
		restoreWaiting()
	}
	if behind && urlFile == "" {
		startGuard() // early, so that a build which fails on the way up is seen too; the bar asks again and says if it can't
		faultAt("start")
	}
	ln, err := listenHere(apart == "" && urlFile == "")
	if err != nil {
		fail("Could not start: " + err.Error())
	}
	kb := make([]byte, 24)
	rand.Read(kb)
	key := hex.EncodeToString(kb)
	h := &hub{last: map[string][]byte{}, subs: map[*sub]bool{}, wake: make(chan struct{}, 1), quit: make(chan struct{}), startedAt: time.Now(), set: readSettings(), trial: !behind, measure: urlFile != ""}
	if apart != "" { // a test tries both, whatever the person has chosen
		h.set.Bar, h.set.StartKey = true, true
		appKeys = openKeys("binds-test.json")
	}
	h.startParts()
	withTray.Store(h.set.Tray)
	keepStart.Store(!h.set.StartKey)
	showWords = func(words string) { h.send("flash", words) }
	go noted("state", h.run)
	go noted("notices", h.watchNotices)
	go restarted("version", "Looking for a newer Duskgrass", h.lookForVersion)
	go h.lookForChanges() // once a start, so a later "what changed?" has something to compare with
	go noted("seconds", func() { h.everyFewSeconds(urlFile == "") })
	h.startClaude()
	if urlFile == "" || slices.Contains(os.Args[1:], "--windows") { // a test may want the open windows too
		go noted("windows", h.watch)
	}
	if urlFile == "" {
		go noted("listen", h.listen)
		if apart == "" { // a test copy must not dim the screen
			go restarted("winddown", "The evening wind-down", windDown)
		}
	}
	pk := make([]byte, 24)
	rand.Read(pk)
	plugKey := hex.EncodeToString(pk)
	h.aiHub = h.plugHub()
	h.plugged = h.aiHub.Handler(plugKey)
	go http.Serve(ln, handler(h, key))
	if b, err := json.Marshal(plug.Address{URL: "http://" + ln.Addr().String() + "/mcp", Key: plugKey}); err == nil && urlFile == "" {
		os.MkdirAll(filepath.Dir(plugFile()), 0o700)
		os.WriteFile(plugFile(), b, 0o600) // a failure only means no AI can plug in this time
	}
	url := faultURL("http://" + ln.Addr().String() + "/?k=" + key)
	if urlFile != "" {
		os.WriteFile(urlFile, []byte(url), 0o600)
	} else {
		go func() {
			if err := openWindow(url, extra, behind, h.set.Bar, signin, h.poke, h.send); err != nil {
				fail("Could not open the window: " + err.Error())
			}
			select {
			case <-h.quit:
			default:
				if behind { // Explorer restarted and took the window with it
					exec.Command(os.Args[0], append(slices.DeleteFunc(slices.Clone(os.Args[1:]), func(a string) bool {
						return a == "--show" || a == "--setup" || a == "--signin" || strings.HasPrefix(a, "--open=")
					}), "--again")...).Start()
				}
			}
			h.once.Do(func() { close(h.quit) })
		}()
		if behind {
			if apart == "" {
				startCapture()
			}
			if show || signin {
				go func() {
					for i := 0; i < 150; i++ { // until the page is there
						time.Sleep(200 * time.Millisecond)
						h.mu.Lock()
						seen := h.everSeen
						h.mu.Unlock()
						if seen {
							time.Sleep(700 * time.Millisecond)
							if signin {
								ask(wmSettle)
								return
							}
							mayTakeFront()
							ask(wmShow)
							return
						}
					}
				}()
			}
		} else {
			go bringForward()
		}
	}
	if e, err := windows.CreateEvent(nil, 0, 0, u16(quitEvent())); err == nil {
		go func() {
			windows.WaitForSingleObject(e, windows.INFINITE)
			h.once.Do(func() { close(h.quit) })
		}()
	}
	if e, err := windows.CreateEvent(nil, 0, 0, u16(showEvent())); e != 0 && err == nil {
		go func() {
			for {
				windows.WaitForSingleObject(e, windows.INFINITE)
				if behind {
					ask(wmShow)
				} else if w := window(); w != 0 { // the window copy: up from the taskbar, if it was put down
					if v, _ := call(user32.NewProc("IsIconic"), uintptr(w)); v != 0 {
						call(user32.NewProc("ShowWindow"), uintptr(w), swRestore)
					}
					call(user32.NewProc("SetForegroundWindow"), uintptr(w))
				}
			}
		}()
	}
	if e, err := windows.CreateEvent(nil, 0, 0, u16(openFileEvent())); err == nil {
		go func() {
			for {
				windows.WaitForSingleObject(e, windows.INFINITE)
				h.showOutside(takeOver())
			}
		}()
	}
	if opening != "" {
		h.showOutside(opening)
	}
	tick := time.NewTicker(time.Second)
	beats := 0
	kept := apart != "" || urlFile != "" || !behind // only the real one in daily use is worth keeping
	ready := false
	barDue := behind && h.set.Bar // one turned on later is not judged: its page has had no time to come
	faultAt("hang")
	for {
		select {
		case <-h.quit:
			claudeJobs().StopAll()
			stopBehind()
			stopHosting()
			leaveQuiet()
			leavePast()
			myYear().Save(time.Now())
			h.saveHealth()
			time.Sleep(150 * time.Millisecond) // let the page get its answer
			if urlFile == "" {
				ask(wmClose)
				time.Sleep(300 * time.Millisecond)
			}
			return
		case <-tick.C:
			h.mu.Lock()
			// the bar's page alone does not make a build work: only the page over the grass counts.
			// A bar that was asked for and never came counts against a build too.
			noBar := barDue && h.set.Bar && !h.barSeen
			gone := !h.mainSeen && time.Since(h.startedAt) > pageIn || h.mainSeen && h.mains == 0 && time.Since(h.leftAt) > 4*time.Second
			there, seen, up := h.mains > 0 && !noBar, h.mainSeen, time.Since(h.startedAt)
			h.mu.Unlock()
			if seen && !ready { // the guard stops a build that never gets this far
				ready = true
				if e, err := windows.CreateEvent(nil, 1, 0, u16(readyEvent(os.Getpid()))); e != 0 && (err == nil || err == windows.ERROR_ALREADY_EXISTS) {
					windows.SetEvent(e)
				}
				faultAt("page")
				vitals.Took("start.page", time.Since(h.startedAt))
				if g, err := os.Executable(); err == nil && fallback.Broke(g, breaksFile(), time.Now()) {
					vitals.Failed("broke") // this start follows one that broke
				}
			}
			if beats++; beats%60 == 0 {
				h.saveHealth()
				go h.shareWeekly()
			}
			if there && !kept && up > proveAfter {
				if g, err := os.Executable(); err == nil && (up > proveAfterBreak || !fallback.Broke(g, breaksFile(), time.Now())) {
					kept = true
					go fallback.Keep(g) // a failure leaves the earlier good copy
				}
			}
			if noBar && up > pageIn && !gone {
				if g, err := os.Executable(); err == nil && fallback.Other(g) {
					vitals.Failed("bar.missing")
					gone = true
				}
			}
			if gone {
				if behind { // the page broke, not the person's wish
					os.Exit(4)
				}
				return
			}
		}
	}
}

// listenHere takes the same local port as last time where it can. A page's own storage belongs to its address, port
// and all, so with a new port at every start the page forgot what it had been shown, such as the first day's words.
func listenHere(remember bool) (net.Listener, error) {
	if remember {
		if n, err := strconv.Atoi(strings.TrimSpace(string(small(data("port"))))); err == nil && n > 1023 && n < 65536 {
			if ln, err := net.Listen("tcp4", "127.0.0.1:"+strconv.Itoa(n)); err == nil {
				return ln, nil
			}
		}
	}
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err == nil && remember {
		writeFile(data("port"), []byte(strconv.Itoa(ln.Addr().(*net.TCPAddr).Port)))
	}
	return ln, err
}
