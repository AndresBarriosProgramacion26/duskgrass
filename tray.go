//go:build windows

package main

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/png"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

/*
The small icons programs put beside the clock. Programs send them to the topmost window of the class Shell_TrayWnd.

	A hidden window of Duskgrass with that class takes them, keeps a copy for the bar and hands every message on to Explorer.
	So Explorer always knows them too, and nothing is lost when Duskgrass ends. Nothing is loaded into another program.
	The way of doing it, and the layout of the messages, follow ManagedShell (Apache License 2.0, github.com/cairoshell/ManagedShell).
*/
type trayIcon struct {
	ID      string `json:"id"`
	Tip     string `json:"tip"`
	Look    int    `json:"look"` // grows with every new picture
	wnd     windows.HWND
	uid     uint32
	guid    windows.GUID
	answer  uint32 // the message its program wants to hear
	version uint32
	hidden  bool
	png     []byte
}

type trayHost struct {
	mu    sync.Mutex
	list  []*trayIcon
	next  int
	wnd   windows.HWND
	tell  func(string, any)
	at    struct{ x, y int32 } // the last click, where a program may put its small window
	turn  sync.Mutex           // one start or stop at a time
	alive chan struct{}
}

var tray trayHost
var withTray atomic.Bool // off until it has passed its test on a real PC

var errTray = errors.New("That icon is not there any more")

const (
	nimAdd, nimModify, nimDelete, nimSetVersion     = 0, 1, 2, 4
	nifMessage, nifIcon, nifTip, nifState, nifHasID = 1, 2, 4, 8, 32
	sizeOfNotify                                    = 956
	wmCopyData, wmClosing, wmCommand, wmActivateApp = 0x4A, 0x10, 0x111, 0x1C
	trayTimer, abortIfHung, posted                  = 3, 2, 0x400 + 372
	noMoveSizeActivate                              = 0x13
)

// explorer is the desktop's own process; its taskbar is the real one.
func explorer() (pid uint32) {
	w, _ := call(user32.NewProc("GetShellWindow"))
	windows.GetWindowThreadProcessId(windows.HWND(w), &pid)
	return pid
}

var trayProc = windows.NewCallback(func(w windows.HWND, msg uint32, wp, lp uintptr) uintptr {
	switch {
	case msg == wmCopyData && lp != 0:
		return tray.take(w, wp, lp)
	case msg == 0x113 && wp == trayTimer:
		tray.watch(w)
		return 0
	case msg == wmClosing:
		call(user32.NewProc("DestroyWindow"), uintptr(w))
		return 0
	case msg == 0x02:
		call(user32.NewProc("PostQuitMessage"), 0)
		return 0
	case msg == posted:
		call(user32.NewProc("PostMessageW"), uintptr(taskbar()), uintptr(msg), wp, lp)
	case msg == wmCommand || msg == wmActivateApp || msg >= 0x400 && msg < 0xC000:
		return pass(msg, wp, lp)
	}
	r, _ := call(user32.NewProc("DefWindowProcW"), uintptr(w), uintptr(msg), wp, lp)
	return r
})

// pass hands a message on to Explorer's taskbar, and does not wait for one that hangs.
func pass(msg uint32, wp, lp uintptr) uintptr {
	t := taskbar()
	if t == 0 {
		return 0
	}
	var r uintptr
	call(user32.NewProc("SendMessageTimeoutW"), uintptr(t), uintptr(msg), wp, lp, abortIfHung, 2000, uintptr(unsafe.Pointer(&r)))
	return r
}

func (t *trayHost) open(tell func(string, any)) {
	t.turn.Lock()
	defer t.turn.Unlock()
	if t.alive != nil {
		return
	}
	done := make(chan struct{})
	t.tell, t.alive = tell, done
	go func() { // a loop of its own: a program waits until its icon is taken
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		defer close(done)
		var inst windows.Handle
		windows.GetModuleHandleEx(0, nil, &inst)
		c := wndClass{proc: trayProc, instance: uintptr(inst), name: u16("Shell_TrayWnd")}
		c.size = uint32(unsafe.Sizeof(c))
		call(user32.NewProc("RegisterClassExW"), uintptr(unsafe.Pointer(&c)))
		sw, sh := screenSize()
		const topmost = 8
		w, _ := call(user32.NewProc("CreateWindowExW"), topmost|wsExTool, uintptr(unsafe.Pointer(u16("Shell_TrayWnd"))), uintptr(unsafe.Pointer(u16(""))), wsPopup, 0, sh-barHeight, sw, barHeight, 0, 0, uintptr(inst), 0)
		if w == 0 {
			return
		}
		t.mu.Lock()
		t.wnd = windows.HWND(w)
		t.mu.Unlock()
		// programs that run with more rights may send here as well
		for _, m := range []uintptr{wmCopyData, wmCommand, posted} {
			call(user32.NewProc("ChangeWindowMessageFilterEx"), w, m, 1, 0)
		}
		t.watch(windows.HWND(w))
		call(user32.NewProc("SetTimer"), w, trayTimer, 1000, 0)
		// asks every program to show its icon again, as after a start of Explorer
		m, _ := call(user32.NewProc("RegisterWindowMessageW"), uintptr(unsafe.Pointer(u16("TaskbarCreated"))))
		call(user32.NewProc("SendNotifyMessageW"), 0xFFFF, m, 0, 0)
		var g message
		for {
			if r, _ := call(user32.NewProc("GetMessageW"), uintptr(unsafe.Pointer(&g)), 0, 0, 0); int32(r) <= 0 {
				break
			}
			call(user32.NewProc("DispatchMessageW"), uintptr(unsafe.Pointer(&g)))
		}
		call(user32.NewProc("UnregisterClassW"), uintptr(unsafe.Pointer(u16("Shell_TrayWnd"))), uintptr(inst))
		t.mu.Lock()
		t.list, t.wnd = nil, 0
		t.mu.Unlock()
	}()
}

func (t *trayHost) close() {
	t.turn.Lock()
	defer t.turn.Unlock()
	if t.alive == nil {
		return
	}
	t.mu.Lock()
	w := t.wnd
	t.mu.Unlock()
	if w != 0 {
		call(user32.NewProc("PostMessageW"), uintptr(w), wmClosing, 0, 0)
		select {
		case <-t.alive:
		case <-time.After(2 * time.Second):
		}
	}
	t.alive = nil
	t.show() // none any more
}

// watch keeps the window above Explorer's own, never on the screen, and drops the icons of programs that ended without a word.
func (t *trayHost) watch(w windows.HWND) {
	if v, _ := call(user32.NewProc("IsWindowVisible"), uintptr(w)); v != 0 {
		call(user32.NewProc("ShowWindow"), uintptr(w), 0)
	}
	if find(0, 0, "Shell_TrayWnd") != w {
		call(user32.NewProc("SetWindowPos"), uintptr(w), ^uintptr(0), 0, 0, 0, 0, noMoveSizeActivate)
	}
	t.mu.Lock()
	n := len(t.list)
	kept := t.list[:0:0]
	for _, i := range t.list {
		if ok, _ := call(user32.NewProc("IsWindow"), uintptr(i.wnd)); ok != 0 {
			kept = append(kept, i)
		}
	}
	t.list = kept
	t.mu.Unlock()
	if len(kept) != n {
		t.show()
	}
}

type copyData struct {
	kind uintptr
	size uint32
	data *byte
}

func (t *trayHost) take(w windows.HWND, wp, lp uintptr) uintptr {
	c := *(**copyData)(unsafe.Pointer(&lp))
	kind, taken := c.kind, false
	if c.data != nil && c.size >= 16 && c.size < 1<<16 {
		b := bytes.Clone(unsafe.Slice(c.data, c.size)) // read once, because it belongs to another program
		switch kind {
		case 1:
			taken = t.notify(b)
		case 3: // where an icon is
			if r, ok := t.where(b); ok {
				return r
			}
		}
	}
	r := pass(wmCopyData, wp, lp)
	if taken {
		return 1 // Explorer says no to an icon it already has, and the program would give up
	}
	return r
}

func text16(b []byte, off, n int) string {
	u := make([]uint16, n)
	for i := range u {
		u[i] = at[uint16](b, off+2*i)
	}
	return strings.TrimSpace(windows.UTF16ToString(u))
}

func (t *trayHost) index(wnd windows.HWND, uid uint32, g windows.GUID) int {
	for i, x := range t.list {
		if g != (windows.GUID{}) && x.guid == g || g == (windows.GUID{}) && x.wnd == wnd && x.uid == uid {
			return i
		}
	}
	return -1
}

// notify reads what a program says about its icon: eight bytes, then NOTIFYICONDATA with 32 bit handles.
func (t *trayHost) notify(b []byte) bool {
	what, d := at[uint32](b, 4), b[8:]
	flags, wnd, uid := at[uint32](d, 12), windows.HWND(uintptr(at[uint32](d, 4))), at[uint32](d, 8)
	var g windows.GUID
	if flags&nifHasID != 0 && len(d) >= sizeOfNotify-4 {
		g = at[windows.GUID](d, 936)
	}
	t.mu.Lock()
	i := t.index(wnd, uid, g)
	if what == nimDelete {
		if i >= 0 {
			t.list = append(t.list[:i:i], t.list[i+1:]...)
		}
		t.mu.Unlock()
		t.show()
		return i >= 0
	}
	if what != nimAdd && what != nimModify && what != nimSetVersion || i < 0 && (what == nimSetVersion || wnd == 0) {
		t.mu.Unlock()
		return false
	}
	var x trayIcon
	if i >= 0 {
		x = *t.list[i]
	} else {
		t.next++
		x = trayIcon{ID: strconv.Itoa(t.next)}
	}
	t.mu.Unlock()
	if wnd != 0 {
		x.wnd, x.uid = wnd, uid
	}
	if g != (windows.GUID{}) {
		x.guid = g
	}
	if what == nimSetVersion {
		x.version = at[uint32](d, 800)
	} else {
		if flags&nifMessage != 0 {
			x.answer = at[uint32](d, 16)
		}
		if s := text16(d, 24, 128); flags&nifTip != 0 {
			x.Tip = s
		}
		if flags&nifState != 0 && at[uint32](d, 284)&1 != 0 {
			x.hidden = at[uint32](d, 280)&1 != 0
		}
		if h := at[uint32](d, 20); flags&nifIcon != 0 && h != 0 {
			if p := iconPicture(uintptr(h)); p != nil && !bytes.Equal(p, x.png) {
				x.png, x.Look = p, x.Look+1
			}
		}
	}
	t.mu.Lock()
	if i = t.index(wnd, uid, g); i >= 0 {
		t.list[i] = &x
	} else {
		t.list = append(t.list, &x)
	}
	t.mu.Unlock()
	t.show()
	return true
}

func (t *trayHost) where(b []byte) (uintptr, bool) {
	what, wnd, uid := at[uint32](b, 4), windows.HWND(uintptr(at[uint32](b, 16))), at[uint32](b, 20)
	g := at[windows.GUID](b, 24)
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.index(wnd, uid, g) < 0 && t.index(wnd, uid, windows.GUID{}) < 0 {
		return 0, false
	}
	sw, sh := screenSize()
	x, y := t.at.x, int32(sh)-barHeight
	if x == 0 {
		x = int32(sw) - 300
	}
	pack := func(x, y int32) uintptr { return uintptr(uint32(uint16(x)) | uint32(uint16(y))<<16) }
	switch what {
	case 1:
		return pack(x-16, y), true
	case 2:
		return pack(x+16, y+barHeight), true
	}
	return 0, false
}

func (t *trayHost) show() {
	t.mu.Lock()
	l := []trayIcon{}
	for _, i := range t.list {
		if !i.hidden && i.png != nil {
			l = append(l, trayIcon{ID: i.ID, Tip: i.Tip, Look: i.Look})
		}
	}
	tell := t.tell
	t.mu.Unlock()
	if tell != nil {
		tell("tray", l)
	}
}

func (t *trayHost) picture(id string) []byte {
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, i := range t.list {
		if i.ID == id {
			return i.png
		}
	}
	return nil
}

// click tells the icon's program what the mouse did, in the way that program asked for. name is the id, then left, right or double.
func (t *trayHost) click(name string) error {
	id, how, _ := strings.Cut(name, " ")
	var p struct{ x, y int32 }
	call(user32.NewProc("GetCursorPos"), uintptr(unsafe.Pointer(&p)))
	t.mu.Lock()
	t.at = p
	var x *trayIcon
	for _, i := range t.list {
		if i.ID == id {
			x = i
		}
	}
	t.mu.Unlock()
	if x == nil || x.answer == 0 {
		return errTray
	}
	const down, up, double, rightDown, rightUp, menu, chosen = 0x201, 0x202, 0x203, 0x204, 0x205, 0x7B, 0x400
	say := map[string][]uintptr{"left": {down, up}, "right": {rightDown, rightUp}, "double": {double, up}}[how]
	if say == nil {
		return errUnknown
	}
	if x.version >= 3 {
		if how == "right" {
			say = append(say, menu)
		} else {
			say = append(say, chosen)
		}
	}
	// its menu only closes again by itself when the program may come to the front
	var pid uint32
	windows.GetWindowThreadProcessId(x.wnd, &pid)
	mayTakeFront()
	call(user32.NewProc("AllowSetForegroundWindow"), uintptr(pid))
	for _, m := range say {
		wp, lp := uintptr(x.uid), m
		if x.version >= 4 {
			wp, lp = uintptr(uint32(uint16(p.x))|uint32(uint16(p.y))<<16), m|uintptr(uint16(x.uid))<<16
		}
		if ok, _ := call(user32.NewProc("SendNotifyMessageW"), uintptr(x.wnd), uintptr(x.answer), wp, lp); ok == 0 {
			return errTray
		}
	}
	return nil
}

// iconPicture draws the icon once on black and once on white; the difference is how far each point can be seen through.
func iconPicture(icon uintptr) []byte {
	const size = 32
	gdi := windows.NewLazySystemDLL("gdi32.dll")
	dc, _ := call(gdi.NewProc("CreateCompatibleDC"), 0)
	if dc == 0 {
		return nil
	}
	defer call(gdi.NewProc("DeleteDC"), dc)
	head := struct {
		size          uint32
		w, h          int32
		planes, bits  uint16
		compress, img uint32
		x, y          int32
		used, key     uint32
	}{size: 40, w: size, h: -size, planes: 1, bits: 32}
	var bits *byte
	bmp, _ := call(gdi.NewProc("CreateDIBSection"), dc, uintptr(unsafe.Pointer(&head)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if bmp == 0 || bits == nil {
		return nil
	}
	defer call(gdi.NewProc("DeleteObject"), bmp)
	old, _ := call(gdi.NewProc("SelectObject"), dc, bmp)
	defer call(gdi.NewProc("SelectObject"), dc, old)
	px := unsafe.Slice(bits, size*size*4)
	draw := func(back byte) []byte {
		for i := range px {
			px[i] = back
		}
		if ok, _ := call(user32.NewProc("DrawIconEx"), dc, 0, 0, icon, size, size, 0, 0, 3); ok == 0 {
			return nil
		}
		call(gdi.NewProc("GdiFlush"))
		return bytes.Clone(px)
	}
	black, white := draw(0), draw(255)
	if black == nil || white == nil {
		return nil
	}
	m, seen := image.NewNRGBA(image.Rect(0, 0, size, size)), false
	for i := range size * size {
		b, w := black[i*4:], white[i*4:]
		a := 255 - (int(w[1]) - int(b[1]))
		a = min(255, max(0, a))
		if a == 0 {
			continue
		}
		seen = true
		full := func(v byte) uint8 { return uint8(min(255, int(v)*255/a)) }
		m.SetNRGBA(i%size, i/size, color.NRGBA{full(b[2]), full(b[1]), full(b[0]), uint8(a)})
	}
	if !seen {
		return nil
	}
	var out bytes.Buffer
	if png.Encode(&out, m) != nil {
		return nil
	}
	return out.Bytes()
}
