//go:build windows

package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

/* Duskgrass as the desktop. It is an ordinary window that fills the screen and always stays below every program, on top of
   Explorer's own desktop, so the mouse and the keyboard reach it like any other window. Explorer keeps running
   underneath: Store apps, notifications and file dialogs need it.
   One key lifts the same window over whatever is open and lowers it again. */

const (
	wmPosChanging = 0x0046
	wmSysCommand  = 0x0112
	wmHotKey      = 0x0312
	wmShow        = 0x8001 // asked by another start of Duskgrass
	wmAway        = 0x8002 // asked by the page
	wmFront       = 0x8003 // another window came to the front
	wmYield       = 0x800B // a program was chosen: go below it

	wsPopup      = 0x80000000
	wsExTool     = 0x00000080 // not among the windows of Alt+Tab
	toTop        = 0
	toBottom     = 1
	keepPlace    = 0x0003 // neither moved nor resized
	withoutFocus = 0x0010
)

var (
	gwlExStyle = int32(-20)
	errGone    = errors.New("That window has closed")
	field      atomic.Uintptr // the window
	keyName    atomic.Value   // the key that Windows let Duskgrass have
	keepStart  atomic.Bool    // the Windows Start menu stays as it is
	isUp       atomic.Bool    // Duskgrass lies over the programs
)

func class(w windows.HWND) string {
	b := make([]uint16, 64)
	windows.GetClassName(w, &b[0], 64)
	return windows.UTF16ToString(b)
}

func find(parent, after windows.HWND, name string) windows.HWND {
	w, _ := call(user32.NewProc("FindWindowExW"), uintptr(parent), uintptr(after), uintptr(unsafe.Pointer(u16(name))), 0)
	return windows.HWND(w)
}

func long(w windows.HWND, index int32) uintptr {
	v, _ := call(user32.NewProc("GetWindowLongPtrW"), uintptr(w), uintptr(index))
	return v
}

type desk struct {
	lifted bool
	before windows.HWND // what was in front, to go back to
	last   windows.HWND // the program that was in front most recently
	goal   windows.HWND // what should come to the front once the Start menu has gone, 0 when nothing is on its way
	until  time.Time
	esc    time.Time
	calm   int
	then   string // the view to open when it has arrived
}

// begin makes the window the desktop.
func (d *desk) begin(w windows.HWND) {
	// Explorer would otherwise take a window this large for a full-screen program, and hold back the taskbar and notifications.
	call(user32.NewProc("SetPropW"), uintptr(w), uintptr(unsafe.Pointer(u16("NonRudeHWND"))), 1)
	place(w, toBottom)
	call(user32.NewProc("SetWinEventHook"), 3, 3, 0, frontCB, 0, 0, 0) // told when the front window changes; nothing is loaded into other programs
	takeKeys(w)
}

var frontCB = windows.NewCallback(func(hook, event, w, object, child, thread, at uintptr) uintptr {
	ask(wmFront)
	return 0
})

func place(w windows.HWND, where uintptr) {
	call(user32.NewProc("SetWindowPos"), uintptr(w), where, 0, 0, 0, 0, keepPlace|withoutFocus)
}

// hold keeps the window below every program for as long as it is not lifted.
func (d *desk) hold(lp uintptr) {
	if d.lifted {
		return
	}
	p := (*struct {
		wnd, after     uintptr
		x, y, cx, cy   int32
		flags, padding uint32
	})(unsafe.Pointer(lp))
	p.after = toBottom
	p.flags &^= 0x0004
}

func (d *desk) lift(w windows.HWND) bool {
	if d.lifted || inGame() {
		return false
	}
	d.before, d.lifted = windows.GetForegroundWindow(), true
	start := isStart(d.before)
	if start {
		d.before = d.last
	}
	if gone(d.before) {
		d.before = 0
	}
	forward(w)
	if start || windows.GetForegroundWindow() != w {
		d.chase(w, w)
	}
	return true
}

// come brings Duskgrass forward, also when it counts as forward already and something lies over it all the same.
func (d *desk) come(w windows.HWND) bool {
	if !d.lifted {
		return d.lift(w)
	}
	if inGame() {
		return false
	}
	forward(w)
	return true
}

/*
forward puts the window on top and gives it the keyboard. A click on the bar, or a key taken by the hook, leaves this
program without the right to come forward, and Windows then quietly refuses. So it also raises the window as one that
stays on top and at once as an ordinary one again, and asks from within the input of the window that is in front.
*/
func forward(w windows.HWND) {
	mayTakeFront()
	place(w, toTop)
	const stayOnTop, ordinary = ^uintptr(0), ^uintptr(1)
	call(user32.NewProc("SetWindowPos"), uintptr(w), stayOnTop, 0, 0, 0, 0, keepPlace|withoutFocus)
	call(user32.NewProc("SetWindowPos"), uintptr(w), ordinary, 0, 0, 0, 0, keepPlace|withoutFocus)
	set := user32.NewProc("SetForegroundWindow")
	call(set, uintptr(w))
	f := windows.GetForegroundWindow()
	if hung, _ := call(user32.NewProc("IsHungAppWindow"), uintptr(f)); f == w || f == 0 || hung != 0 {
		return
	}
	their, _ := windows.GetWindowThreadProcessId(f, nil)
	mine := windows.GetCurrentThreadId()
	attach := user32.NewProc("AttachThreadInput")
	if ok, _ := call(attach, uintptr(mine), uintptr(their), 1); ok != 0 {
		call(set, uintptr(w))
		call(attach, uintptr(mine), uintptr(their), 0)
	}
}

// gone says whether a window can no longer be gone back to: closed, or minimised, where keys would go unseen.
func gone(w windows.HWND) bool {
	ok, _ := call(user32.NewProc("IsWindow"), uintptr(w))
	min, _ := call(user32.NewProc("IsIconic"), uintptr(w))
	return ok == 0 || min != 0
}

/*
chase brings goal to the front in small steps. The Start menu lets go only once it has closed, and the program below it

	may then take the front late, so one try is not enough.
*/
func (d *desk) chase(w, goal windows.HWND) {
	d.goal, d.until, d.esc, d.calm = goal, time.Now().Add(4*time.Second), time.Time{}, 0
	call(user32.NewProc("SetTimer"), uintptr(w), chaseTimer, 40, 0)
}

// step is one of these steps; it answers true when Duskgrass has arrived.
func (d *desk) step(w windows.HWND) bool {
	f := windows.GetForegroundWindow()
	if f == d.goal {
		d.calm++
	} else if d.calm = 0; isStart(f) {
		if time.Since(d.esc) > 300*time.Millisecond { // closed as Esc would
			d.esc = time.Now()
			press(0x1B)
		}
	} else {
		mayTakeFront()
		ok, _ := call(user32.NewProc("SetForegroundWindow"), uintptr(d.goal))
		trace("asked for the front, was", class(f), ok)
	}
	if d.calm < 5 && time.Now().Before(d.until) {
		return false
	}
	trace("arrived", d.calm >= 5, "lifted", d.lifted)
	call(user32.NewProc("KillTimer"), uintptr(w), chaseTimer)
	d.goal = 0
	if d.lifted && d.calm == 0 { // it never came: nothing may lie over the program that is used
		d.lower(w, false)
	}
	return d.lifted
}

const chaseTimer = 2

// press presses and lets go of one key.
func press(key uint16) {
	type input struct {
		kind      uint32
		_         uint32
		key, scan uint16
		flags     uint32
		_         [24]byte
	}
	in := [2]input{{kind: 1, key: key}, {kind: 1, key: key, flags: 2}}
	call(user32.NewProc("SendInput"), 2, uintptr(unsafe.Pointer(&in)), 40)
}

// trace writes down what happened around the Start menu, in a test only.
func trace(what ...any) {
	if apart == "" {
		return
	}
	if f, err := os.OpenFile(data("start-trace.txt"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600); err == nil {
		fmt.Fprintln(f, append([]any{time.Now().Format("05.000")}, what...)...)
		f.Close()
	}
}

// lower puts it below everything again; back also returns to the window that was in front before.
func (d *desk) lower(w windows.HWND, back bool) {
	if !d.lifted {
		return
	}
	d.lifted = false
	place(w, toBottom)
	if back && !gone(d.before) && d.before != w {
		call(user32.NewProc("SetForegroundWindow"), uintptr(d.before))
	}
}

// isStart says whether a window is the Start menu or the search that belongs to it.
func isStart(w windows.HWND) bool {
	if class(w) != "Windows.UI.Core.CoreWindow" {
		return false
	}
	exe := strings.ToLower(filepath.Base(exeOf(w)))
	return exe == "searchhost.exe" || exe == "startmenuexperiencehost.exe"
}

// mayTakeFront: Windows lets only the program that had the last input come to the front. An empty mouse movement
// counts as such; it moves and presses nothing.
func mayTakeFront() {
	var in [40]byte
	call(user32.NewProc("SendInput"), 1, uintptr(unsafe.Pointer(&in)), 40)
}

// fills says whether a window has the whole screen without being maximised, as a game does.
func fills(w windows.HWND) bool {
	if ok, _ := call(user32.NewProc("IsWindow"), uintptr(w)); ok == 0 {
		return false
	}
	if z, _ := call(user32.NewProc("IsZoomed"), uintptr(w)); z != 0 {
		return false
	}
	sw, sh := screenSize()
	var r struct{ l, t, r, b int32 }
	call(user32.NewProc("GetWindowRect"), uintptr(w), uintptr(unsafe.Pointer(&r)))
	return r.l <= 0 && r.t <= 0 && uintptr(r.r) >= sw && uintptr(r.b) >= sh
}

/*
front follows the window that came to the front. It answers true when the Start menu did: Duskgrass then takes its place,

	or goes away again if it was already up. No key is watched for this, and over a game the Start menu stays as it is.
*/
func (d *desk) front(w windows.HWND) {
	f := windows.GetForegroundWindow()
	trace("front", class(f), filepath.Base(exeOf(f)), "lifted", d.lifted, "keep", keepStart.Load(), "fills", fills(d.last), "playing", inGame(), screenTaken())
	if d.goal != 0 {
		return
	}
	if isStart(f) && !keepStart.Load() && !fills(d.last) {
		if !d.lifted {
			d.then = "start"
			d.lift(w)
			return
		}
		mayTakeFront()
		if gone(d.before) || d.before == w { // on the first screen, with nothing to go back to: the key still means Start
			d.then = "start"
			d.chase(w, w)
			return
		}
		d.then = ""
		d.lifted = false
		place(w, toBottom)
		d.chase(w, d.before)
		return
	}
	switch class(f) {
	case "Progman", "WorkerW": // Explorer's own desktop came up, as Win+D does: Duskgrass is the desktop, so it goes over it
		// Asked for in steps: the shell may still be raising its desktop, and then one plain move to the top is not enough.
		if !d.lifted {
			d.lifted, d.before = true, 0
		}
		forward(w)
		d.chase(w, w)
	case "", className, barClass, wheelClass, "Shell_TrayWnd", "Windows.UI.Core.CoreWindow", "XamlExplorerHostIslandWindow", "TopLevelWindowForOverflowXamlIsland", "ForegroundStaging":
	default:
		d.last = f
		d.lower(w, false)
	}
}

// playing says whether a game or another full-screen program is up, for everything that should rest meanwhile, such as the AI.
func playing() bool { return reported() || screenTaken() }

// inGame says whether the person is in it, with the keyboard: Duskgrass does not come over that. While the keyboard is elsewhere, it
// comes when it is asked for.
func inGame() bool {
	f := windows.GetForegroundWindow()
	return reported() || onTaskbar(f) && fills(f)
}

// ownFront says whether the keyboard is in one of this program's own windows.
func ownFront() bool {
	var pid uint32
	windows.GetWindowThreadProcessId(windows.GetForegroundWindow(), &pid)
	return pid == uint32(os.Getpid())
}

// reported is what Windows itself says.
func reported() bool {
	var s uint32
	call(windows.NewLazySystemDLL("shell32.dll").NewProc("SHQueryUserNotificationState"), uintptr(unsafe.Pointer(&s)))
	// 2 is any full-screen window that has the keyboard, and Duskgrass's own first screen is one: it is not a game
	return s == 2 && !ownFront() || s == 3 || s == 4 // a full-screen program, a game, a presentation
}

// screenTaken looks for itself, because Windows does not count a game that lost the keyboard to something small: is the window that
// lies on top of the main screen a full-screen one? With Duskgrass over it, it is not.
func screenTaken() bool {
	sw, sh := screenSize()
	for _, w := range topWindows() {
		if v, _ := call(user32.NewProc("IsWindowVisible"), uintptr(w)); v != 0 && class(w) == className {
			return false
		}
		if v, _ := call(user32.NewProc("IsIconic"), uintptr(w)); v != 0 || long(w, gwlExStyle)&0x20 != 0 || !onTaskbar(w) {
			continue
		}
		var r struct{ l, t, r, b int32 }
		call(user32.NewProc("GetWindowRect"), uintptr(w), uintptr(unsafe.Pointer(&r)))
		if r.r <= 0 || r.b <= 0 || int(r.l) >= int(sw) || int(r.t) >= int(sh) { // on another screen
			continue
		}
		return fills(w)
	}
	return false
}

// covered says whether a window hides the whole desktop, so the page can rest.
func covered() bool {
	sw, sh := screenSize()
	for _, w := range topWindows() {
		if v, _ := call(user32.NewProc("IsIconic"), uintptr(w)); v != 0 || !onTaskbar(w) {
			continue
		}
		if z, _ := call(user32.NewProc("IsZoomed"), uintptr(w)); z != 0 {
			return true
		}
		if long(w, gwlExStyle)&0x20 != 0 { // clicks go through it: a layer over the screen, not a program
			continue
		}
		var r struct{ l, t, r, b int32 }
		call(user32.NewProc("GetWindowRect"), uintptr(w), uintptr(unsafe.Pointer(&r)))
		if r.l <= 0 && r.t <= 0 && uintptr(r.r) >= sw && uintptr(r.b) >= sh {
			return true
		}
	}
	return false
}

// ask posts a message to the window from anywhere in this program.
func ask(msg uintptr) {
	if w := field.Load(); w != 0 {
		call(user32.NewProc("PostMessageW"), w, msg, 0, 0)
	}
}
