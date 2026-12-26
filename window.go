//go:build windows

package main

import (
	"errors"
	"os"
	"runtime"
	"strings"
	"unsafe"

	"github.com/wailsapp/go-webview2/pkg/edge"
	"github.com/wailsapp/go-webview2/webviewloader"
	"golang.org/x/sys/windows"
)

/* The field's own window: it fills the screen, as a window or as the desktop itself, and shows the page with WebView2,
   the web view that comes with Windows. No browser is involved. */

const className = "FieldWindow"

const (
	wmDestroy = 0x0002
	wmMove    = 0x0003
	wmSize    = 0x0005
	wmFocus   = 0x0007
	wmClose   = 0x0010
	wmDisplay = 0x007E
	wmTimer   = 0x0113

	swMinimise = 6
	swRestore  = 9
)

type wndClass struct {
	size, style                        uint32
	proc                               uintptr
	clsExtra, wndExtra                 int32
	instance, icon, cursor, background uintptr
	menu, name                         *uint16
	smallIcon                          uintptr
}

type message struct {
	wnd            windows.HWND
	msg            uint32
	wParam, lParam uintptr
	time           uint32
	x, y           int32
}

func window() windows.HWND { return find(0, 0, className) }

func screenSize() (w, h uintptr) {
	w, _ = call(user32.NewProc("GetSystemMetrics"), 0)
	h, _ = call(user32.NewProc("GetSystemMetrics"), 1)
	return
}

// openWindow shows the page and returns once the window is closed. The web view keeps its files in the data folder, so removing that removes them too.
func openWindow(url string, extra []string, behind, withBar, cover bool, poke func(), tell func(string, any)) error {
	onDesktop.Store(behind)
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if v, err := webviewloader.GetAvailableCoreWebView2BrowserVersionString(""); err != nil || v == "" {
		return errors.New("WebView2, which comes with most Windows PCs, was not found. Install the Microsoft Edge WebView2 Runtime from Microsoft, then start Duskgrass again")
	}
	folder := data("webview" + apart)
	if err := os.MkdirAll(folder, 0o700); err != nil {
		return err
	}
	windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED)
	call(user32.NewProc("SetProcessDpiAwarenessContext"), ^uintptr(3)) // per monitor, version 2

	web := edge.NewChromium()
	web.DataPath = folder
	web.AdditionalBrowserArgs = append(extra, "--disable-background-networking", "--disable-component-update", "--disable-breakpad", "--disk-cache-size=1048576",
		"--disable-features=Translate,OptimizationHints,MediaRouter,SpareRendererForSitePerProcess,msSmartScreenProtection")
	web.SetErrorCallback(func(err error) { fail("The window stopped: " + err.Error()) })
	// The library ends the program on any error, and Windows refuses the keyboard to a view that is not on screen yet, as
	// with --show right after a quit. That is no reason to stop, so this asks it directly and lets a refusal be.
	focus := func() {
		if c := web.GetController(); c != nil {
			c.MoveFocus(edge.COREWEBVIEW2_MOVE_FOCUS_REASON_PROGRAMMATIC)
		}
	}
	ready, resting, beat := false, false, 0
	var top desk
	line := bar{tell: tell}
	rest := func() { // the page stops drawing while nothing of it can be seen
		isUp.Store(top.lifted)
		if c := !top.lifted && covered(); c != resting {
			if resting = c; c {
				web.Hide()
			} else {
				web.Show()
				poke()
			}
		}
	}

	var openBar func()
	uncover := func(w windows.HWND) {
		cover = false
		top.lifted = true // nothing is open yet: Duskgrass is in front until something else is
		sw, sh := screenSize()
		call(user32.NewProc("SetWindowPos"), uintptr(w), ^uintptr(1), 0, 0, sw, sh-barHeight, 0)
		web.Resize()
		if line.wnd != 0 {
			line.dock()
		}
		mayTakeFront()
		call(user32.NewProc("SetForegroundWindow"), uintptr(w))
		focus()
	}
	proc := windows.NewCallback(func(w windows.HWND, msg uint32, wp, lp uintptr) uintptr {
		if ready && behind && wheelMessage(msg, wp) {
			return 0
		}
		switch msg {
		case wmPosChanging:
			if behind && !cover {
				top.hold(lp)
			}
		case wmSysCommand:
			if behind && wp&0xFFF0 == 0xF060 { // Alt+F4 on the desktop closes nothing
				top.lower(w, true)
				return 0
			}
		case wmHotKey, wmShow:
			box := false
			if msg == wmHotKey && appKeys.Press(int(wp)) {
				return 0
			}
			if msg == wmHotKey && wp >= 1 && int(wp) <= len(keys) {
				k := keys[wp-1]
				if k.run != nil {
					go k.run()
					return 0
				}
				box = k.ask
			}
			if ready && behind {
				if top.lifted && msg == wmHotKey && windows.GetForegroundWindow() == w {
					top.lower(w, true)
				} else if top.then = ""; top.come(w) {
					focus()
					cameBack()
					if box {
						tell("box", true)
					}
				}
				rest()
			}
			return 0
		case wmStartKey, wmPowerKey:
			if ready && behind {
				view := "menu"
				if msg == wmStartKey {
					view = "start"
					if top.lifted && windows.GetForegroundWindow() == w {
						view = "winkey" // pressed again: the page closes Start and goes back
					}
				}
				if top.then = view; top.come(w) {
					focus()
					cameBack()
					tell("page", view)
				}
				rest()
			}
			return 0
		case wmYield:
			top.lower(w, false)
			rest()
			return 0
		case wmSettle:
			if cover {
				uncover(w)
			}
			return 0
		case wmDrag:
			drag(w)
			return 0
		case wmAway:
			top.lower(w, true)
			rest()
			return 0
		case wmFront:
			select {
			case frontMoved <- struct{}{}:
			default:
			}
			if ready {
				top.front(w)
				if behind && windows.GetForegroundWindow() == w { // what was in front has closed or been left
					cameBack()
				}
				rest()
				line.follow()
				followKeys()
			}
			return 0
		case wmSize:
			if ready {
				if wp == 1 { // minimised: the page stops drawing
					web.Hide()
				} else {
					web.Resize()
					web.Show()
				}
			}
		case wmMove:
			web.NotifyParentWindowPositionChanged()
		case wmFocus:
			if ready {
				focus()
			}
		case wmTimer:
			if wp == chaseTimer {
				if top.goal != 0 && top.step(w) {
					focus()
					if top.then != "" {
						tell("page", top.then) // the Windows key: Start, not only the first screen
					}
					rest()
				}
				return 0
			}
			if cover && beat > 25 { // the page never came: whatever is below must be reachable
				uncover(w)
			}
			if ready {
				rest()
			}
			line.follow()
			if beat++; beat%3 == 0 {
				takeKeys(w) // a key that another program has just let go of is Duskgrass's within seconds; it does nothing while all are held
				if behind {
					wheelFollow(w)
				}
			}
			if beat%20 == 0 {
				followKeys()
			}
			return 0
		case wmDisplay:
			if line.wnd != 0 {
				line.dock()
			}
			sw, sh := screenSize()
			if behind {
				sh -= barHeight
			}
			call(user32.NewProc("SetWindowPos"), uintptr(w), 0, 0, 0, sw, sh, 0x0014) // same place in the order, no focus
		case wmPeek:
			line.show()
			return 0
		case wmBarOff:
			line.close()
			return 0
		case wmBarOn:
			if line.wnd == 0 && ready && behind {
				openBar()
			}
			return 0
		case wmClose:
			appKeys.Close()
			closeWheel()
			line.close()
			call(user32.NewProc("DestroyWindow"), uintptr(w))
			return 0
		case wmDestroy:
			call(user32.NewProc("PostQuitMessage"), 0)
			return 0
		}
		r, _ := call(user32.NewProc("DefWindowProcW"), uintptr(w), uintptr(msg), wp, lp)
		return r
	})
	var inst windows.Handle
	windows.GetModuleHandleEx(0, nil, &inst)
	icon, _ := call(user32.NewProc("LoadIconW"), uintptr(inst), 2)
	arrow, _ := call(user32.NewProc("LoadCursorW"), 0, 32512)
	back, _ := call(windows.NewLazySystemDLL("gdi32.dll").NewProc("CreateSolidBrush"), 0x0a0612) // the field's darkest red, so nothing flashes white
	c := wndClass{proc: proc, instance: uintptr(inst), icon: icon, cursor: arrow, background: back, name: u16(className), smallIcon: icon}
	c.size = uint32(unsafe.Sizeof(c))
	call(user32.NewProc("RegisterClassExW"), uintptr(unsafe.Pointer(&c)))
	sw, sh := screenSize()
	if behind && !cover {
		sh -= barHeight // the taskbar's or the bar's place
	}
	const popup, visible, minimiseBox, sysMenu = 0x80000000, 0x10000000, 0x00020000, 0x00080000
	style, exStyle := uintptr(popup|visible|minimiseBox|sysMenu), uintptr(0)
	if behind {
		style, exStyle = wsPopup, wsExTool
	}
	w, _ := call(user32.NewProc("CreateWindowExW"), exStyle, uintptr(unsafe.Pointer(u16(className))), uintptr(unsafe.Pointer(u16(title))), style, 0, 0, sw, sh, 0, 0, uintptr(inst), 0)
	if w == 0 {
		return errors.New("Windows did not open a window")
	}
	field.Store(w)
	if behind {
		top.begin(windows.HWND(w))
		if cover { // from the first moment of sign-in, over all that Explorer puts up, until the page is there
			call(user32.NewProc("SetWindowPos"), w, ^uintptr(0), 0, 0, 0, 0, keepPlace|withoutFocus)
		}
		call(user32.NewProc("ShowWindow"), w, 4) // shown without taking the focus
		go watchWinKey()
	}
	web.Embed(w)
	ready = true
	web.SetBackgroundColour(18, 6, 10, 255)
	if s, err := web.GetSettings(); err == nil {
		s.PutIsStatusBarEnabled(false)
		s.PutAreDefaultContextMenusEnabled(false)
		s.PutIsZoomControlEnabled(false)
		s.PutAreDevToolsEnabled(strings.Contains(strings.Join(extra, " "), "remote-debugging"))
		s.PutIsBuiltInErrorPageEnabled(false)
		if s3 := s.GetICoreWebView2Settings3(); s3 != nil {
			s3.PutAreBrowserAcceleratorKeysEnabled(false)
		}
	}
	web.Resize()
	web.Navigate(url)
	barProc := windows.NewCallback(func(w windows.HWND, msg uint32, wp, lp uintptr) uintptr {
		if msg == 0x0021 { // a click on the bar takes the focus from no program
			return 3
		}
		r, _ := call(user32.NewProc("DefWindowProcW"), uintptr(w), uintptr(msg), wp, lp)
		return r
	})
	openBar = func() {
		if err := line.open(inst, barProc, faultBarURL(strings.Replace(url, "/?", "/bar.html?", 1)), icon, web.AdditionalBrowserArgs); err != nil {
			line.close()
		}
	}
	if behind {
		wheelSetup(inst, url, web.AdditionalBrowserArgs)
	}
	if behind && withBar {
		openBar()
	}
	if behind {
		call(user32.NewProc("SetTimer"), w, 1, 1000, 0)
	} else {
		focus()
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
