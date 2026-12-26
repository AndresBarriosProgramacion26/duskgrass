//go:build windows

package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"field/browse"

	"github.com/wailsapp/go-webview2/pkg/edge"
	"github.com/wailsapp/go-webview2/webviewloader"
	"golang.org/x/sys/windows"
)

/* The browser screen in a window of Duskgrass's own: the screen's page fills it, and each tab's page lies over it,
   under the two rows of tabs and address. Started with --browse, in a process of its own, so that a fault here can't
   take the desktop with it. What the screen does is in the package browse; this is only how it sits on Windows.
   --browse-try is the same, and also writes down whether pages could be read the way an AI reads them. */

const (
	screenClass = "DuskgrassBrowser"
	pageClass   = "DuskgrassBrowserPage"
	screenRows  = 84 // CSS pixels, as in browse/ui.html; used until the screen has measured itself
)

type screen struct {
	wnd    uintptr
	inst   uintptr
	todo   chan func() // run on the window's thread
	events chan func(*browse.Browser)
	ui     *edge.Chromium
	views  []*pageView
	rows   uintptr // the height of the screen's two rows, as the screen itself measured it
	redraw bool    // the screen's page has just arrived; only serve's goroutine touches this

	// the window's thread only
	whole, wasZoomed, byVideo bool
}

type pageView struct {
	webConn
	s     *screen
	wnd   uintptr
	web   *edge.Chromium
	shown bool
	full  bool // the page has the whole window, for a video
}

// comCall calls the method in that place of a COM object's table, for what go-webview2 doesn't offer.
// The directive keeps what the arguments point to where it is during the call.
//
//go:uintptrescapes
func comCall(object unsafe.Pointer, place int, args ...uintptr) error {
	table := *(*unsafe.Pointer)(object)
	method := *(*uintptr)(unsafe.Add(table, uintptr(place)*unsafe.Sizeof(uintptr(0))))
	r, _, _ := syscall.SyscallN(method, append([]uintptr{uintptr(object)}, args...)...)
	if int32(r) < 0 {
		return errors.New("The web view refused")
	}
	return nil
}

// event is a COM event handler: QueryInterface, AddRef, Release, Invoke(sender, args).
type event struct {
	table *[4]uintptr
	call  func(args unsafe.Pointer)
}

var eventsHeld []*event // for as long as the program runs

func newEvent(f func(args unsafe.Pointer)) *event {
	one := func(uintptr) uintptr { return 1 }
	e := &event{call: f, table: &[4]uintptr{
		windows.NewCallback(func(this uintptr, _ uintptr, out *uintptr) uintptr { *out = this; return 0 }),
		windows.NewCallback(one),
		windows.NewCallback(one),
		windows.NewCallback(func(this *event, _ uintptr, args unsafe.Pointer) uintptr { this.call(args); return 0 }),
	}}
	eventsHeld = append(eventsHeld, e)
	return e
}

// do runs f on the window's thread and waits for it.
func (s *screen) do(f func()) {
	done := make(chan struct{})
	s.todo <- func() { f(); close(done) }
	call(user32.NewProc("PostMessageW"), s.wnd, wmCall, 0, 0)
	<-done
}

// tell gives the browser something that happened. It never waits, because the browser may be waiting for this thread.
func (s *screen) tell(f func(*browse.Browser)) {
	select {
	case s.events <- f:
	default:
	}
}

// size is the window's inside, and the height of the screen's two rows in the same pixels.
func (s *screen) size() (w, h, rows uintptr) {
	var r struct{ l, t, r, b int32 }
	call(user32.NewProc("GetClientRect"), s.wnd, uintptr(unsafe.Pointer(&r)))
	dpi, _ := call(user32.NewProc("GetDpiForWindow"), s.wnd)
	if rows = s.rows; rows == 0 {
		rows = (screenRows*dpi + 48) / 96
	}
	return uintptr(r.r), uintptr(r.b), rows
}

func (s *screen) place(v *pageView) {
	if !v.shown {
		call(user32.NewProc("ShowWindow"), v.wnd, 0)
		v.web.Hide()
		return
	}
	w, h, top := s.size()
	if v.full {
		top = 0
	}
	call(user32.NewProc("SetWindowPos"), v.wnd, 0, 0, top, w, h-top, 0x0050) // on top, shown, the focus stays
	v.web.Show()
	v.web.Resize()
}

func (s *screen) newWindow(class string, parent, style uintptr, w, h uintptr) uintptr {
	x := uintptr(0)
	if parent == 0 {
		sw, sh := screenSize()
		x = sw / 10
		w, h = sw*8/10, sh*8/10
	}
	wnd, _ := call(user32.NewProc("CreateWindowExW"), 0, uintptr(unsafe.Pointer(u16(class))), uintptr(unsafe.Pointer(u16("Duskgrass browser"))), style, x, x/2, w, h, parent, 0, s.inst, 0)
	return wnd
}

func held(key uintptr) bool {
	r, _ := call(user32.NewProc("GetKeyState"), key)
	return r&0x8000 != 0
}

// keys are the browser's own shortcuts, taken only while this window has the keyboard. own says the screen has it and
// not a page: a page's web view does reload, back and forward itself.
func (s *screen) keys(key uint, own bool) bool {
	const f5, f11, tabKey, home, left, right = 0x74, 0x7A, 0x09, 0x24, 0x25, 0x27
	ctrl, shift, alt := held(0x11), held(0x10), held(0x12)
	c := browse.Command{}
	switch {
	case key == f11:
		c.Do = "full"
	case alt && !ctrl && key == home:
		c.Do = "home"
	case own && key == f5:
		c.Do = "reload"
	case own && alt && key == left:
		c.Do = "back"
	case own && alt && key == right:
		c.Do = "forward"
	case !ctrl || alt: // Alt Gr is Ctrl with Alt, and types letters
		return false
	case key == 'T' && shift:
		c.Do = "reopen"
	case key == tabKey && shift:
		c.Do = "previous"
	case key >= '1' && key <= '9':
		c = browse.Command{Do: "nth", ID: int(key - '0')}
	default:
		c.Do = map[uint]string{'T': "new", 'W': "close", 'H': "history", 'J': "downloads", 'D': "star", tabKey: "next"}[key]
	}
	if c.Do != "" {
		s.tell(func(b *browse.Browser) { b.Do(c) })
	}
	if ctrl && (key == 'L' || key == 'T' && !shift) {
		s.ui.Focus()
		s.ui.Eval("window.address()")
		return true
	}
	return c.Do != ""
}

// wholeScreen gives the window all of its monitor, without frame or taskbar, or puts it back as it was.
func (s *screen) wholeScreen(on bool) {
	if on == s.whole {
		return
	}
	s.whole = on
	const style, popup, overlapped, visible, clip = ^uintptr(15), 0x80000000, 0x00CF0000, 0x10000000, 0x02000000
	set := user32.NewProc("SetWindowLongPtrW")
	if !on {
		call(set, s.wnd, style, overlapped|visible|clip)
		call(user32.NewProc("SetWindowPos"), s.wnd, 0, 0, 0, 0, 0, 0x0027) // the frame again, same place and size
		show := uintptr(swRestore)
		if s.wasZoomed {
			show = 3 // maximised
		}
		call(user32.NewProc("ShowWindow"), s.wnd, show)
		return
	}
	zoomed, _ := call(user32.NewProc("IsZoomed"), s.wnd)
	s.wasZoomed = zoomed != 0
	var m struct {
		size         uint32
		screen, work struct{ l, t, r, b int32 }
		flags        uint32
	}
	m.size = uint32(unsafe.Sizeof(m))
	at, _ := call(user32.NewProc("MonitorFromWindow"), s.wnd, 2)
	call(user32.NewProc("GetMonitorInfoW"), at, uintptr(unsafe.Pointer(&m)))
	r := m.screen
	call(set, s.wnd, style, popup|visible|clip)
	call(user32.NewProc("SetWindowPos"), s.wnd, 0, uintptr(r.l), uintptr(r.t), uintptr(r.r-r.l), uintptr(r.b-r.t), 0x0020)
}

// leave brings Duskgrass itself back in front and puts the browser down.
func leave(wnd uintptr) {
	call(user32.NewProc("AllowSetForegroundWindow"), ^uintptr(0))
	if w := window(); w != 0 { // there is no desktop to lift when it was opened as a window
		call(user32.NewProc("ShowWindow"), wnd, swMinimise)
		if e, err := windows.OpenEvent(windows.EVENT_MODIFY_STATE, false, u16(showEvent())); err == nil {
			windows.SetEvent(e)
			windows.CloseHandle(e)
		} else {
			call(user32.NewProc("ShowWindow"), uintptr(w), swRestore)
			call(user32.NewProc("SetForegroundWindow"), uintptr(w))
		}
		return
	}
	if g, err := os.Executable(); err == nil && run(g, "--wallpaper", "--show") == nil {
		call(user32.NewProc("ShowWindow"), wnd, swMinimise)
	}
}

func (s *screen) newChromium(wnd uintptr, own bool) (*edge.Chromium, error) {
	web := edge.NewChromium()
	web.DataPath = data("browser")
	web.SetErrorCallback(func(err error) { fail("The browser stopped: " + err.Error()) })
	web.AcceleratorKeyCallback = func(key uint) bool { return s.keys(key, own) }
	if !web.Embed(wnd) || web.GetController() == nil {
		return nil, errors.New("WebView2 did not start")
	}
	web.Resize()
	return web, nil
}

// frame does what a title bar would: the screen's page says where it was pressed. It runs on the window's thread.
func (s *screen) frame(do string) bool {
	const press, caption, topEdge = 0x00A1, 2, 12 // WM_NCLBUTTONDOWN, HTCAPTION, HTTOP
	zoomed, _ := call(user32.NewProc("IsZoomed"), s.wnd)
	show := user32.NewProc("ShowWindow")
	switch do {
	case "drag", "size-top":
		if s.whole {
			return true
		}
		part := uintptr(caption)
		if do == "size-top" {
			part = topEdge
		}
		call(user32.NewProc("ReleaseCapture"))
		call(user32.NewProc("PostMessageW"), s.wnd, press, part, 0)
	case "zoom":
		if s.whole {
			return true
		}
		if zoomed != 0 {
			call(show, s.wnd, swRestore)
		} else {
			call(show, s.wnd, 3)
		}
	case "minimise":
		call(show, s.wnd, swMinimise)
	case "close-window":
		call(user32.NewProc("PostMessageW"), s.wnd, wmClose, 0, 0)
	default:
		return false
	}
	return true
}

// front brings the window up and before the others.
func front(wnd uintptr) {
	if down, _ := call(user32.NewProc("IsIconic"), wnd); down != 0 {
		call(user32.NewProc("ShowWindow"), wnd, swRestore)
	}
	call(user32.NewProc("SetForegroundWindow"), wnd)
}

// forgetPasswords drops every password the web view saved. Duskgrass never reads them.
func (s *screen) forgetPasswords() {
	core, err := s.ui.GetController().GetCoreWebView2()
	if err != nil {
		return
	}
	query := func(object unsafe.Pointer, iid string) (out unsafe.Pointer) {
		g, err := windows.GUIDFromString(iid)
		if err != nil || comCall(object, 0, uintptr(unsafe.Pointer(&g)), uintptr(unsafe.Pointer(&out))) != nil {
			return nil
		}
		return out
	}
	// ICoreWebView2_13.get_Profile, then ICoreWebView2Profile2.ClearBrowsingData
	v13 := query(unsafe.Pointer(core), "{f75f09a8-667e-4983-88d6-c8773f315e84}")
	var profile unsafe.Pointer
	if v13 == nil || comCall(v13, 105, uintptr(unsafe.Pointer(&profile))) != nil {
		fail("This WebView2 is too old to forget passwords from here")
		return
	}
	defer comCall(v13, 2)
	defer comCall(profile, 2)
	two := query(profile, "{fa740d4b-5eae-4344-a8ad-74be31925397}")
	if two == nil {
		fail("This WebView2 is too old to forget passwords from here")
		return
	}
	defer comCall(two, 2)
	const passwords = 0x800
	if comCall(two, 10, passwords, uintptr(unsafe.Pointer(newEvent(func(unsafe.Pointer) {})))) != nil {
		fail("The saved passwords could not be forgotten")
	}
}

// NewView is browse.Engine.
func (s *screen) NewView() (view browse.View, err error) {
	s.do(func() {
		const child = 0x40000000 | 0x02000000 // WS_CHILD, WS_CLIPCHILDREN
		v := &pageView{webConn: webConn{wnd: s.wnd, todo: s.todo}, s: s}
		w, h, rows := s.size()
		v.wnd = s.newWindow(pageClass, s.wnd, child, w, h-rows)
		if v.web, err = s.newChromium(v.wnd, false); err != nil {
			call(user32.NewProc("DestroyWindow"), v.wnd)
			return
		}
		core, e := v.web.GetController().GetCoreWebView2()
		settings, e2 := v.web.GetSettings()
		if err = errors.Join(e, e2); err != nil {
			return
		}
		v.view = unsafe.Pointer(core)
		if s4 := settings.GetICoreWebView2Settings4(); s4 != nil {
			s4.PutIsPasswordAutosaveEnabled(true) // the web view asks before each one it keeps
		}
		// the library stops the whole program on a message it can't read, so no web page may send one
		if err = settings.PutIsWebMessageEnabled(false); err != nil {
			return
		}
		v.web.ContainsFullScreenElementChangedCallback = func(sender *edge.ICoreWebView2, _ *edge.ICoreWebView2ContainsFullScreenElementChangedEventArgs) {
			v.full, _ = sender.GetContainsFullScreenElement()
			switch { // a video takes the monitor, and gives back only what it took
			case v.full && !s.whole:
				s.byVideo = true
				s.wholeScreen(true)
			case !v.full && s.byVideo:
				s.byVideo = false
				s.wholeScreen(false)
			}
			s.place(v)
		}
		v.web.NavigationCompletedCallback = func(*edge.ICoreWebView2, *edge.ICoreWebView2NavigationCompletedEventArgs) {
			s.tell(func(*browse.Browser) {}) // where the page is now is read after every event
		}
		var token int64
		// add_NewWindowRequested and add_WindowCloseRequested; without them a page's new window stays a plain one
		comCall(v.view, 44, uintptr(unsafe.Pointer(newEvent(func(args unsafe.Pointer) { s.popup(args) }))), uintptr(unsafe.Pointer(&token)))
		comCall(v.view, 59, uintptr(unsafe.Pointer(newEvent(func(unsafe.Pointer) { s.tell(func(b *browse.Browser) { b.Closed(v) }) }))), uintptr(unsafe.Pointer(&token)))
		s.views = append(s.views, v)
		view = v
	})
	return view, err
}

// popup makes a page's new window a tab, still joined to the page that opened it, as sign-in windows need.
func (s *screen) popup(args unsafe.Pointer) {
	var deferral unsafe.Pointer
	var uri *uint16
	if comCall(args, 9, uintptr(unsafe.Pointer(&deferral))) != nil { // GetDeferral
		return
	}
	address := ""
	if comCall(args, 3, uintptr(unsafe.Pointer(&uri))) == nil { // get_Uri
		address = windows.UTF16PtrToString(uri)
		windows.CoTaskMemFree(unsafe.Pointer(uri))
	}
	comCall(args, 1) // AddRef: it is used after this returns
	finish := func(v *pageView) (taken bool) {
		s.do(func() {
			// put_NewWindow then put_Handled; if the view is refused, the page gets a plain window
			if v != nil && comCall(args, 4, uintptr(v.view)) == nil {
				taken = comCall(args, 6, 1) == nil
			}
			comCall(deferral, 3) // Complete
			comCall(deferral, 2)
			comCall(args, 2)
		})
		return
	}
	s.tell(func(b *browse.Browser) {
		view, err := s.NewView()
		v, _ := view.(*pageView)
		if err != nil {
			v = nil
		}
		if finish(v) {
			b.Adopt(v, address)
		} else if v != nil {
			v.Close()
		}
	})
}

func (v *pageView) Show()  { v.s.do(func() { v.shown = true; v.s.place(v) }) }
func (v *pageView) Hide()  { v.s.do(func() { v.shown = false; v.s.place(v) }) }
func (v *pageView) Focus() { v.s.do(func() { v.web.Focus() }) }
func (v *pageView) Close() {
	v.s.do(func() {
		comCall(unsafe.Pointer(v.web.GetController()), 24) // Close
		call(user32.NewProc("DestroyWindow"), v.wnd)
		comCall(v.view, 2) // Release
		v.view = nil
		v.s.views = slices.DeleteFunc(v.s.views, func(x *pageView) bool { return x == v })
	})
}

// openable are the kinds of download that open from the list. Anything else could run something, so only its folder opens.
var openable = []string{".pdf", ".txt", ".md", ".csv", ".jpg", ".jpeg", ".png", ".gif", ".webp", ".mp3", ".wav", ".flac", ".m4a", ".mp4", ".mkv", ".webm", ".mov", ".zip", ".7z", ".rar", ".docx", ".xlsx", ".pptx"}

// tried reads the page that has arrived, the way the AI on this PC would, and writes down only how much it got.
func tried(report io.Writer, page *browse.Page) {
	ctx, stop := context.WithTimeout(context.Background(), 30*time.Second)
	defer stop()
	for i := 0; i < 3; i++ { // the page may still be arriving
		time.Sleep(2 * time.Second)
		step, err := (&browse.Tools{Page: page}).Read(ctx, browse.Caller{Name: "try-out"})
		text := ""
		if err == nil {
			text, err = step.Run(ctx)
		}
		if err == nil {
			fmt.Fprintln(report, "page read:", len(text), "letters")
			return
		}
		if i == 2 {
			fmt.Fprintln(report, "page NOT read:", err)
		}
	}
}

// serve is the browser's own goroutine: it alone touches the browser.
func (s *screen) serve(b *browse.Browser, report io.Writer) {
	drawn, title, read := "", "", ""
	draw := func() {
		j, _ := json.Marshal(b.State())
		if string(j) != drawn || s.redraw {
			s.redraw = false
			drawn = string(j)
			s.do(func() { s.ui.Eval("window.draw && window.draw(" + drawn + ")") })
		}
		if now := b.Title(); now != title {
			title = now
			name := "Duskgrass browser"
			if title != "" {
				name = title + " — Duskgrass"
			}
			s.do(func() { call(user32.NewProc("SetWindowTextW"), s.wnd, uintptr(unsafe.Pointer(u16(name)))) })
		}
		if at := b.At(); report != nil && at != "" && at != read {
			if page := b.Page(); page != nil {
				read = at
				go tried(report, page)
			}
		}
	}
	b.Start()
	tick := time.NewTicker(700 * time.Millisecond)
	for {
		select {
		case f := <-s.events:
			f(b)
		case <-tick.C:
		}
		b.Private = readSettings().Hide
		b.Refresh(time.Now())
		draw()
	}
}

// link is a web address another program asked for, or none.
func browseScreen(try bool, link string) error {
	if l := strings.ToLower(link); !strings.HasPrefix(l, "http://") && !strings.HasPrefix(l, "https://") {
		link = "" // only web pages come in this way
	}
	runtime.LockOSThread()
	one, err := windows.CreateMutex(nil, false, u16(`Local\DuskgrassBrowser`+apart))
	if err == windows.ERROR_ALREADY_EXISTS { // bring the open one forward
		if w := find(0, 0, screenClass); w != 0 {
			front(uintptr(w))
		}
		if link != "" {
			r, err := toScreen(browse.Request{Tool: "visit", Arg: link})
			for i := 0; i < 60 && errors.Is(err, browse.ErrNoScreen); i++ { // it may still be starting
				time.Sleep(250 * time.Millisecond)
				r, err = toScreen(browse.Request{Tool: "visit", Arg: link})
			}
			if err == nil {
				_, err = toScreen(browse.Request{Ticket: r.Ticket})
			}
			return err
		}
		return nil
	}
	defer windows.CloseHandle(one)
	if v, err := webviewloader.GetAvailableCoreWebView2BrowserVersionString(""); err != nil || v == "" {
		return errors.New("WebView2, which comes with most Windows PCs, was not found. Install the Microsoft Edge WebView2 Runtime from Microsoft, then start Duskgrass again")
	}
	if err := os.MkdirAll(data("browser"), 0o700); err != nil {
		return err
	}
	downloads, err := windows.KnownFolderPath(windows.FOLDERID_Downloads, 0)
	if err != nil {
		return err
	}
	grass, err := web.ReadFile("web/grass.js")
	if err != nil {
		return err
	}
	var report io.Writer
	if try {
		f, err := os.Create(data("browse-try.txt"))
		if err != nil {
			return err
		}
		defer f.Close()
		v, _ := webviewloader.GetAvailableCoreWebView2BrowserVersionString("")
		fmt.Fprintln(f, "WebView2", v)
		report = f
	}
	windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED)
	call(user32.NewProc("SetProcessDpiAwarenessContext"), ^uintptr(3))

	s := &screen{todo: make(chan func(), 64), events: make(chan func(*browse.Browser), 256)}
	ready := false
	proc := windows.NewCallback(func(w windows.HWND, msg uint32, wp, lp uintptr) uintptr {
		switch msg {
		case wmCall:
			for {
				select {
				case f := <-s.todo:
					f()
				default:
					return 0
				}
			}
		case wmSize:
			if ready && wp == 1 {
				s.ui.Hide() // minimised: the grass stops; pages go on, so what is playing plays
			} else if ready {
				s.ui.Show()
				s.ui.Resize()
				for _, v := range s.views {
					s.place(v)
				}
			}
		case wmFocus:
			if ready {
				s.ui.Focus()
			}
		case wmMove:
			if ready {
				s.ui.NotifyParentWindowPositionChanged()
				for _, v := range s.views {
					v.web.NotifyParentWindowPositionChanged()
				}
			}
		case 0x0083: // WM_NCCALCSIZE: the screen's own tabs are the title bar, so Windows draws none
			if wp != 0 && !s.whole {
				top := (*int32)(unsafe.Add(*(*unsafe.Pointer)(unsafe.Pointer(&lp)), 4)) // the first rectangle's top
				was := *top
				call(user32.NewProc("DefWindowProcW"), uintptr(w), uintptr(msg), wp, lp) // the sides and bottom keep their edges
				*top = was
				if zoomed, _ := call(user32.NewProc("IsZoomed"), uintptr(w)); zoomed != 0 { // maximised, a window hangs over the screen's edge
					dpi, _ := call(user32.NewProc("GetDpiForWindow"), uintptr(w))
					frame, _ := call(user32.NewProc("GetSystemMetricsForDpi"), 33, dpi)
					padded, _ := call(user32.NewProc("GetSystemMetricsForDpi"), 92, dpi)
					*top += int32(frame + padded)
				}
				return 0
			}
		case wmClose:
			call(user32.NewProc("DestroyWindow"), uintptr(w))
			return 0
		case wmDestroy:
			call(user32.NewProc("PostQuitMessage"), 0)
			return 0
		}
		r, _ := call(user32.NewProc("DefWindowProcW"), uintptr(w), uintptr(msg), wp, lp)
		return r
	})
	plain := windows.NewCallback(func(w windows.HWND, msg uint32, wp, lp uintptr) uintptr {
		r, _ := call(user32.NewProc("DefWindowProcW"), uintptr(w), uintptr(msg), wp, lp)
		return r
	})
	var inst windows.Handle
	windows.GetModuleHandleEx(0, nil, &inst)
	s.inst = uintptr(inst)
	icon, _ := call(user32.NewProc("LoadIconW"), s.inst, 2)
	arrow, _ := call(user32.NewProc("LoadCursorW"), 0, 32512)
	back, _ := call(windows.NewLazySystemDLL("gdi32.dll").NewProc("CreateSolidBrush"), 0x0a0612)
	for class, p := range map[string]uintptr{screenClass: proc, pageClass: plain} {
		c := wndClass{proc: p, instance: s.inst, icon: icon, cursor: arrow, background: back, name: u16(class), smallIcon: icon}
		c.size = uint32(unsafe.Sizeof(c))
		call(user32.NewProc("RegisterClassExW"), uintptr(unsafe.Pointer(&c)))
	}
	if s.wnd = s.newWindow(screenClass, 0, 0x00CF0000|0x10000000|0x02000000, 0, 0); s.wnd == 0 {
		return errors.New("Windows did not open a window")
	}
	if s.ui, err = s.newChromium(s.wnd, true); err != nil {
		return err
	}
	s.ui.MessageCallback = func(m string, _ *edge.ICoreWebView2, _ *edge.ICoreWebView2WebMessageReceivedEventArgs) {
		var c browse.Command
		if json.Unmarshal([]byte(m), &c) == nil {
			if c.Do == "ready" { // this is on the window's thread
				if s.rows = uintptr(max(c.ID, 0)); len(s.views) > 0 {
					for _, v := range s.views {
						s.place(v)
					}
				}
				s.tell(func(*browse.Browser) { s.redraw = true })
				return
			}
			if s.frame(c.Do) {
				return
			}
			s.tell(func(b *browse.Browser) { b.Do(c) })
		}
	}
	if set, err := s.ui.GetSettings(); err == nil {
		set.PutAreDefaultContextMenusEnabled(false)
		set.PutIsStatusBarEnabled(false)
		set.PutIsZoomControlEnabled(false)
	}
	// reload and back on the screen itself would lose it, so keys does them for the page in front
	if set, err := s.ui.GetSettings(); err == nil {
		if s3 := set.GetICoreWebView2Settings3(); s3 != nil {
			s3.PutAreBrowserAcceleratorKeysEnabled(false)
		}
	}
	// a link or file dropped on the screen would put another page where only the screen may be
	if err := s.ui.AllowExternalDrag(false); err != nil {
		return err
	}
	ready = true
	s.ui.SetBackgroundColour(18, 6, 10, 255)

	b := browse.NewBrowser(s, browse.OpenHistory(data("browser-history.json")), data("browser-tabs.json"))
	b.Downloads = downloads
	b.OpenFile = func(name string) error {
		if name == "" {
			return open(downloads)
		}
		if !slices.Contains(openable, strings.ToLower(filepath.Ext(name))) {
			return errors.New("This kind of file is not opened from here. Open the folder to use it")
		}
		return open(filepath.Join(downloads, name))
	}
	b.Stars = browse.OpenFavourites(data("browser-favourites.json"))
	b.Leave = func() { s.do(func() { leave(s.wnd) }) }
	b.Full = func() {
		s.do(func() {
			s.byVideo = false
			s.wholeScreen(!s.whole)
		})
	}
	dark, night := int32(1), uint32(0x000a0612) // the title bar in the grass's darkest red, not white
	title := windows.NewLazySystemDLL("dwmapi.dll").NewProc("DwmSetWindowAttribute")
	title.Call(s.wnd, 20, uintptr(unsafe.Pointer(&dark)), 4)
	title.Call(s.wnd, 35, uintptr(unsafe.Pointer(&night)), 4)
	call(user32.NewProc("SetWindowPos"), s.wnd, 0, 0, 0, 0, 0, 0x0027) // the frame again, now without a title bar
	call(user32.NewProc("ShowWindow"), s.wnd, 3)                       // maximised, as a browser is used
	mayTakeFront()
	call(user32.NewProc("SetForegroundWindow"), s.wnd) // so that typing goes to it at once
	// an AI's call waits its turn and is never dropped
	agent := &browse.Agent{On: func(f func(*browse.Browser)) { s.events <- f }, Show: func() { s.do(func() { front(s.wnd) }) }}
	if end, err := agent.Serve(screenFile()); err == nil { // a failure only means no AI reaches the browser this time
		defer end()
	}
	b.Blocks = browse.OpenBlocking(data("browser-blocking.json"))
	b.Inside = browse.OpenInside(data("browser-inside.json"))
	b.Offered = browserListed
	b.Offer = func(on bool) {
		s.do(func() {
			err := listBrowser(on)
			if err == nil && on {
				err = chooseBrowser()
			}
			if err != nil {
				fail(err.Error())
			}
		})
	}
	b.Forget = func() { s.do(s.forgetPasswords) }
	if browserListed() {
		listBrowser(true)
	}
	s.ui.NavigateToString(browse.Screen(string(grass)))
	s.ui.Focus()
	go s.serve(b, report)
	if link != "" {
		s.tell(func(b *browse.Browser) {
			b.Do(browse.Command{Do: "new"})
			b.Do(browse.Command{Do: "go", Text: link})
		})
	}

	var m message
	for {
		if r, _ := call(user32.NewProc("GetMessageW"), uintptr(unsafe.Pointer(&m)), 0, 0, 0); int32(r) <= 0 {
			return nil
		}
		call(user32.NewProc("TranslateMessage"), uintptr(unsafe.Pointer(&m)))
		call(user32.NewProc("DispatchMessageW"), uintptr(unsafe.Pointer(&m)))
	}
}
