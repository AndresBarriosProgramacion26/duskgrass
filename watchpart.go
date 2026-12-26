//go:build windows

package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"field/clip"
	"field/flow"
	"field/part"
	"field/threat"
	"field/yes"

	"golang.org/x/sys/windows"
)

/* Watching for attacks (package threat). Fixed rules find; the person decides. Nothing is ended, deleted or paused by
   itself, nothing copied is kept, and no AI is asked here. While a game has the screen nothing is looked at, and a game
   or anti-cheat is never looked into or paused. */

var _ = plugIn(piece{
	Part: part.Part{ID: "watch", Name: "Watch for attacks", About: "Says when something looks like an attack or a scam. It never acts by itself", Slot: part.Feature,
		Touches: &part.Touches{Uses: []string{"clipboard"}, Run: []string{"powershell"}, Net: []string{"this-pc"}, Files: []string{"Documents:write", "Pictures:write", "Desktop:write", "Downloads"}}},
	actions: func() []action {
		return []action{
			{id: "watch-pause", private: true, level: asks, plan: pausePlan},
			{id: "watch-resume", private: true, level: asks, plan: resumePlan},
			{id: "watch-seen", private: true, do: plain(putAway)},
			{id: "watch-decoys", private: true, level: asks, plan: decoysPlan},
			{id: "watch-decoys-off", private: true, level: asks, plan: decoysOffPlan},
		}
	},
	routes: watchRoutes,
	start:  keepWatch,
})

var threats struct {
	sync.Mutex
	threat.Found
	paused map[uint32]int64 // PID to when it began
	fresh  func()           // tells the page
}

func found(n threat.Finding) {
	n.At = time.Now()
	threats.Lock()
	added, poke := threats.Add(n), threats.fresh
	threats.Unlock()
	if !added {
		return
	}
	if apart == "" {
		call(user32.NewProc("MessageBeep"), 0x30)
	}
	if poke != nil {
		poke()
	}
}

func short(s string) string {
	h := fnv.New64a()
	h.Write([]byte(s))
	return fmt.Sprintf("%x", h.Sum64())
}

// warnings puts what was found into the list of what waits.
func warnings() (l []flow.Item) {
	if !partOn("watch") {
		return nil
	}
	threats.Lock()
	defer threats.Unlock()
	for _, n := range threats.List() {
		l = append(l, flow.Item{Kind: "offer", Title: n.Title, Note: n.Why, Area: "privacy"})
	}
	return l
}

/* ---------- what is looked at ---------- */

// copied looks at a command that was just put on the clipboard, which is how a web page gets one pasted into Win+R.
func copied(text string) {
	if why := threat.Command(text); why != "" {
		found(threat.Finding{ID: "c" + short(text), Title: "Do not paste what was just copied", Why: why,
			Do: "Copy something else over it. Do not paste it into Run, a terminal or the address bar of a folder. A page that asks you to is a scam"})
	}
}

// commandLine is what a program was started with, when Windows lets the person read it.
func commandLine(pid uint32) string {
	p, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return ""
	}
	defer windows.CloseHandle(p)
	b := make([]uint16, 32<<10)
	var n uint32
	if windows.NtQueryInformationProcess(p, 60 /* ProcessCommandLineInformation */, unsafe.Pointer(&b[0]), uint32(len(b)*2), &n) != nil {
		return ""
	}
	return (*windows.NTUnicodeString)(unsafe.Pointer(&b[0])).String()
}

// lineOf is replaced by tests.
var lineOf = commandLine

// lookAtPrograms checks what started since the last look. looked remembers by number and start. It runs every two
// seconds, so it takes Windows' bare list; what the Running page reads is read only when something was found.
func lookAtPrograms(looked map[[2]int64]bool) {
	now := map[[2]int64]bool{}
	for _, x := range processList() {
		k := [2]int64{int64(x.PID), x.Start}
		now[k] = true
		if looked[k] || guarded(x.Name) || x.PID == uint32(os.Getpid()) {
			continue
		}
		looked[k] = true
		if why := warnsOf(lineOf(x.PID)); why != "" {
			found(threat.Finding{ID: fmt.Sprintf("p%d-%d", x.PID, x.Start), Title: titleOfProcess(x.PID, x.Name) + " is doing something that attacks do", Why: why, PID: x.PID, Start: x.Start,
				Do: "If you did not start this yourself, pause it, then scan with Windows Security"})
		}
	}
	for k := range looked {
		if !now[k] {
			delete(looked, k)
		}
	}
}

// titleOfProcess is the name the Running page gives the program a process belongs to.
func titleOfProcess(pid uint32, name string) string {
	for _, g := range runNow.read() {
		for _, x := range g.Procs {
			if x.PID == pid {
				return g.Title
			}
		}
	}
	return name
}

// lookAtDownloads checks the names of files that arrived.
func lookAtDownloads(dir string) {
	l, _ := os.ReadDir(dir)
	for _, e := range l {
		if why := threat.Download(e.Name()); why != "" && !e.IsDir() {
			found(threat.Finding{ID: "f" + short(e.Name()), Title: "A download is not what it looks like: " + e.Name(), Why: why,
				Do: "Do not open it. Delete it from Downloads if you did not mean to get a program"})
		}
	}
}

// starting tells of programs that newly start with Windows. The first look only learns what is there.
func lookAtStarting(known map[string]bool) {
	first := len(known) == 0
	known[""] = true
	for _, s := range starts() {
		if !known[s.ID] && !first && s.On && s.Keep == "" {
			found(threat.Finding{ID: "s" + s.ID, Title: s.Title + " now starts with Windows", Why: "Something added it to what starts by itself",
				Do: "If you did not just install it, switch it off under Speed"})
		}
		known[s.ID] = true
	}
}

// detections asks Defender what it has found lately. It is replaced by tests.
var detections = func() []string {
	ctx, stop := context.WithTimeout(context.Background(), 30*time.Second)
	defer stop()
	c := exec.CommandContext(ctx, powershell(), "-NoProfile", "-NonInteractive", "-Command",
		`Get-MpThreatDetection -ErrorAction SilentlyContinue | Where-Object { $_.InitialDetectionTime -gt (Get-Date).AddDays(-1) } | ForEach-Object { "$($_.DetectionID)" }`)
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
	out, err := c.Output()
	if err != nil {
		return nil
	}
	return strings.Fields(string(out))
}

func lookAtDefender() {
	for _, id := range detections() {
		found(threat.Finding{ID: "d" + id, Title: "Windows Security found something harmful today", Why: "Microsoft Defender reported it",
			Do: "Open Windows Security, Protection history, and see that it was removed"})
	}
}

/* ---------- decoys ---------- */

func decoyFile() string { return data("decoys" + apart + ".json") }

func decoys() (l []threat.Decoy) {
	if b, err := os.ReadFile(decoyFile()); err == nil {
		json.Unmarshal(b, &l)
	}
	return l
}

// decoyDirs is replaced by tests.
var decoyDirs = func() (l []string) {
	for _, id := range []*windows.KNOWNFOLDERID{windows.FOLDERID_Documents, windows.FOLDERID_Pictures, windows.FOLDERID_Desktop} {
		if d, err := windows.KnownFolderPath(id, 0); err == nil {
			l = append(l, d)
		}
	}
	return l
}

func hideFile(p string) {
	if u, err := windows.UTF16PtrFromString(p); err == nil {
		windows.SetFileAttributes(u, windows.FILE_ATTRIBUTE_HIDDEN|windows.FILE_ATTRIBUTE_SYSTEM)
	}
}

func lookAtDecoys() {
	if c := threat.Changed(decoys()); len(c) > 0 {
		found(threat.Finding{ID: "x" + short(strings.Join(c, "|")), Title: "Something is changing your files", Why: fmt.Sprintf("%d hidden decoy file(s) that nothing should touch were changed or removed", len(c)),
			Do: "If you are not moving or cleaning folders yourself: turn off Wi-Fi, look at the busiest programs under Speed and pause the one you don't know"})
	}
}

func decoysPlan(*hub, string) (q yes.Question, run func() error, err error) {
	if len(decoys()) > 0 {
		return q, nil, errors.New("The decoys are there already")
	}
	q = yes.Question{Title: "Put decoy files in your folders?", Yes: "Put them there", Lines: []string{
		"Two small hidden files each in Documents, Pictures and Desktop", "If a program changes them, Duskgrass warns you", "If those folders sync to a cloud, the decoys sync too", "You can take them away again here"}}
	return q, func() error {
		l, err := threat.Plant(decoyDirs(), hideFile)
		if err != nil {
			return err
		}
		b, _ := json.Marshal(l)
		if err := writeFile(decoyFile(), b); err != nil {
			threat.Remove(l)
			return errors.New("The list of decoys could not be written, so none were left")
		}
		return nil
	}, nil
}

func decoysOffPlan(*hub, string) (q yes.Question, run func() error, err error) {
	l := decoys()
	if len(l) == 0 {
		return q, nil, errors.New("There are no decoys here")
	}
	q = yes.Question{Title: "Take the decoy files away?", Yes: "Take them away", Lines: []string{"Duskgrass then can't notice files being rewritten this way", "A decoy that something changed stays, to be looked at"}}
	return q, func() error {
		threat.Remove(l)
		return os.Remove(decoyFile())
	}, nil
}

/* ---------- pausing, only ever by the person's press ---------- */

var (
	ntdll         = windows.NewLazySystemDLL("ntdll.dll")
	suspendProc   = ntdll.NewProc("NtSuspendProcess")
	resumeProc    = ntdll.NewProc("NtResumeProcess")
	suspendResume = uint32(0x0800) // PROCESS_SUSPEND_RESUME
)

// hold pauses or resumes one program, and only if it still is the one that was meant.
func hold(pid uint32, start int64, proc *windows.LazyProc) error {
	p, err := windows.OpenProcess(suspendResume|windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return errors.New("It is gone, or it runs with more rights than Duskgrass")
	}
	defer windows.CloseHandle(p)
	var began, ended, kernel, user windows.Filetime
	if err = windows.GetProcessTimes(p, &began, &ended, &kernel, &user); err != nil {
		return err
	}
	if int64(began.HighDateTime)<<32|int64(began.LowDateTime) != start {
		return errors.New("That program has already ended")
	}
	var critical uint32
	if _, ok := call(kernel32.NewProc("IsProcessCritical"), uintptr(p), ptr(&critical)); ok && critical != 0 {
		return errors.New("Windows can't run without it, so it is left alone")
	}
	if r, _, _ := proc.Call(uintptr(p)); int32(r) < 0 {
		return errors.New("Windows did not do that")
	}
	return nil
}

func finding(id string) (threat.Finding, error) {
	threats.Lock()
	defer threats.Unlock()
	n, ok := threats.Get(id)
	if !ok || n.PID == 0 {
		return n, errUnknown
	}
	return n, nil
}

func pausePlan(_ *hub, id string) (q yes.Question, run func() error, err error) {
	n, err := finding(id)
	if err != nil {
		return q, nil, err
	}
	if playing() {
		return q, nil, errors.New("That waits while a game has the screen")
	}
	q = yes.Question{Title: "Pause this program?", Yes: "Pause it", Lines: []string{n.Title, n.Why, "Nothing is closed or lost. Resume lets it carry on"}}
	return q, func() error {
		if err := hold(n.PID, n.Start, suspendProc); err != nil {
			return err
		}
		threats.Lock()
		defer threats.Unlock()
		if threats.paused == nil {
			threats.paused = map[uint32]int64{}
		}
		threats.paused[n.PID] = n.Start
		return nil
	}, nil
}

func resumePlan(_ *hub, id string) (q yes.Question, run func() error, err error) {
	n, err := finding(id)
	if err != nil {
		return q, nil, err
	}
	q = yes.Question{Title: "Let it carry on?", Yes: "Resume it", Grave: true, Lines: []string{n.Title, "Only do this if you know what it is"}}
	return q, func() error {
		if err := hold(n.PID, n.Start, resumeProc); err != nil {
			return err
		}
		threats.Lock()
		delete(threats.paused, n.PID)
		threats.Unlock()
		return nil
	}, nil
}

func putAway(id string) error {
	threats.Lock()
	defer threats.Unlock()
	if n, ok := threats.Get(id); ok && threats.paused[n.PID] == n.Start && n.PID != 0 {
		return errors.New("That program is still paused. Resume or end it first")
	}
	threats.Drop(id)
	return nil
}

/* ---------- the watch ---------- */

func keepWatch() {
	if apart != "" {
		return // a test copy doesn't read what the person copies or runs
	}
	looked, known := map[[2]int64]bool{}, map[string]bool{}
	seq := clip.Count() // what was copied before is left alone
	downloads, _ := windows.KnownFolderPath(windows.FOLDERID_Downloads, 0)
	var slow, slowest time.Time
	for range time.Tick(2 * time.Second) {
		if !partOn("watch") || playing() {
			continue
		}
		if n := clip.Count(); n != seq {
			seq = n
			if text, ok := clip.Read(); ok {
				copied(text)
			}
		}
		lookAtPrograms(looked)
		if time.Since(slow) > 20*time.Second {
			slow = time.Now()
			lookAtDecoys()
			lookAtStarting(known)
			if downloads != "" {
				lookAtDownloads(filepath.Clean(downloads))
			}
		}
		if time.Since(slowest) > 10*time.Minute {
			slowest = time.Now()
			lookAtDefender()
		}
	}
}

/* ---------- the page ---------- */

type watchRow struct {
	threat.Finding
	Pause  bool `json:"pause,omitempty"`
	Paused bool `json:"paused,omitempty"`
}

type watchView struct {
	List   []watchRow `json:"list"`
	Decoys bool       `json:"decoys"`
}

func shownThreats() watchView {
	v := watchView{List: []watchRow{}, Decoys: len(decoys()) > 0}
	threats.Lock()
	defer threats.Unlock()
	for _, n := range threats.List() {
		p := n.PID != 0 && threats.paused[n.PID] == n.Start
		v.List = append(v.List, watchRow{n, n.PID != 0 && !p, p})
	}
	return v
}

func watchRoutes(h *hub, handle func(string, http.HandlerFunc), hidden func(http.ResponseWriter) bool, give func(http.ResponseWriter, any, error)) {
	threats.Lock()
	threats.fresh = h.poke
	threats.Unlock()
	handle("GET /watch", func(w http.ResponseWriter, r *http.Request) {
		if !hidden(w) {
			give(w, shownThreats(), nil)
		}
	})
	handle("POST /watch/scam", func(w http.ResponseWriter, r *http.Request) {
		if hidden(w) {
			return
		}
		var b struct{ Text string }
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&b) != nil || strings.TrimSpace(b.Text) == "" {
			http.Error(w, "Paste the message first", 400)
			return
		}
		give(w, h.scam(r.Context(), b.Text), nil)
	})
}

type scamView struct {
	threat.Verdict
	Wants  string `json:"wants,omitempty"`  // as the small AI puts it
	Thinks string `json:"thinks,omitempty"` // and its opinion, which changes nothing above
}

// askModel is replaced by tests.
var askModel = func(ctx context.Context, text string) (string, error) {
	a, err := theAI(ctx, "")
	if err != nil {
		return "", err
	}
	return a.Chat(ctx, threat.ModelTask, threat.Ask(text), json.RawMessage(threat.ModelSchema), 4096)
}

// scam weighs a pasted message. Nothing of it is kept or leaves this PC, and the rules answer without any model.
func (h *hub) scam(ctx context.Context, text string) (v scamView) {
	v.Verdict = threat.Message(text)
	if playing() {
		return v
	}
	ctx, stop := context.WithTimeout(ctx, 40*time.Second)
	defer stop()
	if said, err := askModel(ctx, text); err == nil {
		v.Wants, v.Thinks = threat.Model(said)
	}
	return v
}

// ownStarted holds what Duskgrass itself has started that reads like an attack: an administrator's script, encoded and
// with no window. Only the very same words are let past, and whoever runs those does no more than Duskgrass does.
var ownStarted sync.Map

// warnsOf is why a running command line is warned about, or "".
func warnsOf(line string) string {
	own := false
	ownStarted.Range(func(args, _ any) bool {
		own = strings.HasSuffix(strings.TrimSpace(line), " "+args.(string))
		return !own
	})
	if own {
		return ""
	}
	return threat.Command(line)
}
