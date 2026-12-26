//go:build windows

package main

// A terminal inside Duskgrass, for this PC and for the person's own server. Windows' own pseudo console runs the shell
// and the page draws what it says. Only the person types into it: no AI and no action reaches these addresses.

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"field/server"
)

const (
	mostTerms = 4
	mostKept  = 256 << 10 // of what a shell said, shown again when the page is opened again
)

type term struct {
	ID    int    `json:"id"`
	Title string `json:"title"`
	Done  bool   `json:"done"` // the shell has ended

	mu      sync.Mutex
	kept    []byte
	said    int64         // bytes ever said
	changed chan struct{} // closed when there is more, or the shell ends
	in      windows.Handle
	console windows.Handle
	process windows.Handle
}

var terms struct {
	sync.Mutex
	list []*term
	last int
}

func (t *term) add(b []byte) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.kept = append(t.kept, b...)
	if len(t.kept) > mostKept+mostKept/4 {
		t.kept = append([]byte(nil), t.kept[len(t.kept)-mostKept:]...)
	}
	t.said += int64(len(b))
	t.wake()
}

func (t *term) wake() { // locked
	close(t.changed)
	t.changed = make(chan struct{})
}

// after gives what was said from byte n on, the new n, whether the shell ended, and a channel that closes on news.
func (t *term) after(n int64) ([]byte, int64, bool, <-chan struct{}) {
	t.mu.Lock()
	defer t.mu.Unlock()
	start := t.said - int64(len(t.kept))
	if n < start {
		n = start
	}
	return append([]byte(nil), t.kept[n-start:]...), t.said, t.Done, t.changed
}

func (t *term) write(s string) error {
	t.mu.Lock()
	in, done := t.in, t.Done
	t.mu.Unlock()
	if done || s == "" {
		return nil
	}
	var n uint32
	if windows.WriteFile(in, []byte(s), &n, nil) != nil {
		return errors.New("The shell is not listening")
	}
	return nil
}

func fit(cols, rows int) windows.Coord {
	return windows.Coord{X: int16(min(max(cols, 20), 500)), Y: int16(min(max(rows, 5), 200))}
}

func (t *term) size(cols, rows int) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if !t.Done {
		windows.ResizePseudoConsole(t.console, fit(cols, rows))
	}
}

// end closes the console; Windows then ends what was running in it.
func (t *term) end() {
	t.mu.Lock()
	c := t.console
	t.console = 0
	t.Done = true
	in := t.in
	t.in = 0
	t.wake()
	t.mu.Unlock()
	if in != 0 {
		windows.CloseHandle(in)
	}
	if c != 0 {
		windows.ClosePseudoConsole(c) // waits for the last words to be read
	}
}

// startTerm runs one command line in a new pseudo console.
func startTerm(title, line, dir string, cols, rows int) (*term, error) {
	refused := errors.New("Windows could not start a terminal")
	var inR, inW, outR, outW windows.Handle
	if windows.CreatePipe(&inR, &inW, nil, 0) != nil {
		return nil, refused
	}
	if windows.CreatePipe(&outR, &outW, nil, 0) != nil {
		windows.CloseHandle(inR)
		windows.CloseHandle(inW)
		return nil, refused
	}
	var console windows.Handle
	err := windows.CreatePseudoConsole(fit(cols, rows), inR, outW, 0, &console)
	windows.CloseHandle(inR) // the console has its own
	windows.CloseHandle(outW)
	fail := func() (*term, error) {
		if console != 0 {
			windows.ClosePseudoConsole(console)
		}
		windows.CloseHandle(inW)
		windows.CloseHandle(outR)
		return nil, refused
	}
	if err != nil {
		return fail()
	}
	attrs, err := windows.NewProcThreadAttributeList(1)
	if err != nil {
		return fail()
	}
	defer attrs.Delete()
	// this attribute takes the console's handle itself, not where it is kept
	if attrs.Update(windows.PROC_THREAD_ATTRIBUTE_PSEUDOCONSOLE, *(*unsafe.Pointer)(unsafe.Pointer(&console)), unsafe.Sizeof(console)) != nil {
		return fail()
	}
	si := windows.StartupInfoEx{ProcThreadAttributeList: attrs.List()}
	si.Cb = uint32(unsafe.Sizeof(si))
	// A window program has no handles of its own and the shell gets the console's. Started with its output sent
	// somewhere, ours would be passed on in their place, so then they are withheld.
	if h, err := windows.GetStdHandle(windows.STD_OUTPUT_HANDLE); err == nil && h != 0 && h != windows.InvalidHandle {
		si.Flags = windows.STARTF_USESTDHANDLES
	}
	var pi windows.ProcessInformation
	var cwd *uint16
	if dir != "" {
		cwd = u16(dir)
	}
	if windows.CreateProcess(nil, u16(line), nil, nil, false, windows.EXTENDED_STARTUPINFO_PRESENT, nil, cwd, &si.StartupInfo, &pi) != nil {
		return fail()
	}
	windows.CloseHandle(pi.Thread)
	t := &term{Title: title, changed: make(chan struct{}), in: inW, console: console, process: pi.Process}
	go func() { // what it says, until the console is closed
		b := make([]byte, 16<<10)
		for {
			var n uint32
			if windows.ReadFile(outR, b, &n, nil) != nil || n == 0 {
				break
			}
			t.add(b[:n])
		}
		windows.CloseHandle(outR)
	}()
	go func() {
		windows.WaitForSingleObject(t.process, windows.INFINITE)
		windows.CloseHandle(t.process)
		time.Sleep(200 * time.Millisecond) // its last lines
		t.end()
	}()
	return t, nil
}

// quoted is one command line, each part kept as one argument.
func quoted(exe string, args ...string) string {
	line := windows.EscapeArg(exe)
	for _, a := range args {
		line += " " + windows.EscapeArg(a)
	}
	return line
}

// shellLine says what a new terminal runs, where it starts and what it is called.
func shellLine(where, dir string) (title, line, start string, err error) {
	switch where {
	case "here":
		exe, e := exec.LookPath("pwsh.exe")
		if e != nil || !filepath.IsAbs(exe) {
			exe = filepath.Join(os.Getenv("SystemRoot"), `System32\WindowsPowerShell\v1.0\powershell.exe`)
		}
		title, start = "This PC", os.Getenv("USERPROFILE")
		if dir != "" {
			if start, err = folderPath(dir); err != nil {
				return
			}
			title = filepath.Base(start)
		}
		return title, quoted(exe, "-NoLogo"), start, nil
	case "server":
		set := serverSet()
		args, e := server.Shell(set.Host)
		if e != nil {
			err = e
			return
		}
		if set.Key != "" {
			if !filepath.IsAbs(set.Key) || !exists(set.Key) {
				err = errors.New("The key in server.json is not there")
				return
			}
			args = append([]string{"-i", set.Key}, args...)
		}
		exe, e := sshExe()
		if e != nil {
			err = e
			return
		}
		return "Server", quoted(exe, args...), "", nil
	}
	err = errUnknown
	return
}

func openTerm(where, dir string, cols, rows int) (*term, error) {
	title, line, start, err := shellLine(where, dir)
	if err != nil {
		return nil, err
	}
	terms.Lock()
	defer terms.Unlock()
	if len(terms.list) >= mostTerms {
		return nil, fmt.Errorf("%d terminals are open. Close one first", mostTerms)
	}
	t, err := startTerm(title, line, start, cols, rows)
	if err != nil {
		return nil, err
	}
	terms.last++
	t.ID = terms.last
	terms.list = append(terms.list, t)
	return t, nil
}

func findTerm(id int) *term {
	terms.Lock()
	defer terms.Unlock()
	for _, t := range terms.list {
		if t.ID == id {
			return t
		}
	}
	return nil
}

func closeTerm(id int) {
	t := findTerm(id)
	if t == nil {
		return
	}
	terms.Lock()
	terms.list = slices.DeleteFunc(terms.list, func(x *term) bool { return x == t })
	terms.Unlock()
	go t.end()
}

type termView struct {
	ID    int    `json:"id"`
	Title string `json:"title"`
	Done  bool   `json:"done"`
}

func termList() []termView {
	terms.Lock()
	defer terms.Unlock()
	l := []termView{}
	for _, t := range terms.list {
		t.mu.Lock()
		l = append(l, termView{t.ID, t.Title, t.Done})
		t.mu.Unlock()
	}
	return l
}

func (h *hub) termRoutes(mux *http.ServeMux, hidden func(http.ResponseWriter) bool, give func(http.ResponseWriter, any, error)) {
	mux.HandleFunc("GET /term", func(w http.ResponseWriter, r *http.Request) {
		if hidden(w) {
			return
		}
		give(w, map[string]any{"list": termList(), "server": serverSet().Host != ""}, nil)
	})
	mux.HandleFunc("POST /term", func(w http.ResponseWriter, r *http.Request) {
		if hidden(w) {
			return
		}
		var b struct {
			What, Where, Dir, Data string
			ID, Cols, Rows         int
		}
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 128<<10)).Decode(&b) != nil {
			http.Error(w, "bad request", 400)
			return
		}
		if b.What == "open" {
			t, err := openTerm(b.Where, b.Dir, b.Cols, b.Rows)
			if err != nil {
				give(w, nil, err)
				return
			}
			give(w, map[string]int{"id": t.ID}, nil)
			return
		}
		t := findTerm(b.ID)
		var err error
		switch {
		case t == nil:
			err = errors.New("That terminal is closed")
		case b.What == "type":
			err = t.write(b.Data)
		case b.What == "size":
			t.size(b.Cols, b.Rows)
		case b.What == "close":
			closeTerm(b.ID)
		default:
			err = errUnknown
		}
		give(w, map[string]bool{"ok": true}, err)
	})
	// What the shell says, from the start of what is kept and then as it comes.
	mux.HandleFunc("GET /term/out", func(w http.ResponseWriter, r *http.Request) {
		if hidden(w) {
			return
		}
		id, _ := strconv.Atoi(r.URL.Query().Get("id"))
		t := findTerm(id)
		if t == nil {
			http.Error(w, "nothing to show", 404)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-store")
		fmt.Fprint(w, ": hello\n\n")
		var n int64
		for {
			b, next, done, more := t.after(n)
			n = next
			h.mu.Lock()
			hide := h.set.Hide
			h.mu.Unlock()
			if hide {
				return
			}
			if len(b) > 0 {
				fmt.Fprintf(w, "data: %s\n\n", base64.StdEncoding.EncodeToString(b))
			}
			if done {
				fmt.Fprint(w, "event: end\ndata: \n\n")
			}
			http.NewResponseController(w).Flush()
			if done {
				return
			}
			select {
			case <-more:
				time.Sleep(8 * time.Millisecond) // a burst goes as one piece
			case <-r.Context().Done():
				return
			case <-time.After(15 * time.Second):
				fmt.Fprint(w, ": here\n\n")
			}
		}
	})
}
