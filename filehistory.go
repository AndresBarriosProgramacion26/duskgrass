//go:build windows

package main

// Earlier versions of the person's own files, kept on this PC with no account (package versions). Off until the person turns
// it on. Then every save in Documents and on the Desktop leaves a copy, so a file can come back as it was. The other half of
// going back, taking an update back, is in goback.go.

import (
	"context"
	"errors"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	changelog "field/history"
	"field/versions"
	"field/yes"

	"golang.org/x/sys/windows"
)

var versionStore = sync.OnceValue(func() *versions.Store { return versions.New(data("versions" + apart)) })

// versionedFolders are the folders whose files are copied.
var versionedFolders = func() (out []string) {
	for _, id := range []*windows.KNOWNFOLDERID{windows.FOLDERID_Documents, windows.FOLDERID_Desktop} {
		if p, err := windows.KnownFolderPath(id, 0); err == nil {
			out = append(out, p)
		}
	}
	return out
}

// inCloud says that a file is only in a cloud drive: reading it would download it.
func inCloud(i fs.FileInfo) bool {
	d, ok := i.Sys().(*syscall.Win32FileAttributeData)
	return ok && d.FileAttributes&(windows.FILE_ATTRIBUTE_OFFLINE|windows.FILE_ATTRIBUTE_RECALL_ON_DATA_ACCESS) != 0
}

var copying struct {
	sync.Mutex
	stop windows.Handle // signalled to end the watching; 0 when nothing watches
	left versions.Left  // what the last look through the folders could not keep
}

// lookAgain asks for a look through every folder: changes were more than could be taken in, or the copies were cleared.
var lookAgain atomic.Bool

// copyFiles starts or ends the watching, as the person's settings say.
func (h *hub) copyFiles() {
	askStops() // early, so that the answer is there when the page is opened
	h.mu.Lock()
	on := h.set.Versions && !h.set.NoVersions
	h.mu.Unlock()
	copying.Lock()
	defer copying.Unlock()
	if on == (copying.stop != 0) {
		return
	}
	if !on {
		windows.SetEvent(copying.stop) // each watcher sees it and leaves; the handle stays open for them
		copying.stop = 0
		return
	}
	stop, err := windows.CreateEvent(nil, 1, 0, nil)
	if err != nil {
		faultSaid("Earlier versions of files could not be started")
		return
	}
	copying.stop = stop
	changed := make(chan string, 256)
	for _, dir := range versionedFolders() {
		go watchFolder(dir, stop, changed)
	}
	go copyAsSaved(stop, changed)
}

func stopped(stop windows.Handle) bool {
	s, _ := windows.WaitForSingleObject(stop, 0)
	return s == windows.WAIT_OBJECT_0
}

// copyAsSaved copies each changed file once it has been still for a second, and no oftener than once a minute, so
// that a program that saves all the time does not fill the room. An empty name asks for a look through everything, which
// also finds what changed while Duskgrass was not running. Nothing is copied while a game is up.
func copyAsSaved(stop windows.Handle, changed <-chan string) {
	due, last := map[string]time.Time{}, map[string]time.Time{}
	lookAgain.Store(true)
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for !stopped(stop) {
		select {
		case path := <-changed:
			when := time.Now().Add(time.Second)
			if t, ok := last[path]; ok && t.Add(time.Minute).After(when) {
				when = t.Add(time.Minute)
			}
			due[path] = when
		case now := <-tick.C:
			if len(due) == 0 && !lookAgain.Load() || playing() { // nothing waits, so the windows are not looked through
				continue
			}
			if lookAgain.Swap(false) {
				left := versionStore().Scan(versionedFolders(), inCloud, func() bool { return stopped(stop) })
				copying.Lock()
				copying.left = left
				copying.Unlock()
			}
			for path, when := range due {
				if now.Before(when) {
					continue
				}
				delete(due, path)
				if i, err := os.Lstat(path); err != nil || !i.Mode().IsRegular() || inCloud(i) {
					continue
				}
				if made, err := versionStore().Keep(path); made {
					last[path] = now
				} else if err != nil && !errors.Is(err, versions.ErrLarge) && !errors.Is(err, versions.ErrFull) {
					due[path] = now.Add(time.Minute) // open or still being written
				}
			}
		}
	}
}

// watchFolder names every file that changes under dir.
func watchFolder(dir string, stop windows.Handle, changed chan<- string) {
	name, err := windows.UTF16PtrFromString(dir)
	if err != nil {
		return
	}
	h, err := windows.CreateFile(name, windows.FILE_LIST_DIRECTORY, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, nil,
		windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS|windows.FILE_FLAG_OVERLAPPED, 0)
	if err != nil {
		return
	}
	defer windows.CloseHandle(h)
	done, err := windows.CreateEvent(nil, 1, 0, nil)
	if err != nil {
		return
	}
	defer windows.CloseHandle(done)
	buf := make([]uint32, 16<<10) // the answers must start on a four-byte edge
	raw := unsafe.Slice((*byte)(unsafe.Pointer(&buf[0])), len(buf)*4)
	say := func(s string) {
		select {
		case changed <- s:
		default:
			lookAgain.Store(true)
		}
	}
	for {
		o := windows.Overlapped{HEvent: done}
		windows.ResetEvent(done)
		if err := windows.ReadDirectoryChanges(h, &raw[0], uint32(len(raw)), true,
			windows.FILE_NOTIFY_CHANGE_FILE_NAME|windows.FILE_NOTIFY_CHANGE_LAST_WRITE|windows.FILE_NOTIFY_CHANGE_SIZE, nil, &o, 0); err != nil {
			return
		}
		var n uint32
		if i, err := windows.WaitForMultipleObjects([]windows.Handle{stop, done}, false, windows.INFINITE); err != nil || i != windows.WAIT_OBJECT_0+1 {
			windows.CancelIoEx(h, &o)
			windows.GetOverlappedResult(h, &o, &n, true) // the buffer is Windows' until this answers
			return
		}
		if windows.GetOverlappedResult(h, &o, &n, false) != nil {
			return
		}
		if n == 0 { // more changed than fits: look through everything
			lookAgain.Store(true)
			continue
		}
		for at := uint32(0); ; {
			e := (*windows.FileNotifyInformation)(unsafe.Pointer(&raw[at]))
			rel := windows.UTF16ToString(unsafe.Slice(&e.FileName, e.FileNameLength/2))
			if !leftAlone(rel) && e.Action != windows.FILE_ACTION_REMOVED && e.Action != windows.FILE_ACTION_RENAMED_OLD_NAME {
				path := filepath.Join(dir, rel)
				if i, err := os.Lstat(path); err == nil && i.IsDir() && e.Action != windows.FILE_ACTION_MODIFIED {
					lookAgain.Store(true) // a folder that was moved in brings files that are not named one by one
				} else {
					say(path)
				}
			}
			if e.NextEntryOffset == 0 {
				break
			}
			at += e.NextEntryOffset
		}
	}
}

func leftAlone(rel string) bool {
	parts := strings.Split(rel, `\`)
	for i, p := range parts {
		if versions.Skip(p, i < len(parts)-1) {
			return true
		}
	}
	return false
}

/* ---------- turning it on and off ---------- */

func versionsPlan(on bool) func(*hub, string) (yes.Question, func() error, error) {
	return func(h *hub, _ string) (yes.Question, func() error, error) {
		set := func() error {
			h.mu.Lock()
			h.set.Versions = on
			if on {
				h.set.NoVersions = false
			}
			s := h.set
			h.mu.Unlock()
			err := s.save()
			h.copyFiles()
			return err
		}
		if !on {
			return yes.Question{Title: "Stop keeping earlier versions?", Lines: []string{"No more copies are made", "The copies already kept stay until you clear them under Settings"}, Yes: "Stop"}, set, nil
		}
		return yes.Question{Title: "Keep earlier versions of your files?", Lines: append(append([]string{}, versionedFolders()...),
			"Each save leaves a copy on this PC, with no account",
			"Copies take at most "+sizeWords(versions.All)+". The oldest go first, never a file's newest",
			"Files over "+sizeWords(versions.Each)+" and files only in a cloud drive are not kept",
			"Work you have not saved can't be brought back"), Yes: "Keep them"}, set, nil
	}
}

func fileBackPlan(_ *hub, id string) (q yes.Question, run func() error, err error) {
	v, ok := versionStore().Find(id)
	if !ok {
		return q, nil, errors.New("That version is no longer kept")
	}
	now := "What it holds now is copied first, so you can come back to it"
	if _, err := os.Lstat(v.Path); err != nil {
		now = "It is put back where it was"
	}
	return yes.Question{Title: "Put " + filepath.Base(v.Path) + " back as it was on " + v.At.Local().Format("2 Jan at 15:04:05") + "?",
		Lines: []string{v.Path, now, "Close it first"}, Yes: "Put it back", Done: filepath.Base(v.Path) + " is back"}, func() error {
		err := versionStore().Restore(id)
		if err == nil {
			noteCheck("undo")
		}
		return err
	}, nil
}

func forgetVersionsPlan(*hub, string) (yes.Question, func() error, error) {
	return yes.Question{Title: "Clear the earlier versions of your files?", Lines: []string{"Every kept copy is removed from this PC. Your files stay as they are"}, Yes: "Clear them", Grave: true},
		func() error {
			defer lookAgain.Store(true) // so that there is something to go back to from the next change
			return versionStore().Clear()
		}, nil
}

/* ---------- after the PC stopped without shutting down ---------- */

const lastStops = `$ErrorActionPreference='Stop'
Get-WinEvent -FilterHashtable @{LogName='System'; ProviderName='Microsoft-Windows-Kernel-Power'; Id=41; StartTime=(Get-Date).AddDays(-7)} -MaxEvents 3 -ErrorAction SilentlyContinue | ForEach-Object { $_.TimeCreated.ToUniversalTime().ToString('o') }`

// stops is when Windows noted, at a start, that it had not shut down before. It is asked once in a run, beside everything
// else, as the answer takes seconds and can't change until the PC starts again. Until it has come, the page says nothing.
var (
	stops      atomic.Pointer[[]time.Time]
	stopsAsked sync.Once
)

func askStops() {
	stopsAsked.Do(func() {
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			s, err := powershellSays(ctx, lastStops)
			if err != nil {
				return
			}
			out := []time.Time{}
			for _, f := range strings.Fields(s) {
				if t, err := time.Parse(time.RFC3339Nano, f); err == nil {
					out = append(out, t)
				}
			}
			stops.Store(&out)
		}()
	})
}

func (h *hub) fileHistory(query string) versions.HistoryShown {
	h.mu.Lock()
	out := versions.HistoryShown{On: h.set.Versions && !h.set.NoVersions, Files: []versions.FileShown{}}
	h.mu.Unlock()
	if query == "" {
		out.Checks = checksByMonth(changelog.Read(historyDir()), time.Now())
	}
	for _, f := range versionStore().List(query, 60) {
		out.Files = append(out.Files, versions.Show(f, f.Versions, sizeWords))
	}
	copying.Lock()
	left := copying.left
	copying.Unlock()
	notes := []string{}
	for _, n := range []struct {
		count int
		why   string
	}{{left.Large, "too large"}, {left.Full, "no room left"}, {left.Unread, "could not be read"}} {
		if n.count > 0 {
			notes = append(notes, strconv.Itoa(n.count)+" "+n.why)
		}
	}
	if len(notes) > 0 {
		out.Note = "Not kept, so there is no way back for them: " + strings.Join(notes, ", ")
	}
	askStops()
	if l := stops.Load(); l != nil && len(*l) > 0 && query == "" {
		at := slices.MaxFunc(*l, time.Time.Compare)
		for _, f := range versionStore().List("", 100000) {
			i := slices.IndexFunc(f.Versions, func(v versions.Version) bool { return v.At.Before(at) })
			if i >= 0 && f.Versions[i].At.After(at.Add(-12*time.Hour)) && len(out.Last) < 8 {
				out.Last = append(out.Last, versions.Show(f, f.Versions[i:], sizeWords))
			}
		}
		out.Stopped = at.Local().Format("2 Jan at 15:04")
	}
	return out
}

func (h *hub) fileHistoryRoutes(mux *http.ServeMux, hidden func(http.ResponseWriter) bool, give func(http.ResponseWriter, any, error)) {
	mux.HandleFunc("GET /filehistory", func(w http.ResponseWriter, r *http.Request) {
		if !hidden(w) {
			give(w, h.fileHistory(r.URL.Query().Get("q")), nil)
		}
	})
}
