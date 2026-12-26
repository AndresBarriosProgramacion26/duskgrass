//go:build windows

package main

import (
	"runtime"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

/* The small line at the foot of the screen that says the microphone is on: a red mark that grows with the voice, and a few
   words. It lies over every window, takes no click and never takes the keyboard from the program being typed into. Its
   title says the same words, for a screen reader. */

type captionLine struct {
	sync.Mutex
	once  sync.Once
	wnd   atomic.Uintptr
	words string
	live  bool
	level atomic.Int32 // 0 to 100
	until time.Time    // zero: stays
}

var caption captionLine

const captionWide, captionHigh = 560, 52

// show puts words on the line. live adds the red mark; after leaves them that long; no words takes the line away.
func (c *captionLine) show(words string, live bool, after time.Duration) {
	c.once.Do(func() {
		ready := make(chan struct{})
		go c.run(ready)
		<-ready
	})
	c.Lock()
	c.words, c.live, c.until = words, live, time.Time{}
	if after > 0 {
		c.until = time.Now().Add(after)
	}
	c.Unlock()
	if w := c.wnd.Load(); w != 0 {
		call(user32.NewProc("PostMessageW"), w, 0x8001, 0, 0)
	}
}

func (c *captionLine) loud(level float64) { c.level.Store(int32(min(100, level*600))) }

func (c *captionLine) run(ready chan struct{}) {
	runtime.LockOSThread()
	gdi := windows.NewLazySystemDLL("gdi32.dll")
	brush := func(rgb uint32) uintptr { r, _ := call(gdi.NewProc("CreateSolidBrush"), uintptr(rgb)); return r }
	back, red := brush(0x001A1C1F), brush(0x003B3BE0) // 0x00BBGGRR
	font, _ := call(gdi.NewProc("CreateFontW"), ^uintptr(19), 0, 0, 0, 400, 0, 0, 0, 1, 0, 0, 5, 0, uintptr(unsafe.Pointer(u16("Segoe UI"))))
	shown := ""
	proc := windows.NewCallback(func(w windows.HWND, msg uint32, wp, lp uintptr) uintptr {
		switch msg {
		case 0x8001, 0x0113: // new words, or the timer
			c.Lock()
			words, live := c.words, c.live
			if !c.until.IsZero() && time.Now().After(c.until) {
				words, c.words, c.until = "", "", time.Time{}
			}
			c.Unlock()
			if words == "" {
				shown = ""
				call(user32.NewProc("ShowWindow"), uintptr(w), 0)
				return 0
			}
			if words != shown {
				shown = words
				call(user32.NewProc("SetWindowTextW"), uintptr(w), uintptr(unsafe.Pointer(u16(words))))
				var a struct{ l, t, r, b int32 } // the screen beside the taskbar
				call(user32.NewProc("SystemParametersInfoW"), 0x30, 0, uintptr(unsafe.Pointer(&a)), 0)
				call(user32.NewProc("SetWindowPos"), uintptr(w), ^uintptr(0), uintptr((a.l+a.r-captionWide)/2), uintptr(a.b-captionHigh-24), captionWide, captionHigh, 0x0050)
			}
			if live || msg == 0x8001 {
				call(user32.NewProc("InvalidateRect"), uintptr(w), 0, 0)
			}
			return 0
		case 0x000F: // paint
			var p struct {
				dc       uintptr
				erase    int32
				rect     [4]int32
				restore  int32
				update   int32
				reserved [32]byte
			}
			dc, _ := call(user32.NewProc("BeginPaint"), uintptr(w), uintptr(unsafe.Pointer(&p)))
			c.Lock()
			words, live := c.words, c.live
			c.Unlock()
			all := [4]int32{0, 0, captionWide, captionHigh}
			call(user32.NewProc("FillRect"), dc, uintptr(unsafe.Pointer(&all)), back)
			left := int32(18)
			if live {
				r := 7 + c.level.Load()/14
				call(gdi.NewProc("SelectObject"), dc, red)
				pen, _ := call(gdi.NewProc("GetStockObject"), 8) // no outline
				call(gdi.NewProc("SelectObject"), dc, pen)
				x, y := int32(30), int32(captionHigh/2)
				call(gdi.NewProc("Ellipse"), dc, uintptr(x-r), uintptr(y-r), uintptr(x+r), uintptr(y+r))
				left = 52
				words += ". Esc drops it"
			}
			call(gdi.NewProc("SelectObject"), dc, font)
			call(gdi.NewProc("SetBkMode"), dc, 1)
			call(gdi.NewProc("SetTextColor"), dc, 0x00E8ECEE)
			box := [4]int32{left, 0, captionWide - 14, captionHigh}
			text, _ := windows.UTF16FromString(words)
			call(user32.NewProc("DrawTextW"), dc, uintptr(unsafe.Pointer(&text[0])), ^uintptr(0), uintptr(unsafe.Pointer(&box)), 0x8024) // one line, middle, shortened
			call(user32.NewProc("EndPaint"), uintptr(w), uintptr(unsafe.Pointer(&p)))
			return 0
		}
		r, _ := call(user32.NewProc("DefWindowProcW"), uintptr(w), uintptr(msg), wp, lp)
		return r
	})
	name := u16("DuskgrassCaption")
	wc := wndClass{proc: proc, name: name}
	wc.size = uint32(unsafe.Sizeof(wc))
	call(user32.NewProc("RegisterClassExW"), uintptr(unsafe.Pointer(&wc)))
	// layered, on top, no activation, clicks go through, not in the taskbar
	w, _ := call(user32.NewProc("CreateWindowExW"), 0x00080000|0x8|0x08000000|0x20|0x80, uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(u16(""))), 0x80000000, 0, 0, captionWide, captionHigh, 0, 0, 0, 0)
	call(user32.NewProc("SetLayeredWindowAttributes"), w, 0, 235, 2)
	call(user32.NewProc("SetTimer"), w, 1, 100, 0)
	round := int32(2) // Windows 11 rounds the corners; earlier Windows ignores this
	call(dwm.NewProc("DwmSetWindowAttribute"), w, 33, uintptr(unsafe.Pointer(&round)), 4)
	c.wnd.Store(w)
	close(ready)
	var m message
	for {
		r, _ := call(user32.NewProc("GetMessageW"), uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			return
		}
		call(user32.NewProc("DispatchMessageW"), uintptr(unsafe.Pointer(&m)))
	}
}
