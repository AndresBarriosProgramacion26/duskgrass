//go:build windows

package main

import (
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"field/browse"
	"field/journal"
	"field/yes"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

/* What the page may ask for. Each request names a thing from a list this program made itself;
   nothing the page sends is ever run as a command. */

var gameModes = map[string]string{"730": "cs2", "238960": "poe", "2694490": "poe2"}

var errUnknown = errors.New("That is not on the list")

// level says how freely an action may run. Everything here so far only opens or switches something.
type level int

const (
	runs     level = iota // at once
	undoable              // at once, with a way back
	asks                  // shows what would happen first, and runs only after a yes to exactly that
)

/*
action is one thing Duskgrass can do, the same for a click, the box and the AI. words tells the AI when to choose it;

	an action without words is for the page only. private targets hold the person's own words, so the log leaves them out.
*/
type action struct {
	id      string
	words   string
	level   level
	private bool
	do      func(h *hub, name string) error
	plan    func(h *hub, name string) (yes.Question, func() error, error) // for asks, instead of do: what it would do, and the doing
}

func plain(f func(string) error) func(*hub, string) error {
	return func(_ *hub, name string) error { return f(name) }
}

var actions []action

func init() { // here, because some of them come back to the list
	actions = []action{
		{id: "mode", words: "switch the mode. Names: {modes}", do: plain(startMode)},
		{id: "app", words: "open a program. Names: {apps}, or any other installed program by its name, or a well-known web service such as WhatsApp, Gmail or Zoom", do: plain(startAny)},
		{id: "game", words: "start a game. Names: {games}", do: plain(startGame)},
		{id: "volume", words: "set the sound, name is a number from 0 to 100; a bit louder or quieter is 10 more or less than now", do: plain(func(name string) error {
			n, err := strconv.Atoi(strings.Trim(name, " %"))
			if err != nil || n < 0 || n > 100 {
				return errUnknown
			}
			return setVolume(n)
		})},
		{id: "mute", words: "turn the sound off", do: plain(func(string) error { return setMute(true) })},
		{id: "unmute", words: "turn the sound on", do: plain(func(string) error { return setMute(false) })},
		{id: "screen", words: "how bright the screen is, name is brighter, dimmer or a number from 0 to 100", do: plain(func(name string) error {
			if n, err := strconv.Atoi(strings.Trim(name, " %")); err == nil {
				_, err := setScreenLight(json.RawMessage(strconv.Itoa(n)))
				return err
			}
			return setOption("screen", name)
		})},
		{id: "files", words: "look for a file on this PC, name is what to look for", private: true, do: func(h *hub, name string) error {
			if name = strings.TrimSpace(name); name == "" || len(name) > 200 {
				return errUnknown
			}
			h.send("page", "found "+name)
			return nil
		}},
		{id: "put-away", words: "tidy a folder: put its files in their right places. Name is downloads or desktop. It only shows a list first and moves nothing until the owner says yes", do: func(h *hub, name string) error {
			if name = strings.ToLower(strings.TrimSpace(name)); name != "desktop" {
				name = "downloads"
			}
			h.send("page", "away "+name)
			return nil
		}},
		{id: "remind", words: "remind the owner of something later, or keep something to do. Name is the owner's whole request about it, word for word, with its time", private: true, do: (*hub).remind},
		{id: "session", words: "do one thing for a set time, such as a game for an hour or studying until 7. Name is only the thing and the time, such as study for 45 minutes", private: true, do: (*hub).session},
		{id: "web", words: "search the web, name is the search; only when asked to search or when the answer must be current", private: true, do: plain(func(name string) error {
			q := strings.TrimLeft(name, " -/?")
			if q == "" || len(q) >= 300 {
				return errUnknown
			}
			if opensInside() {
				return ownBrowserAt(browse.Search + url.QueryEscape(q))
			}
			if exe, ask := webBrowser(); exe != "" {
				return run(exe, ask(q)...)
			}
			return open("https://duckduckgo.com/?q=" + url.QueryEscape(q)) // no modes name a browser: the PC's own
		})},

		{id: "window", private: true, do: plain(func(name string) error { return switchTo(name, false) })},
		{id: "toggle", private: true, do: plain(func(name string) error { return switchTo(name, true) })},
		{id: "home", do: shows("home")},
		{id: "menu", do: shows("menu")},
		{id: "calendar", do: shows("calendar")},
		{id: "windows-of", private: true, do: func(h *hub, name string) error { h.send("page", "of:"+name); ask(wmShow); return nil }},
		{id: "pin", private: true, do: func(h *hub, name string) error { return h.pin(name, true) }},
		{id: "unpin", private: true, do: func(h *hub, name string) error { return h.pin(name, false) }},
		{id: "close-window", private: true, do: plain(closeWindow)},
		{id: "field", do: func(*hub, string) error { ask(wmHotKey); return nil }},
		{id: "tray", do: func(*hub, string) error { ask(wmPeek); return nil }},
		{id: "sound", do: func(h *hub, _ string) error { // Duskgrass's own page for the sound and the network
			h.send("page", "sound")
			ask(wmShow)
			return nil
		}},
		{id: "tray-icon", private: true, do: plain(tray.click)},
		{id: "talk", do: plain(talk)},
		{id: "talk-here", do: func(h *hub, _ string) error { // from the bar: Duskgrass comes forward and listens
			ask(wmShow)
			time.Sleep(250 * time.Millisecond)
			h.send("page", "talk")
			return nil
		}},
		{id: "notice", private: true, do: plain(openNotice)},
		{id: "notice-done", private: true, do: plain(clearNotice)},
		{id: "notice-rule", private: true, do: plain(ruleNotice)},
		{id: "cleared", private: true, do: plain(setCleared)},
		{id: "cleared-forget", private: true, level: asks, plan: forgetClearedPlan},
		{id: "fault", private: true, do: (*hub).setAside},
		{id: "output", private: true, do: plain(setOutput)},
		{id: "wifi", private: true, do: plain(joinWifi)},
		{id: "quick", do: plain(func(string) error { return panel('A') })}, // Windows' own panel for sound, network and Bluetooth
		{id: "notices", do: func(h *hub, name string) error {
			if name == "windows" {
				return panel('N')
			}
			h.send("page", "waiting")
			ask(wmShow)
			return nil
		}},
		{id: "warmup", do: plain(func(string) error {
			if exists(beside("modes", "dry-run.flag")) {
				return errors.New("The Siege warm-up is being tested right now, so it would not start anything")
			}
			return run(beside("modes", "ModeExtras.exe"), "warmup")
		})},
		{id: "note", private: true, do: plain(func(name string) error { return saveNote(name, nil, false) })},
		{id: "note-here", private: true, do: plain(func(name string) error { return saveNote(name, nil, true) })}, // it never leaves this PC
		{id: "capture", do: plain(func(string) error { return run(beside("capture", "Capture.exe"), "show") })},
		{id: "browser", do: plain(func(string) error { return ownBrowser() })},
		{id: "browse-to", private: true, do: plain(openPlace)}, // a tab, favourite or visited page, chosen in the box
		{id: "server", do: plain(openServer)},
		{id: "address", private: true, do: plain(openAddress)}, // only what the person typed; the AI is not offered it
		{id: "folder", do: (*hub).openPlace},
		{id: "link", private: true, do: plain(openLink)},
		{id: "area-file", private: true, do: plain(openAreaFile)},
	}
	actions = append(actions, seeingActions()...)
	actions = append(actions, partActions()...)
	for i := range actions {
		actions[i] = credited(actions[i])
	}
}

func (h *hub) do(what, name string) error { return h.doBy("", what, name) }

// doAI is do for what the AI in the ask box chose from the person's words. The same happens; a no to it is counted.
func (h *hub) doAI(what, name string) error {
	if i := slices.IndexFunc(actions, func(a action) bool { return a.id == what }); i >= 0 && actions[i].level == asks {
		return h.question("", actions[i], name, true)
	}
	return h.do(what, name)
}

// doBy is do for someone else than the person, such as an AI from outside; the list of what was done keeps who it was.
func (h *hub) doBy(by, what, name string) error {
	i := slices.IndexFunc(actions, func(a action) bool { return a.id == what })
	if i >= 0 && actions[i].level == asks {
		return h.question(by, actions[i], name, false)
	}
	if i < 0 || actions[i].level != runs {
		return errUnknown
	}
	err := timed(actions[i], h, name)
	actions[i].logBy(by, name, err)
	return err
}

var logging sync.Mutex

// log keeps what was done and whether it worked: never a question, an answer, a title or a search.
func (a action) log(name string, err error) { a.logBy("", name, err) }

func (a action) logBy(by, name string, err error) {
	if apart != "" {
		return
	}
	l := struct {
		At     string `json:"at"`
		Action string `json:"action"`
		Name   string `json:"name,omitempty"`
		OK     bool   `json:"ok"`
		By     string `json:"by,omitempty"`
	}{time.Now().Format(time.RFC3339), a.id, name, err == nil, by}
	if a.private || err != nil {
		l.Name = ""
	}
	b, _ := json.Marshal(l)
	logging.Lock()
	defer logging.Unlock()
	path := data("log.jsonl")
	if i, err := os.Stat(path); err == nil && i.Size() > 1<<20 {
		os.Rename(path, data("log-old.jsonl"))
	}
	if f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_RDWR, 0o600); err == nil {
		journal.Append(f, b)
		f.Close()
	}
}

func startMode(name string) error {
	for _, m := range modes() {
		if m.Name == name {
			return run(beside("modes", "ModeSwitch.exe"), m.Name)
		}
	}
	return errUnknown
}

// gameNamed finds a game by its number or name. A part of the name is enough when only one game has it, because a
// person, or a small model, leaves off a number at the end.
func gameNamed(all []Game, name string) (Game, bool) {
	var near []Game
	want := strings.ToLower(strings.TrimSpace(name))
	for _, g := range all {
		if g.ID == name || strings.EqualFold(g.Name, want) {
			return g, true
		}
		if len(want) >= 4 && strings.Contains(strings.ToLower(g.Name), want) {
			near = append(near, g)
		}
	}
	if len(near) == 1 {
		return near[0], true
	}
	return Game{}, false
}

func startGame(name string) error {
	if g, ok := gameNamed(games(), name); ok {
		// The modes' own command also sets the game's sound and screen. Without it, just the game.
		if p := gameModes[g.ID]; p != "" && !exists(beside("modes", "dry-run.flag")) && run(beside("modes", "ModeExtras.exe"), "play", p) == nil {
			return nil
		}
		return open("steam://rungameid/" + g.ID)
	}
	return errUnknown
}

// panel opens one of Windows' own panels by its key.
func panel(key uintptr) error {
	press := user32.NewProc("keybd_event")
	call(press, 0x5B, 0, 0, 0)
	call(press, key, 0, 0, 0)
	call(press, key, 0, 2, 0)
	call(press, 0x5B, 0, 2, 0)
	return nil
}

func (h *hub) openPlace(name string) error {
	d := cloudDrive(drives())
	if d == nil {
		return errors.New("Google Drive is not running")
	}
	p := d.Letter + `:\My Drive`
	if name == "notes" {
		p = notesFolder(d)
	} else if name != "drive" {
		return errUnknown
	}
	if p == "" {
		return errors.New("The notes folder was not found")
	}
	h.send("page", "folder "+p) // Duskgrass's own files
	return nil
}

// openAddress opens a web address the person typed.
func openAddress(name string) error {
	name = strings.TrimSpace(name)
	if !strings.Contains(name, "://") {
		name = "https://" + name
	}
	u, err := url.Parse(name)
	if err != nil || len(name) > 2000 || u.Scheme != "https" && u.Scheme != "http" || u.User != nil || !strings.Contains(u.Hostname(), ".") {
		return errors.New("That is not a web address")
	}
	return openWeb(u.String())
}

// openLink opens only an https address that the day's file, the list of accounts or the profile holds.
func openLink(name string) error {
	var d struct{ Links []struct{ URL string } }
	json.Unmarshal(day(cloudDrive(drives())), &d)
	listed := network().settings()
	for _, l := range d.Links {
		listed = append(listed, l.URL)
	}
	for _, a := range profile().Areas {
		for _, l := range a.Links {
			listed = append(listed, l.URL)
		}
	}
	if u, err := url.Parse(name); err == nil && u.Scheme == "https" && u.Host != "" && u.User == nil && slices.Contains(listed, name) {
		return openWeb(name)
	}
	return errUnknown
}

// webBrowser is the first browser among the modes' apps, so changing it there changes it here.
// Each kind is asked to use its own search engine.
func webBrowser() (exe string, ask func(q string) []string) {
	names, cmd := appCommands()
	for _, n := range names {
		p, _ := registry.ExpandString(cmd[n])
		switch strings.ToLower(filepath.Base(p)) {
		case "zen.exe", "firefox.exe", "librewolf.exe", "waterfox.exe":
			ask = func(q string) []string { return []string{"--search", q} }
		case "chrome.exe", "msedge.exe", "brave.exe", "vivaldi.exe":
			ask = func(q string) []string { return []string{"? " + q} }
		default:
			continue
		}
		if exists(p) {
			return p, ask
		}
	}
	return "", nil
}

func cloudDrive(ds []Drive) *Drive {
	for i := range ds {
		if ds[i].cloud {
			return &ds[i]
		}
	}
	return nil
}

/*
saveNote hands a note to the capture tool, which keeps it as a file, holds back anything that looks like a password

	and sorts and sends the rest. The text goes over in a file that is gone again at once, so it is in no command line.
*/
func saveNote(text string, picture []byte, here bool) error {
	exe := beside("capture", "Capture.exe")
	if strings.TrimSpace(text) == "" && picture == nil || !exists(exe) {
		return errors.New("There is nothing to save")
	}
	f, err := os.CreateTemp(filepath.Dir(data("x")), "note-*.txt")
	if err != nil {
		return errors.New("Not saved: there is no room to write it")
	}
	defer os.Remove(f.Name())
	_, err = f.WriteString(text)
	if f.Close() != nil || err != nil {
		return errors.New("Not saved: there is no room to write it")
	}
	args := []string{"add", "--file", f.Name()}
	if picture != nil {
		p := f.Name() + ".png"
		defer os.Remove(p)
		if os.WriteFile(p, picture, 0o600) != nil {
			return errors.New("Not saved: there is no room to write it")
		}
		args = append(args, "--image", p)
	}
	if here {
		args = append(args, "--pc-only")
	}
	tool := func(args ...string) *exec.Cmd {
		c := exec.Command(exe, args...)
		c.Dir = filepath.Dir(exe)
		c.SysProcAttr = &windows.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
		return c
	}
	add := tool(args...)
	stop := time.AfterFunc(15*time.Second, func() {
		if add.Process != nil {
			add.Process.Kill()
		}
	})
	defer stop.Stop()
	if add.Run() != nil {
		return errors.New("Not saved. Your text is back in the box")
	}
	go tool("work").Run() // sorts and sends it when the PC is free for that
	return nil
}

// opensInside says whether Duskgrass's own searches and links go to its own browser. The browser's menu turns it off.
func opensInside() bool { return !browse.OpenInside(data("browser-inside.json")).Off }

// openWeb opens a web address from inside Duskgrass.
func openWeb(address string) error {
	if opensInside() {
		return ownBrowserAt(address)
	}
	return open(address)
}

func openPlace(address string) error {
	u, err := url.Parse(address)
	if err != nil || u.Scheme != "https" && u.Scheme != "http" {
		return errors.New("That is not a web address")
	}
	return ownBrowserAt(u.String())
}

// ownBrowserAt opens one page in the browser screen, starting it if need be.
func ownBrowserAt(address string) error {
	g, err := os.Executable()
	if err != nil {
		return err
	}
	call(user32.NewProc("AllowSetForegroundWindow"), ^uintptr(0))
	if apart != "" {
		return run(g, "--apart", "--browse-open="+address)
	}
	return run(g, "--browse-open="+address)
}

// ownBrowser opens the browser screen in a process of its own, or brings the open one forward.
func ownBrowser() error {
	g, err := os.Executable()
	if err != nil {
		return err
	}
	call(user32.NewProc("AllowSetForegroundWindow"), ^uintptr(0))
	if apart != "" {
		return run(g, "--apart", "--browse")
	}
	return run(g, "--browse")
}

func open(what string) error {
	// Windows may hand this to a part of itself that needs COM on the thread asking
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED) == nil {
		defer windows.CoUninitialize()
	}
	if windows.ShellExecute(0, u16("open"), u16(what), nil, nil, windows.SW_SHOWNORMAL) != nil {
		return errors.New("Windows could not open it")
	}
	return nil
}

// reveal shows a file in its folder. Explorer takes the quotes around the path only, not around the whole argument as
// Go would write them, so a name with a space or a comma needs the command line made here.
func reveal(path string) error {
	c := exec.Command(filepath.Join(os.Getenv("SystemRoot"), "explorer.exe"))
	c.SysProcAttr = &syscall.SysProcAttr{CmdLine: `explorer.exe /select,"` + path + `"`}
	if c.Start() != nil {
		return errors.New("The folder could not be opened")
	}
	go c.Wait()
	return nil
}

func run(exe string, args ...string) error {
	if !exists(exe) {
		return errors.New(filepath.Base(exe) + " was not found")
	}
	c := exec.Command(exe, args...)
	c.Dir = filepath.Dir(exe)
	if c.Start() != nil {
		return errors.New(filepath.Base(exe) + " could not start")
	}
	go c.Wait()
	return nil
}

// startApp runs a command from the modes' own settings: a Store app, a program, or a program with arguments.
func startApp(s string) error {
	s, _ = registry.ExpandString(s)
	if strings.HasPrefix(s, `shell:AppsFolder\`) {
		return run(filepath.Join(os.Getenv("SystemRoot"), "explorer.exe"), s)
	}
	if exists(s) {
		return run(s)
	}
	if i := strings.Index(strings.ToLower(s), ".exe "); i > 0 {
		return run(s[:i+4], strings.Fields(s[i+5:])...)
	}
	return errors.New("Its program was not found")
}

// shows brings Duskgrass forward on one of its own views.
func shows(view string) func(*hub, string) error {
	return func(h *hub, _ string) error {
		h.send("page", view)
		ask(wmShow)
		return nil
	}
}

// openPage shows one web page, in the browser a search would open in.
func openPage(address string) error {
	if opensInside() {
		return ownBrowserAt(address)
	}
	if exe, _ := webBrowser(); exe != "" {
		return run(exe, address)
	}
	return open(address)
}
