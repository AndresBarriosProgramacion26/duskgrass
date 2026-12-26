//go:build windows

package main

import (
	"html"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"github.com/wailsapp/go-webview2/pkg/edge"
	"github.com/wailsapp/go-webview2/webviewloader"
	"golang.org/x/sys/windows"
)

/* Installing and removing ask in Duskgrass's own window, one question to a screen. Where WebView2 is missing, or the
   window cannot be opened, the caller asks with a plain Windows box instead. */

const setupClass = "FieldSetup" // not the field's class: removal closes that window while this one is up

var (
	setupPicked int
	setupProc   uintptr
)

// setupPage is the whole screen. Escape picks nothing, which every caller takes as no.
func setupPage(head, text string, buttons []string, focus int) string {
	var b strings.Builder
	b.WriteString(`<!doctype html><meta charset="utf-8"><style>
*{box-sizing:border-box;margin:0}
html,body{height:100%;overflow:hidden;background:#12060a;color:#e3d7db;font:17px/1.45 "Segoe UI Variable Text","Segoe UI",sans-serif;cursor:default;user-select:none}
body{display:flex;flex-direction:column;padding:32px}
h1{font:350 32px/1.2 "Segoe UI Variable Display","Segoe UI",sans-serif;letter-spacing:-.02em;color:#f8f2f4;margin-bottom:12px}
main{flex:1;overflow-y:auto;overflow-wrap:anywhere;color:#d6c6cb}
nav{display:flex;gap:12px;padding-top:20px}
button{font:inherit;height:50px;padding:0 24px;border:0;border-radius:9px;background:rgba(227,215,219,.13);color:#f8f2f4}
button:hover{background:rgba(227,215,219,.21)}
button.main{background:#a81f24;color:#fff}
button:focus-visible{outline:2px solid rgba(255,224,214,.75);outline-offset:3px}
</style>`)
	b.WriteString(`<h1>` + html.EscapeString(head) + `</h1><main>` + html.EscapeString(text) + `</main><nav>`)
	for i, name := range buttons {
		class := ""
		if i == 0 && len(buttons) > 1 {
			class = ` class="main"`
		}
		b.WriteString(`<button` + class + ` onclick="chrome.webview.postMessage('` + strconv.Itoa(i) + `')">` + html.EscapeString(name) + `</button>`)
	}
	b.WriteString(`</nav><script>
addEventListener('keydown',e=>{if(e.key==='Escape')chrome.webview.postMessage('-1')});
document.querySelectorAll('button')[` + strconv.Itoa(focus) + `].focus({focusVisible:true});
</script>`)
	return b.String()
}

// setupScreen shows one question and returns the button picked, -1 for closed. shown is false when there was no window.
func setupScreen(head, text string, buttons []string, focus int) (picked int, shown bool) {
	if v, err := webviewloader.GetAvailableCoreWebView2BrowserVersionString(""); err != nil || v == "" {
		return -1, false
	}
	sweepSetupFolders()
	folder, err := os.MkdirTemp("", "duskgrass-setup-") // never the data folder, which removal takes away
	if err != nil {
		return -1, false
	}
	defer removeSoon(folder)
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED)
	call(user32.NewProc("SetProcessDpiAwarenessContext"), ^uintptr(3))

	var web *edge.Chromium
	ready := false
	if setupProc == 0 {
		setupProc = windows.NewCallback(func(w windows.HWND, msg uint32, wp, lp uintptr) uintptr {
			if msg == wmDestroy {
				call(user32.NewProc("PostQuitMessage"), 0)
				return 0
			}
			r, _ := call(user32.NewProc("DefWindowProcW"), uintptr(w), uintptr(msg), wp, lp)
			return r
		})
	}
	var inst windows.Handle
	windows.GetModuleHandleEx(0, nil, &inst)
	icon, _ := call(user32.NewProc("LoadIconW"), uintptr(inst), 2)
	arrow, _ := call(user32.NewProc("LoadCursorW"), 0, 32512)
	back, _ := call(windows.NewLazySystemDLL("gdi32.dll").NewProc("CreateSolidBrush"), 0x0a0612)
	c := wndClass{proc: setupProc, instance: uintptr(inst), icon: icon, cursor: arrow, background: back, name: u16(setupClass), smallIcon: icon}
	c.size = uint32(unsafe.Sizeof(c))
	call(user32.NewProc("RegisterClassExW"), uintptr(unsafe.Pointer(&c))) // a second screen finds it registered

	dpi, _ := call(user32.NewProc("GetDpiForSystem"))
	if dpi == 0 {
		dpi = 96
	}
	width, height := 560*dpi/96, 320*dpi/96
	sw, sh := screenSize()
	const caption, sysMenu = 0x00C00000, 0x00080000
	w, _ := call(user32.NewProc("CreateWindowExW"), 0, uintptr(unsafe.Pointer(u16(setupClass))), uintptr(unsafe.Pointer(u16(title))),
		caption|sysMenu, (sw-width)/2, (sh-height)/2, width, height, 0, 0, uintptr(inst), 0)
	if w == 0 {
		return -1, false
	}
	dark := int32(1)
	call(dwm.NewProc("DwmSetWindowAttribute"), w, 20, uintptr(unsafe.Pointer(&dark)), 4) // a dark title bar

	web = edge.NewChromium()
	web.DataPath = folder
	web.AdditionalBrowserArgs = []string{"--disable-background-networking", "--disable-component-update", "--disable-breakpad"}
	web.SetErrorCallback(func(err error) { fail("The window stopped: " + err.Error()) })
	setupPicked = -1
	web.MessageCallback = func(m string, _ *edge.ICoreWebView2, _ *edge.ICoreWebView2WebMessageReceivedEventArgs) {
		if n, err := strconv.Atoi(m); err == nil && ready {
			setupPicked, ready = n, false
			call(user32.NewProc("PostMessageW"), w, wmClose, 0, 0)
		}
	}
	call(user32.NewProc("ShowWindow"), w, 5)
	web.Embed(w)
	web.SetBackgroundColour(18, 6, 10, 255)
	if s, err := web.GetSettings(); err == nil {
		s.PutIsStatusBarEnabled(false)
		s.PutAreDefaultContextMenusEnabled(false)
		s.PutIsZoomControlEnabled(false)
		s.PutAreDevToolsEnabled(false)
	}
	web.Resize()
	web.NavigateToString(setupPage(head, text, buttons, focus))
	ready = true
	mayTakeFront()
	call(user32.NewProc("SetForegroundWindow"), w)
	web.Focus()

	var m message
	for {
		r, _ := call(user32.NewProc("GetMessageW"), uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			break
		}
		call(user32.NewProc("TranslateMessage"), uintptr(unsafe.Pointer(&m)))
		call(user32.NewProc("DispatchMessageW"), uintptr(unsafe.Pointer(&m)))
	}
	web.ShuttingDown()
	closeView(web.GetController())
	return setupPicked, true
}

// closeView ends the web view's own programs, which otherwise hold its folder until Duskgrass itself ends. The library
// gives the controller but not this call: Close is the 25th entry of ICoreWebView2Controller's table.
func closeView(c *edge.ICoreWebView2Controller) {
	if c == nil {
		return
	}
	table := *(**[25]uintptr)(unsafe.Pointer(c))
	syscall.SyscallN(table[24], uintptr(unsafe.Pointer(c)))
}

// removeSoon removes a folder whose files are let go of a moment after the web view is closed.
func removeSoon(folder string) {
	for i := 0; os.RemoveAll(folder) != nil && i < 40; i++ {
		time.Sleep(100 * time.Millisecond)
	}
}

// sweepSetupFolders removes what an earlier question left behind. A recent one may be another's that is still open.
func sweepSetupFolders() {
	old, _ := filepath.Glob(filepath.Join(os.TempDir(), "duskgrass-setup-*"))
	for _, f := range old {
		if i, err := os.Stat(f); err == nil && time.Since(i.ModTime()) > 10*time.Minute {
			os.RemoveAll(f)
		}
	}
}
