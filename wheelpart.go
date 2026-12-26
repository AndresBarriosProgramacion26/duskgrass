//go:build windows

package main

import (
	"cmp"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unsafe"

	"field/binds"
	"field/clip"
	"field/convert"
	"field/learn"
	"field/part"
	"field/peek"
	"field/wheel"
	"field/yes"

	"github.com/wailsapp/go-webview2/pkg/edge"
	"golang.org/x/sys/windows"
)

/* The wheel at the pointer, on Alt + `: what it holds is in package wheel. It is a small window of its own that never
   takes the keyboard, so what is chosen goes to the program that was in front. No hook: the key is one Windows gives us,
   and while the wheel is up its window looks thirty times a second whether Alt was let go or a click landed outside.
   While a game or an anti-cheat runs the key is handed back and there is no wheel. Files being dragged can be dropped
   on it: see wheeldrop.go. */

const (
	wmWheelClose = 0x8031

	wheelClass = "FieldWheel"
	wheelKey   = 0x100 // the key that opens it; while it is up, the eight after it are 1 to 8, then Esc
	wheelAlt   = 0x120 // 1 to 8 with Alt still held
	wheelSize  = 440   // as the page is drawn
	wheelPoll  = 1     // the window's timer
)

var _ = plugIn(piece{
	Part: part.Part{ID: "wheel", Name: "Shortcut wheel", About: "Alt + ` opens your shortcuts in a ring around the pointer", Slot: part.Feature,
		Touches: &part.Touches{Uses: []string{"clipboard"}}},
	routes: wheelRoutes,
})

// wheelUI belongs to the window's own thread, apart from what mu guards, which pages read.
var wheelUI struct {
	h        *hub
	inst     windows.Handle
	url      string
	args     []string
	wnd      windows.HWND
	web      *edge.Chromium // kept once made, hidden and not drawing between uses
	making   bool           // its web view is on the way, and messages still come in
	hasKey   bool
	saidKey  bool // that another program has the key was said once
	size     int32
	since    time.Time
	hold     bool // Alt may still be held from opening it, so letting go chooses
	clicking bool

	mu     sync.Mutex
	up     bool
	model  *wheel.Wheel
	taken  bool         // one choice for each opening
	files  []string     // the copied or dragged files the slices mean, as they were when it was drawn
	target windows.HWND // the program that was in front
}

// wheelSetup is told what a window needs; the wheel's own is made when first asked for.
func wheelSetup(inst windows.Handle, url string, args []string) {
	wheelUI.inst, wheelUI.url, wheelUI.args = inst, strings.Replace(url, "/?", "/wheel.html?", 1), args
}

// wheelFollow holds Alt + ` while there may be a wheel, and hands it back while there may not. On the window's thread.
func wheelFollow(field windows.HWND) {
	want := wheelUI.h != nil && partOn("wheel") && !gaming()
	switch {
	case want && !wheelUI.hasKey:
		ok, _ := call(user32.NewProc("RegisterHotKey"), uintptr(field), wheelKey, modAlt|noRepeat, 0xC0)
		if wheelUI.hasKey = ok != 0; !wheelUI.hasKey && !wheelUI.saidKey {
			wheelUI.saidKey = true
			wheelUI.h.send("flash", "Another program holds Alt + `, so the wheel has no key")
		}
	case !want && wheelUI.hasKey:
		call(user32.NewProc("UnregisterHotKey"), uintptr(field), wheelKey)
		wheelUI.hasKey = false
		closeWheel()
	}
}

// wheelMessage takes the messages of the field's window that are the wheel's.
func wheelMessage(msg uint32, wp uintptr) bool {
	switch {
	case wheelUI.making && (msg == wmWheelClose || msg == wmHotKey && wp == wheelKey):
	case msg == wmHotKey && wp == wheelKey:
		if wheelUI.up {
			closeWheel()
		} else {
			openTheWheel()
		}
	case msg == wmHotKey && wp > wheelKey && wp <= wheelKey+wheel.Slots:
		wheelEval("key(" + string(rune('0'+wp-wheelKey)) + ")")
	case msg == wmHotKey && wp > wheelAlt && wp <= wheelAlt+wheel.Slots:
		wheelEval("key(" + string(rune('0'+wp-wheelAlt)) + ")")
	case msg == wmHotKey && wp == wheelKey+wheel.Slots+1:
		wheelEval("key(0)")
	case msg == wmWheelClose:
		closeWheel()
	default:
		return false
	}
	return true
}

func wheelEval(script string) {
	if wheelUI.up && wheelUI.web != nil {
		wheelUI.web.Eval(script)
	}
}

// wheelNow reads the moment: what is in front, what is copied or dragged and what Duskgrass has.
func wheelNow(target windows.HWND, files []string) wheel.Now {
	h := wheelUI.h
	h.mu.Lock()
	hide, pins := h.set.Hide, slices.Clone(h.set.Pins)
	h.mu.Unlock()
	n := wheel.Now{Off: map[string]bool{"colour": !partOn("colour"), "waiting": !h.keeps("waiting"), "send": !partOn("send")}}
	name, keys := appKeys.For(exeOf(target))
	n.App = name
	for _, k := range keys {
		n.Keys = append(n.Keys, wheel.Shortcut{Does: k.Does, Press: k.Press, Send: k.Send})
	}
	for _, m := range modes() {
		n.Modes = append(n.Modes, m.Name)
	}
	n.Warmup = exists(beside("modes", "ModeExtras.exe")) && !exists(beside("modes", "dry-run.flag"))
	all := games()
	slices.SortStableFunc(all, func(a, b Game) int { return cmp.Compare(b.Played, a.Played) })
	for _, g := range all {
		n.Games = append(n.Games, g.Name)
	}
	named, _ := appCommands()
	for _, a := range append(pins, named...) {
		if !slices.ContainsFunc(n.Apps, func(b string) bool { return strings.EqualFold(a, b) }) {
			n.Apps = append(n.Apps, a)
		}
	}
	for l := range readLayouts() {
		n.Layouts = append(n.Layouts, l)
	}
	slices.Sort(n.Layouts)
	if set := serverSet(); set.Host != "" {
		if exists(set.Terminal) {
			n.Server = append(n.Server, "terminal")
		}
		if exists(set.Claude) {
			n.Server = append(n.Server, "claude")
		}
	}
	if s := flows().Now(); s != nil && !n.Off["waiting"] {
		n.Session = s.Name
	}
	if hide { // no names and nothing copied while details are hidden
		n.Hidden = true
		return n
	}
	if h.learns() {
		if b, err := learn.Open(learnedPath(), time.Now()); err == nil {
			for _, j := range b.Jobs {
				n.Jobs = append(n.Jobs, j.Name)
			}
		}
	}
	for _, p := range ownPlaces() {
		n.Places = append(n.Places, p.Name)
	}
	for _, f := range files {
		i, err := os.Stat(f)
		folder := err == nil && i.IsDir()
		x := wheel.File{Folder: folder, Archive: !folder && peek.Archive(f)}
		if !folder {
			x.Kind = convert.Kind(f)
		}
		n.Files = append(n.Files, x)
		n.Apart = n.Apart || !strings.EqualFold(filepath.Dir(f), filepath.Dir(files[0]))
	}
	if len(files) == 0 {
		t, ok := clip.Read()
		n.Text = ok && strings.TrimSpace(t) != ""
	}
	return n
}

// hidden says whether details are hidden, when no file or copied word is taken.
func (h *hub) hidden() bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.set.Hide
}

func openTheWheel() {
	if wheelUI.h == nil || !partOn("wheel") || gaming() {
		return
	}
	target := windows.GetForegroundWindow()
	var files []string
	if !wheelUI.h.hidden() {
		files, _ = clip.Files()
	}
	model := wheel.Build(wheelNow(target, files))
	wheelUI.mu.Lock()
	wheelUI.model, wheelUI.target, wheelUI.taken, wheelUI.files = model, target, false, files
	wheelUI.mu.Unlock()

	// Alt let go alone would open the program's menu; a key that means nothing in between stops that
	binds.Windows{}.Send([]binds.Stroke{{Key: 0xE8}, {Key: 0xE8, Up: true}})

	made := wheelUI.wnd == 0
	if made && !makeWheelWindow() {
		return
	}
	w := uintptr(wheelUI.wnd)
	var at struct{ x, y int32 }
	call(user32.NewProc("GetCursorPos"), uintptr(unsafe.Pointer(&at)))
	// first to the pointer, so that the size is that of the screen it is on
	call(user32.NewProc("SetWindowPos"), w, ^uintptr(0), uintptr(at.x), uintptr(at.y), 1, 1, withoutFocus)
	dpi, _ := call(user32.NewProc("GetDpiForWindow"), w)
	size := int32(math.Round(wheelSize * float64(max(dpi, 96)) / 96))
	var info struct {
		size         uint32
		screen, work struct{ l, t, r, b int32 }
		flags        uint32
	}
	info.size = uint32(unsafe.Sizeof(info))
	screen, _ := call(user32.NewProc("MonitorFromWindow"), w, 2)
	left, top := at.x-size/2, at.y-size/2
	if ok, _ := call(user32.NewProc("GetMonitorInfoW"), screen, uintptr(unsafe.Pointer(&info))); ok != 0 {
		left = max(info.work.l, min(left, info.work.r-size))
		top = max(info.work.t, min(top, info.work.b-size))
		if left != at.x-size/2 || top != at.y-size/2 { // at an edge the pointer goes to the middle, so each direction keeps its meaning
			call(user32.NewProc("SetCursorPos"), uintptr(left+size/2), uintptr(top+size/2))
		}
	}
	gdi := windows.NewLazySystemDLL("gdi32.dll")
	round, _ := call(gdi.NewProc("CreateEllipticRgn"), 0, 0, uintptr(size+1), uintptr(size+1))
	call(user32.NewProc("SetWindowRgn"), w, round, 1) // Windows owns the shape from here
	call(user32.NewProc("SetWindowPos"), w, ^uintptr(0), uintptr(left), uintptr(top), uintptr(size), uintptr(size), withoutFocus|0x0040)
	wheelUI.size = size
	wheelUI.mu.Lock()
	wheelUI.up = true
	wheelUI.mu.Unlock()
	held := down(1) || down(2) // files may be on their way
	wheelUI.since, wheelUI.hold, wheelUI.clicking = time.Now(), down(0x12) && !held, held
	wheelUI.web.Resize()
	wheelUI.web.Show()
	wheelUI.web.NotifyParentWindowPositionChanged()
	if !made { // a new page asks for itself when it is there
		wheelShow(model)
	}
	if held {
		openDrop(left, top, size)
	}
	field := uintptr(window())
	for i := 1; i <= wheel.Slots; i++ {
		call(user32.NewProc("RegisterHotKey"), field, uintptr(wheelKey+i), noRepeat, uintptr('0'+i))
		call(user32.NewProc("RegisterHotKey"), field, uintptr(wheelAlt+i), modAlt|noRepeat, uintptr('0'+i))
	}
	call(user32.NewProc("RegisterHotKey"), field, wheelKey+wheel.Slots+1, noRepeat, 0x1B)
	call(user32.NewProc("SetTimer"), w, wheelPoll, 30, 0)
}

func wheelShow(model *wheel.Wheel) {
	if b, err := json.Marshal(model); err == nil {
		wheelEval("show(" + string(b) + ")")
	}
}

func closeWheel() {
	if !wheelUI.up {
		return
	}
	wheelUI.mu.Lock()
	wheelUI.up = false
	wheelUI.mu.Unlock()
	closeDrop()
	field := uintptr(window())
	for i := 1; i <= wheel.Slots+1; i++ {
		call(user32.NewProc("UnregisterHotKey"), field, uintptr(wheelKey+i))
		call(user32.NewProc("UnregisterHotKey"), field, uintptr(wheelAlt+i))
	}
	w := uintptr(wheelUI.wnd)
	call(user32.NewProc("KillTimer"), w, wheelPoll)
	call(user32.NewProc("ShowWindow"), w, 0)
	wheelUI.web.Hide()
}

// wheelTick notices what no message says: Alt let go, a click outside, another program coming forward.
func wheelTick() {
	if !wheelUI.up {
		return
	}
	var at struct{ x, y int32 }
	var box struct{ l, t, r, b int32 }
	call(user32.NewProc("GetCursorPos"), uintptr(unsafe.Pointer(&at)))
	call(user32.NewProc("GetWindowRect"), uintptr(wheelUI.wnd), uintptr(unsafe.Pointer(&box)))
	r := float64(wheelUI.size) / 2
	outside := math.Hypot(float64(at.x-box.l)-r, float64(at.y-box.t)-r) > r
	click := down(1) || down(2)
	f := windows.GetForegroundWindow()
	if dropTick(click, outside) { // while something is held the pointer goes where it likes
		return
	}
	switch {
	case click && !wheelUI.clicking && outside, f != wheelUI.target && f != wheelUI.wnd, outside && time.Since(wheelUI.since) > 30*time.Second:
		closeWheel()
		return
	}
	wheelUI.clicking = click
	if wheelUI.hold && !down(0x12) {
		wheelUI.hold = false
		if time.Since(wheelUI.since) > 250*time.Millisecond { // a quick tap leaves it up to be clicked
			wheelEval("release()")
		}
	}
}

func makeWheelWindow() bool {
	proc := windows.NewCallback(func(w windows.HWND, msg uint32, wp, lp uintptr) uintptr {
		switch {
		case msg == 0x0021: // a click takes the focus from no program
			return 3
		case msg == wmTimer && wp == wheelPoll:
			wheelTick()
			return 0
		}
		r, _ := call(user32.NewProc("DefWindowProcW"), uintptr(w), uintptr(msg), wp, lp)
		return r
	})
	c := wndClass{proc: proc, instance: uintptr(wheelUI.inst), name: u16(wheelClass)}
	c.size = uint32(unsafe.Sizeof(c))
	c.cursor, _ = call(user32.NewProc("LoadCursorW"), 0, 32512)
	call(user32.NewProc("RegisterClassExW"), uintptr(unsafe.Pointer(&c))) // the second time it is there already
	const topmost, noActivate = 8, 0x08000000
	w, _ := call(user32.NewProc("CreateWindowExW"), topmost|noActivate|wsExTool, uintptr(unsafe.Pointer(u16(wheelClass))), uintptr(unsafe.Pointer(u16("Duskgrass wheel"))), wsPopup, 0, 0, wheelSize, wheelSize, 0, 0, uintptr(wheelUI.inst), 0)
	if w == 0 {
		return false
	}
	wheelUI.wnd = windows.HWND(w)
	call(user32.NewProc("ShowWindow"), w, 4) // a web view made in a hidden window stays empty
	web := edge.NewChromium()
	web.DataPath = data("webview" + apart)
	web.AdditionalBrowserArgs = wheelUI.args
	web.SetErrorCallback(func(error) {})
	wheelUI.making = true
	web.Embed(w)
	wheelUI.making = false
	web.SetBackgroundColour(20, 8, 11, 255)
	if s, err := web.GetSettings(); err == nil {
		s.PutAreDefaultContextMenusEnabled(false)
		s.PutIsStatusBarEnabled(false)
		s.PutIsZoomControlEnabled(false)
	}
	web.Navigate(wheelUI.url)
	wheelUI.web = web
	return true
}

// front gives the keyboard back to the program the wheel was opened over, and refuses when Windows would not: keys must
// never land somewhere else.
func wheelFront(target windows.HWND) error {
	if windows.GetForegroundWindow() != target {
		call(user32.NewProc("SetForegroundWindow"), uintptr(target))
		time.Sleep(50 * time.Millisecond)
	}
	if windows.GetForegroundWindow() != target {
		return errors.New("That program is no longer in front, so nothing was done")
	}
	return nil
}

var wheelTiles = map[string][4]float64{"left": {0, 0, .6, 1}, "right": {.6, 0, .4, 1}, "upper": {.6, 0, .4, .5}, "lower": {.6, .5, .4, .5}}

// wheelRun carries out one slice the way the same thing is done anywhere else in Duskgrass, so what asks first still asks.
func (h *hub) wheelRun(r wheel.Run, target windows.HWND, files []string) error {
	do := func(what, name string) error {
		flowSaid()
		err := h.do(what, name)
		if err == nil {
			if needsYes(what) {
				ask(wmShow)
			} else if what == "put-away" || what == "make" {
				ask(wmShow) // its list, or how far it is, is on Duskgrass's own page
			} else if s := flowSaid(); s != "" {
				h.send("flash", s)
			}
		}
		return err
	}
	show := func(page string) {
		h.send("page", page)
		ask(wmShow)
	}
	switch r.Kind {
	case "keys":
		if err := wheelFront(target); err != nil {
			return err
		}
		return appKeys.Type(r.What)
	case "part":
		if err := wheelFront(target); err != nil {
			return err
		}
		switch r.What {
		case "max", "min":
			if onTaskbar(target) {
				call(user32.NewProc("ShowWindow"), uintptr(target), map[string]uintptr{"max": 3, "min": swMinimise}[r.What])
			}
			return nil
		case "tile":
			t := wheelTiles[r.Name]
			return arrange(t[0], t[1], t[2], t[3])
		case "top":
			return keepOnTop()
		case "colour":
			time.Sleep(120 * time.Millisecond) // until the wheel is off the screen
			return pickColour()
		case "dictate":
			return dictateKey()
		}
	case "do":
		return do(r.What, r.Name)
	case "page":
		show(r.What)
		return nil
	case "text":
		t, ok := clip.Read()
		if t = strings.TrimSpace(t); !ok || t == "" {
			return errors.New("No words are copied any more")
		}
		if clip.Secret(t) {
			return errors.New("That looks like a password, so it is left alone")
		}
		return do(r.What, t)
	case "volume":
		s := sound()
		if s == nil {
			return errors.New("Windows did not say how loud it is")
		}
		n, _ := strconv.Atoi(r.What)
		return setVolume(max(0, min(100, s.Level+n)))
	case "box":
		h.send("box", true)
		ask(wmShow)
		return nil
	case "make", "move", "copy", "send", "claude", "zip", "unpack", "show", "bin":
		return h.wheelFiles(r, files)
	case "job":
		b, err := learn.Open(learnedPath(), time.Now())
		if err != nil {
			return err
		}
		i := slices.IndexFunc(b.Jobs, func(j learn.Job) bool { return j.Name == r.What })
		if i < 0 {
			return errors.New("That job is gone")
		}
		a, err := h.runJob(r.What, b.Jobs[i].Steps)
		if err == nil && a.Action == "page" {
			show(a.Name)
		} else if err == nil && a.Say != "" {
			h.send("flash", a.Say)
		} else if err == nil {
			ask(wmShow) // a list of steps, or a question
		}
		return err
	case "play":
		flowSaid()
		_, err := h.beginBy("", r.What+" for 1 hour")
		if err == nil {
			h.send("flash", flowSaid())
		}
		return err
	case "back":
		flowSaid()
		err := h.comeBack()
		if err == nil {
			h.send("flash", flowSaid())
		}
		return err
	}
	return errUnknown
}

// wheelFiles does one thing with the files a slice was drawn for, the way the Files page does it, Undo included.
func (h *hub) wheelFiles(r wheel.Run, files []string) error {
	if len(files) == 0 || h.hidden() {
		return errors.New("There are no files to do that with")
	}
	dir := filepath.Dir(files[0])
	var names []string
	for _, f := range files {
		if _, err := os.Lstat(f); err != nil {
			return errors.New(filepath.Base(f) + " is not there any more")
		}
		names = append(names, filepath.Base(f))
	}
	together := !slices.ContainsFunc(files, func(f string) bool { return !strings.EqualFold(filepath.Dir(f), dir) })
	if r.Kind != "make" && !together {
		return errors.New("These are from different folders")
	}
	many := "1 file"
	if len(files) > 1 {
		many = strconv.Itoa(len(files)) + " files"
	}
	show := func(page string) {
		h.send("page", page)
		ask(wmShow)
	}
	chosen, _ := json.Marshal(map[string]any{"dir": dir, "names": names})
	switch r.Kind {
	case "make":
		op, err := convert.Parse(r.What)
		if err != nil {
			return err
		}
		makeOf(op, files)
		h.send("flash", "Working on it. Duskgrass shows how far it is")
	case "move", "copy":
		places := ownPlaces()
		i := slices.IndexFunc(places, func(p spot) bool { return p.Name == r.What })
		if i < 0 {
			return errors.New("There is no place called " + r.What + " any more")
		}
		if _, err := (fileJob{What: r.Kind, Dir: dir, Names: names, To: places[i].Path}).do(); err != nil {
			return err
		}
		done := map[string]string{"move": " moved to ", "copy": " copied to "}[r.Kind]
		h.send("flash", many+done+r.What+". Undo is on the Files page")
	case "send":
		if err := h.do("send-pick", string(chosen)); err != nil {
			return err
		}
		ask(wmShow)
	case "claude":
		show("give " + string(chosen))
	case "zip":
		if err := makeZip(dir, names); err != nil {
			return err
		}
		h.send("flash", "Zipping "+many)
	case "unpack":
		if err := extract(dir, names[0], ""); err != nil {
			return err
		}
		h.send("flash", "Unpacking "+names[0])
	case "show":
		if len(files) == 1 {
			show("file " + files[0])
		} else {
			show("folder " + dir)
		}
	case "bin":
		q := yes.Question{Title: "Move " + many + " to the Recycle Bin?", Lines: names[:min(len(names), 6)], Yes: "Move"}
		if len(names) > 6 {
			q.Lines = append(slices.Clone(q.Lines), "and "+strconv.Itoa(len(names)-6)+" more")
		}
		if _, err := questions.Ask(q, func() error {
			_, err := (fileJob{What: "delete", Dir: dir, Names: names}).do()
			return err
		}); err != nil {
			return err
		}
		ask(wmShow)
	}
	return nil
}

func wheelRoutes(h *hub, handle func(string, http.HandlerFunc), _ func(http.ResponseWriter) bool, give func(http.ResponseWriter, any, error)) {
	wheelUI.h = h
	handle("GET /wheel", func(w http.ResponseWriter, _ *http.Request) {
		wheelUI.mu.Lock()
		m := wheelUI.model
		wheelUI.mu.Unlock()
		give(w, m, nil)
	})
	handle("POST /wheel/do", func(w http.ResponseWriter, r *http.Request) {
		var b struct{ ID int }
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 256)).Decode(&b) != nil {
			http.Error(w, "bad request", 400)
			return
		}
		wheelUI.mu.Lock()
		run, ok := wheelUI.model.Run(b.ID)
		ok = ok && wheelUI.up && !wheelUI.taken
		target, files := wheelUI.target, wheelUI.files
		wheelUI.taken = wheelUI.taken || ok
		wheelUI.mu.Unlock()
		if !ok {
			http.Error(w, errUnknown.Error(), 422)
			return
		}
		ask(wmWheelClose)
		time.Sleep(30 * time.Millisecond)
		err := h.wheelRun(run, target, files)
		if err != nil {
			h.send("flash", err.Error())
		}
		give(w, map[string]any{}, err)
	})
	handle("POST /wheel/close", func(w http.ResponseWriter, _ *http.Request) {
		ask(wmWheelClose)
		give(w, map[string]any{}, nil)
	})
}
