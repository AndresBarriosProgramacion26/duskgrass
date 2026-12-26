//go:build windows

package main

import (
	"errors"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

/* The windows that are open, as the taskbar would list them, so the page can switch between them. */

// Win is one open window.
type Win struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	App   string `json:"app"`
	Front bool   `json:"front"`
	wnd   windows.HWND
}

var inFront windows.HWND // kept by the one goroutine that lists the windows

var shown struct {
	sync.Mutex
	list []Win
}

var listCB = windows.NewCallback(func(w windows.HWND, out *[]windows.HWND) uintptr {
	*out = append(*out, w)
	return 1
})

// topWindows is front to back, so the last used come first.
func topWindows() (all []windows.HWND) {
	call(user32.NewProc("EnumWindows"), listCB, uintptr(unsafe.Pointer(&all)))
	return all
}

func openWindows() []Win {
	if f := windows.GetForegroundWindow(); onTaskbar(f) { // while the bar or Duskgrass is used, the window before it still counts
		inFront = f
	}
	l := []Win{}
	for _, w := range topWindows() {
		if !onTaskbar(w) {
			continue
		}
		b := make([]uint16, 300)
		call(user32.NewProc("GetWindowTextW"), uintptr(w), uintptr(unsafe.Pointer(&b[0])), 300)
		t, app := strings.TrimSpace(windows.UTF16ToString(b)), programOf(w)
		if class(w) == screenClass {
			app = "Browser" // it is Duskgrass's own program file, which would name it so
		}
		if t == "" { // some programs have none for a while; the taskbar lists them too
			t = app
		}
		if t == "" {
			continue
		}
		l = append(l, Win{strconv.FormatUint(uint64(w), 36), plainTitle(t, app), app, w == inFront, w})
	}
	shown.Lock()
	shown.list = l
	shown.Unlock()
	return l
}

func onTaskbar(w windows.HWND) bool {
	const toolWindow, appWindow, noActivate = wsExTool, 0x40000, 0x08000000
	if v, _ := call(user32.NewProc("IsWindowVisible"), uintptr(w)); v == 0 {
		return false
	}
	ex := long(w, gwlExStyle)
	owner, _ := call(user32.NewProc("GetWindow"), uintptr(w), 4)
	if ex&appWindow == 0 && (owner != 0 || ex&(toolWindow|noActivate) != 0) {
		return false
	}
	if gone, _ := call(user32.NewProc("GetPropW"), uintptr(w), uintptr(unsafe.Pointer(u16("ITaskList_Deleted")))); gone != 0 { // it asked to be left out
		return false
	}
	switch class(w) {
	case className, barClass, "Progman", "WorkerW":
		return false
	}
	var cloaked uint32 // on another desktop, or a Store app that is only asleep
	call(dwm.NewProc("DwmGetWindowAttribute"), uintptr(w), 14, uintptr(unsafe.Pointer(&cloaked)), 4)
	return cloaked == 0
}

var programs = map[string]string{} // path to the name the program gives itself; read by one goroutine only

// exeOf is the path of the program a window belongs to. Only its name is asked for, nothing in it is opened.
func exeOf(w windows.HWND) string {
	var pid uint32
	windows.GetWindowThreadProcessId(w, &pid)
	p, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return ""
	}
	defer windows.CloseHandle(p)
	b := make([]uint16, 1024)
	n := uint32(len(b))
	if windows.QueryFullProcessImageName(p, 0, &b[0], &n) != nil {
		return ""
	}
	return windows.UTF16ToString(b[:n])
}

func programOf(w windows.HWND) string {
	path := exeOf(w)
	if path == "" {
		return ""
	}
	base := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	if strings.EqualFold(base, "explorer") {
		return "Files"
	}
	if strings.EqualFold(base, "ApplicationFrameHost") {
		return "" // a frame around a Store app; its title already says which
	}
	name, ok := programs[path]
	if !ok {
		if name = describe(path); name == "" || len(name) > 40 {
			name = strings.ToUpper(base[:1]) + base[1:]
		}
		programs[path] = name
	}
	return name
}

// describe is the program's own description, as Task Manager shows it.
func describe(path string) string {
	n, err := windows.GetFileVersionInfoSize(path, nil)
	if err != nil || n == 0 {
		return ""
	}
	b := make([]byte, n)
	if windows.GetFileVersionInfo(path, 0, n, unsafe.Pointer(&b[0])) != nil {
		return ""
	}
	var lang *[2]uint16
	var size uint32
	if windows.VerQueryValue(unsafe.Pointer(&b[0]), `\VarFileInfo\Translation`, unsafe.Pointer(&lang), &size) != nil || size < 4 {
		return ""
	}
	hex := func(v uint16) string {
		s := strconv.FormatUint(uint64(v), 16)
		return strings.Repeat("0", 4-len(s)) + s
	}
	var text *uint16
	if windows.VerQueryValue(unsafe.Pointer(&b[0]), `\StringFileInfo\`+hex(lang[0])+hex(lang[1])+`\FileDescription`, unsafe.Pointer(&text), &size) != nil || size == 0 {
		return ""
	}
	return strings.TrimSpace(windows.UTF16PtrToString(text))
}

// plainTitle leaves out the program's name, which stands under the title, and never names a private browser page.
func plainTitle(t, app string) string {
	if low := strings.ToLower(t); strings.Contains(low, "private browsing") || strings.Contains(low, "inprivate") || strings.Contains(low, "incognito") {
		return "Private window"
	}
	for _, dash := range []string{" — ", " – ", " - "} {
		if i := strings.LastIndex(t, dash); i > 0 && app != "" {
			end := strings.ToLower(t[i+len(dash):])
			if a := strings.ToLower(app); strings.Contains(end, a) || strings.Contains(a, end) {
				return strings.TrimSpace(t[:i])
			}
		}
	}
	return t
}

// switchTo brings one of the listed windows to the front. From the bar, the window that is already there is put away instead.
func switchTo(id string, away bool) error {
	shown.Lock()
	defer shown.Unlock()
	for _, w := range shown.list {
		if w.ID != id {
			continue
		}
		if ok, _ := call(user32.NewProc("IsWindow"), uintptr(w.wnd)); ok == 0 {
			break
		}
		if v, _ := call(user32.NewProc("IsIconic"), uintptr(w.wnd)); away && w.Front && v == 0 && !isUp.Load() { // under Duskgrass it is shown, never put away
			call(user32.NewProc("ShowWindowAsync"), uintptr(w.wnd), swMinimise)
			return nil
		} else if v != 0 {
			call(user32.NewProc("ShowWindowAsync"), uintptr(w.wnd), swRestore)
		}
		call(user32.NewProc("SwitchToThisWindow"), uintptr(w.wnd), 1)
		if isUp.Load() { // it may count as in front already, and then nothing else would say to make way
			ask(wmYield)
		}
		return nil
	}
	return errGone
}

// closeWindow asks one listed window to close, the way its own close button does, so it can still ask about unsaved work.
func closeWindow(id string) error {
	shown.Lock()
	defer shown.Unlock()
	for _, w := range shown.list {
		if w.ID == id {
			if ok, _ := call(user32.NewProc("PostMessageW"), uintptr(w.wnd), 0x10, 0, 0); ok == 0 {
				return errors.New(w.App + " runs with more rights than Duskgrass, so it can't be closed from here")
			}
			return nil
		}
	}
	return errGone
}
