//go:build windows

package main

import (
	"cmp"
	"errors"
	"fmt"
	"math"
	"net/http"
	"os"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unsafe"

	"field/procs"
	"field/yes"

	"golang.org/x/sys/windows"
)

/* What is running now, in place of Task Manager. It is read only while somebody looks. */

// runner keeps the last reading, because how busy a program is shows only between two of them.
type runner struct {
	sync.Mutex
	last   []procs.Proc
	at     time.Time
	list   []procs.Program
	paths  map[uint32]procs.Proc // the file of each process is asked for once
	titles map[string]string
	gpu    *gpuMeter
	rest   *time.Timer
}

var runNow runner

// read gives the programs as they are now. The first reading takes two looks, half a second apart.
func (r *runner) read() []procs.Program {
	r.Lock()
	defer r.Unlock()
	if since := time.Since(r.at); since < 400*time.Millisecond {
		return r.list
	} else if since > 15*time.Second {
		if r.gpu == nil {
			r.gpu = newGPUMeter()
		}
		r.last, r.at = r.look(), time.Now()
		time.Sleep(500 * time.Millisecond)
	}
	if r.titles == nil {
		r.titles = map[string]string{}
	}
	if r.rest != nil {
		r.rest.Stop()
	}
	r.rest = time.AfterFunc(30*time.Second, r.forget)
	before, at := r.last, r.at
	r.last, r.at = r.look(), time.Now()
	r.list = procs.Group(r.last, before, r.at.Sub(at), runtime.NumCPU(), whoAmI(), func(path string) string {
		t, ok := r.titles[path]
		if !ok {
			t = describe(path)
			r.titles[path] = t
		}
		return t
	})
	return r.list
}

func (r *runner) forget() {
	r.Lock()
	defer r.Unlock()
	if time.Since(r.at) < 20*time.Second { // somebody looked again just now
		return
	}
	r.gpu.close()
	r.gpu, r.last, r.list, r.paths, r.titles, r.at = nil, nil, nil, nil, nil, time.Time{}
}

var whoAmI = sync.OnceValue(func() procs.Me {
	m := procs.Me{PID: uint32(os.Getpid()), WinDir: `C:\Windows`}
	windows.ProcessIdToSessionId(m.PID, &m.Session)
	if d, err := windows.GetSystemWindowsDirectory(); err == nil {
		m.WinDir = strings.TrimSuffix(d, `\`)
	}
	return m
})

func (r *runner) look() []procs.Proc {
	l := processes()
	on, stuck := map[uint32]int{}, map[uint32]bool{}
	hung := user32.NewProc("IsHungAppWindow")
	for _, w := range topWindows() {
		if !onTaskbar(w) {
			continue
		}
		var pid uint32
		windows.GetWindowThreadProcessId(w, &pid)
		on[pid]++
		if v, _ := call(hung, uintptr(w)); v != 0 {
			stuck[pid] = true
		}
	}
	busy, seen := r.gpu.read(), make(map[uint32]procs.Proc, len(l))
	for i := range l {
		p := &l[i]
		if old, ok := r.paths[p.PID]; ok && old.Start == p.Start {
			p.Path = old.Path
		} else {
			p.Path = pathOf(p.PID)
		}
		seen[p.PID] = *p
		p.Windows, p.Stuck, p.GPU = on[p.PID], stuck[p.PID], busy[p.PID]
	}
	r.paths = seen
	return l
}

// processes is Windows' own list.
func processes() []procs.Proc {
	var s procs.Snapshot // a fresh buffer each time, so none is held while nobody looks
	return s.Read()
}

func pathOf(pid uint32) string {
	p, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return ""
	}
	defer windows.CloseHandle(p)
	return imageOf(p)
}

func imageOf(p windows.Handle) string {
	b := make([]uint16, 1024)
	n := uint32(len(b))
	if windows.QueryFullProcessImageName(p, 0, &b[0], &n) != nil {
		return ""
	}
	return windows.UTF16ToString(b[:n])
}

/* ---------- closing and ending ---------- */

func runningNamed(name string) (*procs.Program, error) {
	return procs.Find(runNow.read(), name)
}

func windowsOf(p *procs.Program) (l []windows.HWND) {
	for _, w := range topWindows() {
		var pid uint32
		windows.GetWindowThreadProcessId(w, &pid)
		if onTaskbar(w) && slices.ContainsFunc(p.Procs, func(x procs.Proc) bool { return x.PID == pid }) {
			l = append(l, w)
		}
	}
	return l
}

// closeProgram asks a program to close, as its own cross does. It can still ask about what is not saved.
func closeProgram(name string) error {
	p, err := runningNamed(name)
	if err != nil {
		return err
	}
	if p.Keep != "" {
		return errors.New(p.Title + " stays open. " + p.Keep)
	}
	l := windowsOf(p)
	if len(l) == 0 {
		return errors.New(p.Title + " has no window to close. It can be ended instead")
	}
	const wmClose = 0x10
	for _, w := range l {
		if ok, _ := call(user32.NewProc("PostMessageW"), uintptr(w), wmClose, 0, 0); ok == 0 {
			return errors.New(p.Title + " runs with more rights than Duskgrass, so it can't be closed from here")
		}
	}
	return nil
}

func showProgram(name string) error {
	p, err := runningNamed(name)
	if err != nil {
		return err
	}
	if l := windowsOf(p); len(l) > 0 {
		openWindows() // so that it is on the list this checks
		return switchTo(strconv.FormatUint(uint64(l[0]), 36), false)
	}
	return errGone
}

// closePlan asks an AI from outside's close by the program's own name, and closes that one.
func closePlan(_ *hub, name string) (q yes.Question, run func() error, err error) {
	p, err := runningNamed(name)
	if err != nil {
		return q, nil, err
	}
	if p.Keep != "" {
		return q, nil, errors.New(p.Title + " stays open. " + p.Keep)
	}
	id := p.ID
	return yes.Question{Title: "Close " + p.Title + "?", Yes: "Close it"}, func() error { return closeProgram(id) }, nil
}

// endPlan ends exactly the processes that ran when the question was asked.
func endPlan(_ *hub, name string) (q yes.Question, run func() error, err error) {
	p, err := runningNamed(name)
	if err != nil {
		return q, nil, err
	}
	if p.Keep != "" {
		return q, nil, errors.New(p.Title + " can't be ended from here. " + p.Keep)
	}
	q = yes.Question{Title: "End " + p.Title + "?", Yes: "End it", Grave: true, Lines: []string{"Anything in it that is not saved is lost", "It uses " + sizeWords(int64(p.Mem)) + " of memory now"}}
	if p.Stuck {
		q.Lines = slices.Insert(q.Lines, 0, "It has stopped answering")
	}
	all, title := slices.Clone(p.Procs), p.Title
	slices.SortStableFunc(all, func(a, b procs.Proc) int { return cmp.Compare(a.Start, b.Start) }) // the first one often starts the others again
	return q, func() error {
		left := 0
		for _, x := range all {
			if end(x) != nil {
				left++
			}
		}
		if left > 0 {
			return fmt.Errorf("%s did not end. It may run with more rights than Duskgrass", title)
		}
		return nil
	}, nil
}

// end stops one process, and only if it still is the one that was meant.
func end(x procs.Proc) error {
	p, err := windows.OpenProcess(windows.PROCESS_TERMINATE|windows.PROCESS_QUERY_LIMITED_INFORMATION|windows.SYNCHRONIZE, false, x.PID)
	if err == windows.ERROR_INVALID_PARAMETER { // gone already
		return nil
	} else if err != nil {
		return err
	}
	defer windows.CloseHandle(p)
	var began, ended, kernel, user windows.Filetime
	if err = windows.GetProcessTimes(p, &began, &ended, &kernel, &user); err != nil {
		return err
	}
	if int64(began.HighDateTime)<<32|int64(began.LowDateTime) != x.Start {
		return nil // another process has its number now
	}
	var critical uint32
	if _, ok := call(kernel32.NewProc("IsProcessCritical"), uintptr(p), ptr(&critical)); ok && critical != 0 {
		return errUnknown // Windows would stop with it
	}
	err = windows.TerminateProcess(p, 1)
	if s, _ := windows.WaitForSingleObject(p, 3000); s == windows.WAIT_OBJECT_0 {
		return nil
	}
	return cmp.Or(err, errUnknown)
}

/* ---------- how busy the graphics are, for each process ---------- */

var pdhDLL = windows.NewLazySystemDLL("pdh.dll")

type gpuMeter struct{ query, engine uintptr }

func newGPUMeter() *gpuMeter {
	m := &gpuMeter{}
	if r, ok := call(pdhDLL.NewProc("PdhOpenQueryW"), 0, 0, ptr(&m.query)); !ok || r != 0 {
		return nil
	}
	if r, _ := call(pdhDLL.NewProc("PdhAddEnglishCounterW"), m.query, uintptr(unsafe.Pointer(u16(`\GPU Engine(*)\Utilization Percentage`))), 0, ptr(&m.engine)); r != 0 {
		m.close()
		return nil
	}
	return m
}

func (m *gpuMeter) close() {
	if m != nil {
		call(pdhDLL.NewProc("PdhCloseQuery"), m.query)
	}
}

// read counts the busiest engine of each process, as Task Manager does.
func (m *gpuMeter) read() map[uint32]float64 {
	use := map[uint32]float64{}
	if m == nil {
		return use
	}
	call(pdhDLL.NewProc("PdhCollectQueryData"), m.query)
	const asDouble, more = 0x8200, 0x800007D2
	var size, n uint32
	get := pdhDLL.NewProc("PdhGetFormattedCounterArrayW")
	if r, ok := call(get, m.engine, asDouble, ptr(&size), ptr(&n), 0); !ok || r != more || size == 0 {
		return use
	}
	size += 8192
	b := make([]uint64, size/8+1)
	if r, _ := call(get, m.engine, asDouble, ptr(&size), ptr(&n), uintptr(unsafe.Pointer(&b[0]))); r != 0 {
		return use
	}
	engines := map[string]float64{}
	for i := 0; i < int(n) && i*3+2 < len(b); i++ { // each is a name, a state and a number
		v := math.Float64frombits(b[i*3+2])
		if uint32(b[i*3+1]) > 1 || !(v > 0) {
			continue
		}
		name := windows.UTF16PtrToString(*(**uint16)(unsafe.Pointer(&b[i*3])))
		num, rest, _ := strings.Cut(strings.TrimPrefix(name, "pid_"), "_")
		pid, _ := strconv.ParseUint(num, 10, 32)
		key := num + rest
		engines[key] += v
		use[uint32(pid)] = max(use[uint32(pid)], engines[key])
	}
	runtime.KeepAlive(b)
	return use
}

func runningRoutes(mux *http.ServeMux, hidden func(http.ResponseWriter) bool, give func(http.ResponseWriter, any, error)) {
	mux.HandleFunc("GET /running", func(w http.ResponseWriter, r *http.Request) {
		if hidden(w) {
			return
		}
		l := runNow.read()
		used, total := memory()
		give(w, map[string]any{"programs": l, "used": used, "total": total}, nil)
	})
	mux.HandleFunc("GET /starts", func(w http.ResponseWriter, r *http.Request) {
		if !hidden(w) {
			give(w, starts(), nil)
		}
	})
}
