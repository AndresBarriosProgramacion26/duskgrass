//go:build windows

package main

import (
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"field/fallback"
	"field/vitals"
	"github.com/wailsapp/go-webview2/pkg/edge"

	"golang.org/x/sys/windows"
)

/* The bar in place of the Windows taskbar. Explorer's taskbar is only hidden, never removed: a second Duskgrass process
   (--guard) does nothing but wait for this one to end, however it ends, and then shows the taskbar again. */

const (
	barClass  = "FieldBar"
	barHeight = 48
	wmPeek    = 0x8004 // show the Windows taskbar for a moment, for its small icons
	wmTray    = 0x8005 // Explorer showed its taskbar by itself
	wmBarOn   = 0x8006
	wmBarOff  = 0x8007
	wmSettle  = 0x8008 // the page is there: the cover over sign-in can go
)

type appBar struct {
	size     uint32
	wnd      windows.HWND
	callback uint32
	edge     uint32
	l, t     int32
	r, b     int32
	param    uintptr
}

func appBarMessage(msg uintptr, a *appBar) uintptr {
	b := *a // its own copy, which stays where it is while Windows uses it
	b.size = uint32(unsafe.Sizeof(b))
	r, _ := call(windows.NewLazySystemDLL("shell32.dll").NewProc("SHAppBarMessage"), msg, uintptr(unsafe.Pointer(&b)))
	*a = b
	return r
}

// taskbar is Explorer's own. Duskgrass has a hidden window of the same class for the small icons, see tray.go.
func taskbar() (w windows.HWND) {
	for pid := explorer(); pid != 0; {
		var p uint32
		if w = find(0, w, "Shell_TrayWnd"); w == 0 {
			break
		}
		if windows.GetWindowThreadProcessId(w, &p); p == pid {
			return w
		}
	}
	return 0
}

// hideTaskbar also lets it hide by itself, which gives its place on the screen to the bar.
func hideTaskbar() {
	a := appBar{wnd: taskbar()}
	if !exists(data("taskbar" + apart + ".txt")) { // how it was, for the way back
		os.WriteFile(data("taskbar"+apart+".txt"), []byte(strconv.Itoa(int(appBarMessage(4, &a)))), 0o600)
	}
	a.param = 1
	appBarMessage(10, &a)
	call(user32.NewProc("ShowWindow"), uintptr(taskbar()), 0)
}

func returnTaskbar() {
	b, err := os.ReadFile(data("taskbar" + apart + ".txt"))
	if err != nil {
		return
	}
	was, _ := strconv.Atoi(strings.TrimSpace(string(b)))
	for i := 0; i < 40 && taskbar() == 0; i++ { // Explorer may be starting again
		time.Sleep(500 * time.Millisecond)
	}
	a := appBar{wnd: taskbar(), param: uintptr(was)}
	appBarMessage(10, &a)
	call(user32.NewProc("ShowWindow"), uintptr(taskbar()), 5)
	os.Remove(data("taskbar" + apart + ".txt"))
}

// startGuard starts the process that outlives this one, once. main calls it before anything can break, the bar again in case.
var startGuard = sync.OnceValue(func() error {
	g, err := os.Executable()
	if err != nil {
		return err
	}
	watch := []string{}
	if apart != "" {
		watch = append(watch, "--apart")
	}
	if revive {
		watch = append(watch, "--revive")
	}
	// the guard is handed this process itself: looked up by its number, one that ended at once could already be gone
	var h windows.Handle
	me := windows.CurrentProcess()
	if err := windows.DuplicateHandle(me, me, me, &h, windows.SYNCHRONIZE|windows.PROCESS_QUERY_LIMITED_INFORMATION|windows.PROCESS_TERMINATE, true, 0); err != nil {
		return err
	}
	defer windows.CloseHandle(h)
	// --of comes first: the guard reads its arguments in order and starts at --guard
	cmd := exec.Command(fallback.GuardFrom(g), append(watch, "--of="+g, fmt.Sprintf("--guard=%d", h))...)
	cmd.SysProcAttr = &syscall.SysProcAttr{AdditionalInheritedHandles: []syscall.Handle{syscall.Handle(h)}}
	return cmd.Start()
})

// guard waits for the Duskgrass that started it, brings the taskbar back, and starts Duskgrass again when it broke: the same
// build a few times, then the last one that ran well.
func guard(handle, of string) {
	n, err := strconv.ParseUint(handle, 10, 64)
	if err != nil {
		return
	}
	p := windows.Handle(n)
	if pid, err := windows.GetProcessId(p); err == nil {
		awaitEnd(p, int(pid))
		var code uint32
		if windows.GetExitCodeProcess(p, &code) != nil {
			code = 1 // not known: rather come back than stay away
		}
		windows.CloseHandle(p)
		rightCtrl(false) // in case it broke while it listened
		returnTaskbar()
		g, err := of, error(nil)
		if g == "" { // started by a build that did not say
			g, err = os.Executable()
		}
		if !revive || err != nil {
			return
		}
		switch fallback.Next(g, code != 0, code == noReturn, breaksFile(), time.Now()) {
		case fallback.GoBack:
			if apart != "" { // a test copy stays where it is
				return
			}
			g = fallback.Path(g)
		case fallback.Stay:
			return
		}
		back := []string{"--wallpaper", "--again", "--revive"}
		if apart != "" {
			back = append(back, "--apart")
		}
		exec.Command(g, back...).Start()
		return
	}
	returnTaskbar()
}

const noReturn = 3 // the exit code of a Duskgrass that said itself why it can't run

func breaksFile() string { return data("breaks" + apart + ".txt") }

// awaitEnd waits for the process to end. One that is meant to come back, and hangs before it is ready, is stopped.
func awaitEnd(p windows.Handle, pid int) {
	if e, _ := windows.CreateEvent(nil, 1, 0, u16(readyEvent(pid))); e != 0 && revive {
		defer windows.CloseHandle(e)
		if r, err := windows.WaitForMultipleObjects([]windows.Handle{p, e}, false, uint32(readyIn.Milliseconds())); err == nil && r == uint32(windows.WAIT_TIMEOUT) {
			windows.TerminateProcess(p, 5)
		}
	}
	windows.WaitForSingleObject(p, windows.INFINITE)
}

type bar struct {
	wnd    windows.HWND
	web    *edge.Chromium
	hidden bool // something has the whole screen
	tell   func(string, any)
	peek   bool // the Windows taskbar is shown for a moment
}

func (b *bar) open(inst windows.Handle, proc uintptr, url string, icon uintptr, args []string) error {
	if err := startGuard(); err != nil {
		return err // without the guard the taskbar stays
	}
	c := wndClass{proc: proc, instance: uintptr(inst), icon: icon, name: u16(barClass)}
	c.size = uint32(unsafe.Sizeof(c))
	back, _ := call(windows.NewLazySystemDLL("gdi32.dll").NewProc("CreateSolidBrush"), 0x0a0612)
	c.background = back
	call(user32.NewProc("RegisterClassExW"), uintptr(unsafe.Pointer(&c)))
	sw, sh := screenSize()
	const topmost, noActivate = 8, 0x08000000
	w, _ := call(user32.NewProc("CreateWindowExW"), topmost|noActivate|wsExTool, uintptr(unsafe.Pointer(u16(barClass))), uintptr(unsafe.Pointer(u16("Duskgrass bar"))), wsPopup, 0, sh-barHeight, sw, barHeight, 0, 0, uintptr(inst), 0)
	if w == 0 {
		return errGone
	}
	b.wnd = windows.HWND(w)
	hideTaskbar()
	b.dock()
	call(user32.NewProc("ShowWindow"), w, 4) // before the page comes: a web view made in a hidden window stays empty
	b.web = edge.NewChromium()
	b.web.DataPath = data("webview" + apart)
	b.web.AdditionalBrowserArgs = args
	b.web.SetErrorCallback(func(error) { vitals.Failed("web.bar") })
	b.web.Embed(w)
	b.web.SetBackgroundColour(18, 6, 10, 255)
	if s, err := b.web.GetSettings(); err == nil {
		s.PutAreDefaultContextMenusEnabled(false)
		s.PutIsStatusBarEnabled(false)
		s.PutIsZoomControlEnabled(false)
	}
	b.web.Resize()
	b.web.Show()
	b.web.NotifyParentWindowPositionChanged()
	b.web.Navigate(url)
	if withTray.Load() {
		tray.open(b.tell)
	}
	return nil
}

// dock keeps the bar's place at the bottom free of other windows.
func (b *bar) dock() {
	sw, sh := screenSize()
	a := appBar{wnd: b.wnd, callback: wmTray, edge: 3, r: int32(sw), b: int32(sh), t: int32(sh) - barHeight}
	appBarMessage(0, &a)
	appBarMessage(2, &a)
	a.t, a.b = int32(sh)-barHeight, int32(sh)
	appBarMessage(3, &a)
	call(user32.NewProc("SetWindowPos"), uintptr(b.wnd), ^uintptr(0), 0, sh-barHeight, sw, barHeight, withoutFocus)
}

func (b *bar) close() {
	if b.wnd == 0 {
		return
	}
	tray.close()
	a := appBar{wnd: b.wnd}
	appBarMessage(1, &a)
	call(user32.NewProc("DestroyWindow"), uintptr(b.wnd))
	b.wnd, b.web = 0, nil
	returnTaskbar()
}

// follow hides the bar while something has the whole screen, and the Windows taskbar whenever Explorer shows it.
func (b *bar) follow() {
	if b.wnd == 0 {
		return
	}
	f := windows.GetForegroundWindow()
	if b.peek && !trayClass(class(f)) {
		b.peek = false
	}
	if t := taskbar(); !b.peek && t != 0 {
		if v, _ := call(user32.NewProc("IsWindowVisible"), uintptr(t)); v != 0 {
			hideTaskbar()
		}
	}
	if full := fullScreen(f); full != b.hidden {
		b.hidden = full
		if full {
			call(user32.NewProc("ShowWindow"), uintptr(b.wnd), 0)
			b.web.Hide()
		} else {
			call(user32.NewProc("ShowWindow"), uintptr(b.wnd), 4)
			b.web.Show()
			call(user32.NewProc("SetWindowPos"), uintptr(b.wnd), ^uintptr(0), 0, 0, 0, 0, keepPlace|withoutFocus)
		}
	} else if v, _ := call(user32.NewProc("IsWindowVisible"), uintptr(b.wnd)); !full && v == 0 { // Windows hid it itself
		call(user32.NewProc("ShowWindow"), uintptr(b.wnd), 4)
		call(user32.NewProc("SetWindowPos"), uintptr(b.wnd), ^uintptr(0), 0, 0, 0, 0, keepPlace|withoutFocus)
		b.web.Show()
	}
}

func (b *bar) show() {
	b.peek = true
	t := uintptr(taskbar())
	call(user32.NewProc("ShowWindow"), t, 5)
	call(user32.NewProc("SetWindowPos"), t, ^uintptr(0), 0, 0, 0, 0, keepPlace)
	call(user32.NewProc("SetForegroundWindow"), t)
}

func trayClass(c string) bool {
	return c == "Shell_TrayWnd" || c == "NotifyIconOverflowWindow" || c == "TopLevelWindowForOverflowXamlIsland" || c == "#32768" || c == barClass
}

// fullScreen says whether this window fills the screen without being an ordinary maximised one.
func fullScreen(w windows.HWND) bool {
	switch class(w) {
	case "", "Progman", "WorkerW", className, barClass, "Shell_TrayWnd", "Windows.UI.Core.CoreWindow", "XamlExplorerHostIslandWindow",
		"ForegroundStaging", "TopLevelWindowForOverflowXamlIsland", "MultitaskingViewFrame":
		return false
	}
	if v, _ := call(user32.NewProc("IsWindowVisible"), uintptr(w)); v == 0 || gone(w) {
		return false
	}
	if long(w, gwlExStyle)&0x20 != 0 {
		return false
	}
	var r struct{ l, t, r, b int32 }
	call(user32.NewProc("GetWindowRect"), uintptr(w), uintptr(unsafe.Pointer(&r)))
	sw, sh := screenSize()
	return r.l <= 0 && r.t <= 0 && uintptr(r.r) >= sw && uintptr(r.b) >= sh
}
