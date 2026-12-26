package main

import (
	"os"
	"strings"
	"testing"
	"time"
	"unsafe"

	"field/clip"
	"field/grab"

	"golang.org/x/sys/windows"
)

// Draws around a part of the screen with a mouse of its own and looks at what was copied, so it runs only where that is
// wanted: DUSKGRASS_GRAB=1.
func TestGrabOnThisWindows(t *testing.T) {
	if os.Getenv("DUSKGRASS_GRAB") != "1" {
		t.Skip("it moves the mouse and copies; set DUSKGRASS_GRAB=1")
	}
	cover := func() uintptr {
		w, _ := call(user32.NewProc("FindWindowW"), uintptr(unsafe.Pointer(u16(coverClass))), 0)
		return w
	}
	up := func() uintptr {
		for range 100 {
			if w := cover(); w != 0 {
				time.Sleep(300 * time.Millisecond) // until it is drawn
				return w
			}
			time.Sleep(20 * time.Millisecond)
		}
		return 0
	}
	type got struct {
		pix  []byte
		w, h int
		err  error
	}
	take := func(do func(w uintptr)) got {
		c := make(chan got, 1)
		go func() {
			pix, w, h, err := chosenPart(false)
			c <- got{pix, w, h, err}
		}()
		w := up()
		if w == 0 {
			t.Fatal("the cover did not come up")
		}
		do(w)
		select {
		case g := <-c:
			if cover() != 0 {
				t.Error("the cover stayed")
			}
			return g
		case <-time.After(5 * time.Second):
			t.Fatal("it did not end")
			return got{}
		}
	}
	post := func(w uintptr, msg, wp uintptr, x, y int) {
		call(user32.NewProc("PostMessageW"), w, msg, wp, uintptr(y<<16|x))
	}
	g := take(func(w uintptr) { post(w, 0x201, 1, 100, 100); post(w, 0x200, 1, 300, 220); post(w, 0x202, 0, 339, 219) })
	if g.err != nil || g.w != 240 || g.h != 120 || len(g.pix) != 240*120*4 {
		t.Fatal(g.w, g.h, g.err)
	}
	if g := take(func(w uintptr) { post(w, 0x100, 0x1B, 0, 0) }); g.err != nil || g.pix != nil {
		t.Error("Escape gave a picture", g.err)
	}
	sw, _ := call(user32.NewProc("GetSystemMetrics"), 0)
	if g := take(func(w uintptr) { post(w, 0x100, 0x0D, 0, 0) }); g.err != nil || g.w < int(sw) {
		t.Error("Enter gave", g.w, g.err)
	}
	if err := clip.PutPicture([]byte("png"), grab.DIB(g.pix, g.w, g.h)); err != nil {
		t.Error(err)
	}
	if ok, _ := call(user32.NewProc("IsClipboardFormatAvailable"), 8); ok == 0 {
		t.Error("no picture on the clipboard")
	}
}

// Writes words into a picture and has Windows read them.
func TestWordsOnThisWindows(t *testing.T) {
	if os.Getenv("DUSKGRASS_GRAB") != "1" {
		t.Skip("set DUSKGRASS_GRAB=1")
	}
	screen, _ := call(user32.NewProc("GetDC"), 0)
	defer call(user32.NewProc("ReleaseDC"), 0, screen)
	const w, h = 640, 120
	c, ok := newCanvas(screen, w, h)
	if !ok {
		t.Fatal("nothing to draw in")
	}
	defer c.free()
	for i := range c.pix {
		c.pix[i] = 255
	}
	font, _ := call(gdi32.NewProc("CreateFontW"), ^uintptr(23), 0, 0, 0, 400, 0, 0, 0, 1, 0, 0, 5, 0, uintptr(unsafe.Pointer(u16("Segoe UI"))))
	old, _ := call(gdi32.NewProc("SelectObject"), c.dc, font)
	for i, s := range []string{"Meadow grass in the evening", "Order 4821 leaves on Friday"} {
		u, _ := windows.UTF16FromString(s)
		call(gdi32.NewProc("TextOutW"), c.dc, 20, uintptr(16+44*i), uintptr(unsafe.Pointer(&u[0])), uintptr(len(u)-1))
	}
	call(gdi32.NewProc("GdiFlush"))
	call(gdi32.NewProc("SelectObject"), c.dc, old)
	call(gdi32.NewProc("DeleteObject"), font)
	at := time.Now()
	text, err := readWords(grab.Cut(c.pix, w, grab.Rect{R: w, B: h}), w, h)
	t.Logf("%q in %s", text, time.Since(at).Round(time.Millisecond))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(text, "Meadow grass") || !strings.Contains(text, "4821") || strings.Count(text, "\r\n") != 1 {
		t.Error("that is not what was written")
	}
}
