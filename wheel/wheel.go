// Package wheel is what the wheel at the pointer holds: the shortcuts of the program in front, and the things Duskgrass
// already does, each in a place that never moves so the hand learns it. It makes no list of its own of what may run:
// every slice names one thing that the program carries out the usual way. Nothing here touches Windows.
package wheel

import (
	"fmt"
	"strings"
)

// Slots is how many places a ring has, counted clockwise from the top. Every ring is that long; an empty place is nil.
const Slots = 8

// Run is what a slice does. It stays with the program: the page only ever sends back a number.
type Run struct {
	Kind string // keys, do, part, page, text, make, move, copy, send, claude, zip, unpack, show, bin, volume, box, job, play or back
	What string
	Name string
}

// Slice is one place on a ring.
type Slice struct {
	ID    int      `json:"id,omitempty"`
	Label string   `json:"label"`
	Hint  string   `json:"hint,omitempty"` // shown in the middle, such as the keys that do the same
	Off   bool     `json:"off,omitempty"`  // nothing there right now; the hint says why
	Ring  []*Slice `json:"ring,omitempty"`
	run   Run
}

// Shortcut is one key of the program in front, as Settings, Keys has it.
type Shortcut struct{ Does, Press, Send string }

// File is one file that is copied or dragged: its kind, as convert.Kind names it, and what else can be done with it.
type File struct {
	Kind    string
	Folder  bool
	Archive bool
}

// Now is what the wheel is built from: the moment it is opened.
type Now struct {
	App     string     // the name of the program's set of keys, "" when it has none
	Keys    []Shortcut // that set
	Text    bool       // words are copied
	Files   []File     // the copied or dragged files
	Apart   bool       // they are not all in one folder
	Places  []string   // the person's own places, to put files in
	Apps    []string   // programs to open
	Modes   []string
	Warmup  bool
	Games   []string
	Layouts []string // saved window layouts
	Server  []string // "terminal" and "claude", as far as the server has them
	Session string   // the thing with a set time that is running
	Jobs    []string
	Hidden  bool            // details are hidden, so no jobs and nothing copied
	Off     map[string]bool // parts switched off: colour, waiting, send
}

// Wheel is one opening of it.
type Wheel struct {
	Title string   `json:"title"`
	Ring  []*Slice `json:"ring"`
	runs  []Run
}

// Run is what the slice with this number does.
func (w *Wheel) Run(id int) (Run, bool) {
	if w == nil || id < 1 || id > len(w.runs) {
		return Run{}, false
	}
	return w.runs[id-1], true
}

// The keys every program has, for one with no set of its own.
var anywhere = []Shortcut{
	{"Copy", "", "Ctrl+C"}, {"Paste", "", "Ctrl+V"}, {"Cut", "", "Ctrl+X"}, {"Undo", "", "Ctrl+Z"},
	{"Redo", "", "Ctrl+Y"}, {"Save", "", "Ctrl+S"}, {"Select all", "", "Ctrl+A"}, {"Find", "", "Ctrl+F"},
}

func do(label, what, name, hint string) *Slice {
	return &Slice{Label: label, Hint: hint, run: Run{"do", what, name}}
}

func of(kind, label, what, name, hint string) *Slice {
	return &Slice{Label: label, Hint: hint, run: Run{kind, what, name}}
}

func page(label, name, hint string) *Slice { return of("page", label, name, "", hint) }

func off(label, why string) *Slice { return &Slice{Label: label, Hint: why, Off: true} }

// group is a slice that opens a ring of its own; an empty one stays in its place and says why.
func group(label, why string, l []*Slice) *Slice {
	for _, s := range l {
		if s != nil {
			return &Slice{Label: label, Ring: ring(l)}
		}
	}
	return off(label, why)
}

// ring makes a list exactly Slots long. A longer one keeps the last place for the rest.
func ring(l []*Slice) []*Slice {
	out := make([]*Slice, Slots)
	if len(l) > Slots {
		copy(out, l[:Slots-1])
		out[Slots-1] = &Slice{Label: "More", Ring: ring(l[Slots-1:])}
		return out
	}
	copy(out, l)
	return out
}

// numbered gives every slice that runs something its number.
func numbered(title string, l []*Slice) *Wheel {
	w := &Wheel{Title: title, Ring: l}
	var number func([]*Slice)
	number = func(l []*Slice) {
		for _, s := range l {
			if s == nil || s.Off {
				continue
			}
			if s.Ring != nil {
				number(s.Ring)
				continue
			}
			w.runs = append(w.runs, s.run)
			s.ID = len(w.runs)
		}
	}
	number(w.Ring)
	return w
}

// Build lays the wheel out. The places of the first ring never change: the program in front on top, then clockwise my
// day, what is copied, saved jobs, tools, what to open, the window and the modes.
func Build(n Now) *Wheel {
	title, keys := n.App, n.Keys
	if len(keys) == 0 {
		title, keys = "This program", anywhere
	}
	var app []*Slice
	for _, k := range keys {
		hint := k.Press
		if hint == "" {
			hint = k.Send
		}
		app = append(app, of("keys", k.Does, k.Send, "", hint))
	}
	noCopy, noJobs := "Copy words or files first", "Say “call that job …” after doing something"
	if n.Hidden {
		noCopy, noJobs = "Details are hidden", "Details are hidden"
	}
	return numbered(title, ring([]*Slice{
		group(title, "", app),
		group("My day", "", day(n)),
		group("Copied", noCopy, copied(n)),
		group("My jobs", noJobs, jobs(n)),
		group("Tools", "", tools(n)),
		group("Open", "", opening(n)),
		group("Window", "", window()),
		group("Modes", "The modes are not on this PC", modes(n)),
	}))
}

// Dragged is the wheel while files are dragged over it: what can be made of them on top, where they can go after it.
func Dragged(n Now) *Wheel {
	title := "1 file"
	if len(n.Files) != 1 {
		title = fmt.Sprintf("%d files", len(n.Files))
	}
	return numbered(title, files(n))
}

// The five workflows of the charter.
func day(n Now) []*Slice {
	waiting := page("Waiting on me", "waiting", "")
	if n.Off["waiting"] {
		waiting = off("Waiting on me", "Switched off in Settings")
	}
	var back *Slice
	if n.Session != "" {
		back = of("back", "Bring my work back", "", "", "After "+n.Session)
	}
	return []*Slice{
		page("Pick up where I left off", "pickup", ""),
		group("Put away", "", []*Slice{do("My Downloads", "put-away", "downloads", "Shows a list first"), do("My Desktop", "put-away", "desktop", "Shows a list first")}),
		page("Give Claude a bigger job", "claude", ""),
		waiting,
		group("Play, then come back", "No games found", play(n)),
		back,
		page("Calendar", "calendar", ""),
		page("Notifications", "notices", ""),
	}
}

// window has each part of the screen in the direction it goes.
func window() []*Slice {
	const keys = "Ctrl + Alt + Shift + "
	return []*Slice{
		of("part", "Whole screen", "max", "", ""),
		of("part", "Upper right", "tile", "upper", keys+"Up"),
		of("part", "Right", "tile", "right", keys+"Right"),
		of("part", "Lower right", "tile", "lower", keys+"Down"),
		of("part", "Minimise", "min", "", ""),
		of("part", "Keep on top", "top", "", "Win + Ctrl + T"),
		of("part", "Large, left", "tile", "left", keys+"Left"),
		of("keys", "Close window", "Alt+F4", "", "Alt + F4"),
	}
}

func modes(n Now) []*Slice {
	var l []*Slice
	for i, m := range n.Modes {
		hint := ""
		if i < 5 {
			hint = fmt.Sprintf("Ctrl + Alt + Shift + %d", i+1)
		}
		l = append(l, do(m, "mode", m, hint))
	}
	if n.Warmup {
		l = append(l, do("Siege warm-up", "warmup", "", "Ctrl + Alt + Shift + 6"))
	}
	return l
}

// play starts a game for an hour, so that the work comes back afterwards. Without the list of what waits there is nothing
// to write that in, and the game just starts.
func play(n Now) []*Slice {
	var l []*Slice
	for _, g := range n.Games {
		if n.Off["waiting"] {
			l = append(l, do(g, "game", g, ""))
		} else {
			l = append(l, of("play", g, g, "", "For an hour, then your work comes back"))
		}
	}
	return l
}

func tools(n Now) []*Slice {
	colour := of("part", "Pick a colour", "colour", "", "Win + Shift + C")
	if n.Off["colour"] {
		colour = off("Pick a colour", "Switched off in Settings")
	}
	var layouts []*Slice
	for _, l := range n.Layouts {
		layouts = append(layouts, do(l, "layout", l, "Puts the windows back there"))
	}
	layouts = append(layouts, page("Save or change", "layouts", ""))
	return []*Slice{
		of("page", "Undo the last thing", "undo", "", "What Duskgrass did last"),
		of("part", "Dictate", "dictate", "", "Ctrl + Alt + D"),
		group("Capture and see", "", []*Slice{do("Capture box", "capture", "", "Ctrl + Alt + C"), colour,
			do("Read my last screenshot", "make", "read my last screenshot", ""), do("Live captions", "captions", "", ""), do("Magnifier", "magnifier", "", ""), do("Talk to Duskgrass", "talk-here", "", ""),
			do("Text size and more", "easy-access", "", "Windows’ settings")}),
		group("Sound and screen", "", []*Slice{of("volume", "Louder", "10", "", ""), do("Brighter", "screen", "brighter", "Ctrl + Alt + Shift + 0"),
			do("Unmute", "unmute", "", ""), page("Sound and Wi-Fi", "sound", ""), do("Mute", "mute", "", ""), do("Dimmer", "screen", "dimmer", "Ctrl + Alt + Shift + 9"),
			of("volume", "Quieter", "-10", "", ""), page("Bluetooth", "bluetooth", "")}),
		group("Quiet and awake", "", []*Slice{do("Quiet for an hour", "quiet", "60", ""), do("Quiet off", "quiet", "off", ""),
			do("Keep awake for 2 hours", "awake", "120", ""), do("Sleep as usual", "awake", "off", "")}),
		group("Layouts", "", layouts),
		page("What isn’t working", "notworking", ""),
		group("Power", "", []*Slice{do("Lock", "lock", "", "Win + L"), do("Sleep", "sleep", "", ""), do("Restart", "restart", "", "Asks first"),
			do("Shut down", "shut-down", "", "Asks first"), do("Sign out", "sign-out", "", "Asks first"), page("Screen and power", "power", "")}),
	}
}

func opening(n Now) []*Slice {
	var apps, server []*Slice
	for _, a := range n.Apps {
		apps = append(apps, do(a, "app", a, ""))
	}
	for _, s := range n.Server {
		name := map[string]string{"terminal": "Server terminal", "claude": "Claude on the server"}[s]
		server = append(server, do(name, "server", s, ""))
	}
	pc := []*Slice{page("What is running", "running", ""), page("Programs", "programs", ""), do("Task Manager", "app", "Task Manager", ""),
		page("What fills the disk", "space", ""), page("Devices", "devices", ""), page("Network check", "netcheck", ""), page("PC map", "map", ""),
		page("Terminal", "terminal", "")}
	pages := []*Slice{page("Settings", "settings", ""), page("Keys", "keys", ""), page("Your notes", "knowledge", ""),
		do("Machine menu", "menu", "", "Win + X"), group("This PC", "", pc), page("Go back", "goback", ""),
		page("What it has learned", "learned", ""), page("Your year", "year", "")}
	return []*Slice{
		of("box", "Ask or find", "", "", "Alt + Space"),
		page("Start", "start", "The Windows key"),
		do("Duskgrass", "field", "", "Win + ` or Ctrl + Alt + F"),
		group("Programs", "No program is on the bar or in a mode", apps),
		group("Files", "", []*Slice{page("Files", "drive", ""), do("Google Drive", "folder", "drive", ""), do("Notes folder", "folder", "notes", ""),
			page("Recycle Bin", "bin", ""), page("Send and receive", "send", "")}),
		do("Browser", "browser", "", ""),
		group("Pages", "", pages),
		group("Server", "No server is set up", server),
	}
}

func jobs(n Now) []*Slice {
	var l []*Slice
	for _, j := range n.Jobs {
		l = append(l, of("job", j, j, "", "Runs with no AI"))
	}
	return l
}

/* What is copied. Words are only read when a slice is chosen, so they are never shown here or sent to the page. */

type making struct {
	label, words string
	kinds        []string // every copied file must be one of these
	fewest       int
}

// What the converter makes of each kind, in the words it reads. The person's usual choices come first.
var makings = []making{
	{"Join into one PDF", "one pdf", []string{"pdf", "picture", "document"}, 2},
	{"To PDF", "convert to pdf", []string{"picture", "document"}, 1},
	{"To JPG", "convert to jpg", []string{"picture", "pdf"}, 1},
	{"To PNG", "convert to png", []string{"picture", "pdf"}, 1},
	{"To MP4", "convert to mp4", []string{"video"}, 1},
	{"To MP3", "convert to mp3", []string{"video", "sound"}, 1},
	{"To WAV", "convert to wav", []string{"sound"}, 1},
	{"To Word", "convert to docx", []string{"pdf", "document"}, 1},
	{"Make smaller", "make it smaller", []string{"picture", "pdf", "video"}, 1},
	{"Read the words", "read the text", []string{"picture", "pdf"}, 1},
}

// howMany says which files are meant.
func howMany(n Now) string {
	if len(n.Files) == 1 {
		return "1 file"
	}
	return fmt.Sprintf("%d files", len(n.Files))
}

func made(n Now) []*Slice {
	var kinds []string
	for _, f := range n.Files {
		kinds = append(kinds, f.Kind)
	}
	var l []*Slice
	for _, m := range makings {
		if len(n.Files) < m.fewest || !all(kinds, m.kinds) {
			continue
		}
		l = append(l, of("make", m.label, m.words, "", howMany(n)+", the new one goes beside it"))
	}
	return l
}

// The first ring of a set of files: up to five things to make of them from the top, then in places that stay put, where
// they can go.
const firstMakings = 5

func files(n Now) []*Slice {
	if len(n.Files) == 0 {
		return nil
	}
	folder, archive := false, false
	for _, f := range n.Files {
		folder = folder || f.Folder
		archive = len(n.Files) == 1 && f.Archive
	}
	m := made(n)
	out := make([]*Slice, Slots)
	copy(out[:firstMakings], m)
	more := []*Slice{}
	if len(m) > firstMakings {
		more = append(more, m[firstMakings:]...)
	}
	const apart = "These are from different folders"
	var move, copies []*Slice
	for _, p := range n.Places {
		move = append(move, of("move", p, p, "", "Moves "+howMany(n)+" there. Undo takes them back"))
		copies = append(copies, of("copy", p, p, "", "Copies "+howMany(n)+" there"))
	}
	if len(move) > 0 {
		move = append(move, group("Copy instead", "", copies))
	}
	send := []*Slice{of("send", "Phone, PC, printer or program", "", "", "Pick which on the next screen; it asks first"),
		of("claude", "Give to Claude", "", "", "Nothing is sent until you say what to do")}
	if folder || n.Off["send"] {
		send[0] = off(send[0].Label, "Only files can be sent. Zip a folder first")
	}
	out[5] = group("Move to", "No places are set up", move)
	out[6] = group("Send or give", "", send)
	if archive {
		more = append(more, of("unpack", "Unpack", "", "", "Into a folder beside it"))
	}
	more = append(more, of("zip", "Zip", "", "", howMany(n)+" into one"), of("show", "Open in Duskgrass", "", "", ""),
		of("bin", "To the Recycle Bin", "", "", "Asks first"))
	if n.Apart {
		out[5], out[6] = off("Move to", apart), off("Send or give", apart)
		kept := more[:0]
		for _, s := range more {
			if k := s.run.Kind; k != "zip" && k != "unpack" && k != "bin" && k != "show" {
				kept = append(kept, s)
			}
		}
		more = kept
	}
	out[7] = group("More", "Nothing else fits these", more)
	return out
}

func all(have, allowed []string) bool {
	for _, k := range have {
		if !strings.Contains(" "+strings.Join(allowed, " ")+" ", " "+k+" ") || k == "" {
			return false
		}
	}
	return len(have) > 0
}

func copied(n Now) []*Slice {
	if len(n.Files) > 0 {
		return files(n)
	}
	if !n.Text {
		return nil
	}
	return []*Slice{
		of("text", "Search the web", "web", "", ""),
		of("text", "Open as an address", "address", "", ""),
		of("text", "Download from this address", "download", "", "Asks first"),
		of("text", "Save as a note", "note", "", ""),
		of("text", "Remind me of this", "remind", "", ""),
		page("Earlier copies", "copied", ""),
		page("Send to a phone or PC", "send", "Choose it there"),
	}
}
