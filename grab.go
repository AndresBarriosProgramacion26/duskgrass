//go:build windows

package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sync"
	"time"
	"unsafe"

	"field/clip"
	"field/grab"
	"field/part"

	"golang.org/x/sys/windows"
)

/* A picture of a part of the screen, or the words in it, in place of the Snipping Tool. The screen stands still under a
   dim cover; the person draws around what they want, or clicks a window. The picture is copied and kept in Pictures,
   Screenshots. The words are read by the reader that comes with Windows, on this PC. Not while a game has the screen. */

var _ = plugIn(piece{
	Part: part.Part{ID: "grab", Name: "Pictures of the screen", About: "Win + Alt + A copies a part of the screen, Win + Alt + X the words in it", Slot: part.Feature,
		Touches: &part.Touches{Uses: []string{"clipboard"}, Files: []string{"pictures:write"}}},
	actions: func() []action {
		return []action{
			{id: "grab", words: "take a picture of a part of the screen (a screenshot). The owner draws around the part, and it is copied and kept in Pictures. Name is empty", do: plain(func(string) error { return grabFromPage(false) })},
			{id: "grab-words", words: "copy the words out of a picture, a video or anything on the screen. The owner draws around them. Name is empty", do: plain(func(string) error { return grabFromPage(true) })},
		}
	},
})

func printScreenFile() string { return data("print-screen") }

// printScreenOurs says whether the person gave Print Screen to Duskgrass, on the page of everyday settings.
func printScreenOurs() bool { return exists(printScreenFile()) && partOn("grab") }

// grabKey is for the keys, which have nobody to tell of a problem but the bar.
func grabKey(words bool) func() error {
	return func() error {
		if !partOn("grab") || playing() {
			return nil
		}
		err := grabScreen(words)
		if err != nil {
			chime(0x30, err.Error())
		}
		return err
	}
}

func grabFromPage(words bool) error {
	if playing() {
		return errors.New("Not while a game has the screen")
	}
	ask(wmYield)                       // the page the person asked on is not what they want a picture of
	time.Sleep(350 * time.Millisecond) // until it has gone
	return grabScreen(words)
}

func grabScreen(words bool) error {
	if !grabbing.TryLock() {
		return nil // the cover is up already
	}
	defer grabbing.Unlock()
	pix, w, h, err := chosenPart(words)
	if err != nil || pix == nil {
		return err
	}
	if words {
		text, err := readWords(pix, w, h)
		if err != nil {
			return err
		}
		if text == "" {
			return errors.New("No words were found there")
		}
		if err := clip.Put(text, false); err != nil {
			return err
		}
		chime(0x40, "Copied the words")
		return nil
	}
	png, err := grab.PNG(pix, w, h)
	if err != nil {
		return errors.New("The picture could not be made")
	}
	copied, kept := clip.PutPicture(png, grab.DIB(pix, w, h)), keepPicture(png)
	switch {
	case copied != nil && kept != nil:
		return errors.New("The picture could not be copied or kept")
	case copied != nil:
		chime(0x40, "The picture is in Pictures, Screenshots. It could not be copied")
	case kept != nil:
		chime(0x40, "Copied the picture. It could not be kept in Pictures")
	default:
		chime(0x40, "Copied the picture, and kept it in Pictures, Screenshots")
	}
	return nil
}

func keepPicture(png []byte) error {
	dir, err := windows.KnownFolderPath(windows.FOLDERID_Screenshots, 0)
	if err != nil {
		p, err := windows.KnownFolderPath(windows.FOLDERID_Pictures, 0)
		if err != nil {
			return err
		}
		dir = filepath.Join(p, "Screenshots")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(filepath.Join(dir, grab.Name(time.Now())), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644) // never over another
	if err != nil {
		return err
	}
	_, err = f.Write(png)
	return errors.Join(err, f.Close())
}

/* ---------- the cover ---------- */

var grabbing sync.Mutex

var gdi32 = windows.NewLazySystemDLL("gdi32.dll")

// canvas is a picture that both Windows and Duskgrass can draw in.
type canvas struct {
	dc, bitmap, old uintptr
	pix             []byte
}

func newCanvas(like uintptr, w, h int) (c canvas, ok bool) {
	head := struct {
		size          uint32
		w, h          int32
		planes, bits  uint16
		pack, bytes   uint32
		x, y          int32
		used, matters uint32
	}{40, int32(w), int32(-h), 1, 32, 0, 0, 0, 0, 0, 0} // less than nothing high: the top row first
	var at *byte
	c.dc, _ = call(gdi32.NewProc("CreateCompatibleDC"), like)
	c.bitmap, _ = call(gdi32.NewProc("CreateDIBSection"), like, ptr(&head), 0, uintptr(unsafe.Pointer(&at)), 0, 0)
	if c.dc == 0 || c.bitmap == 0 || at == nil {
		c.free()
		return c, false
	}
	c.old, _ = call(gdi32.NewProc("SelectObject"), c.dc, c.bitmap)
	c.pix = unsafe.Slice(at, w*h*4)
	return c, true
}

func (c *canvas) free() {
	if c.old != 0 {
		call(gdi32.NewProc("SelectObject"), c.dc, c.old)
	}
	if c.bitmap != 0 {
		call(gdi32.NewProc("DeleteObject"), c.bitmap)
	}
	if c.dc != 0 {
		call(gdi32.NewProc("DeleteDC"), c.dc)
	}
	*c = canvas{}
}

func (c *canvas) copyTo(dc uintptr, r grab.Rect) {
	call(gdi32.NewProc("BitBlt"), dc, uintptr(r.L), uintptr(r.T), uintptr(r.W()), uintptr(r.H()), c.dc, uintptr(r.L), uintptr(r.T), 0xCC0020)
}

const coverClass = "DuskgrassCover"

// cover is what the window that lies over the screen works with. There is one at a time.
type cover struct {
	left, top           int32 // where the screens begin, which is below nothing with a second one to the left
	all                 grab.Rect
	seen, dim, back     canvas
	windows             []grab.Rect
	x0, y0, x, y        int32
	down, done, whole   bool
	words               bool
	red, panel, bigFont uintptr
	chosen              grab.Rect
}

var covering *cover

func (c *cover) meant() (grab.Rect, bool) {
	if !c.down {
		return grab.Meant(c.x, c.y, c.x, c.y, c.windows, c.all)
	}
	return grab.Meant(c.x0, c.y0, c.x, c.y, c.windows, c.all)
}

// screenAt is the whole of the screen the pointer is on.
func (c *cover) screenAt() grab.Rect {
	info := struct {
		size       uint32
		all, space grab.Rect
		flags      uint32
	}{size: 40}
	at := uint64(uint32(c.x+c.left)) | uint64(uint32(c.y+c.top))<<32
	m, _ := call(user32.NewProc("MonitorFromPoint"), uintptr(at), 2)
	if ok, _ := call(user32.NewProc("GetMonitorInfoW"), m, ptr(&info)); ok == 0 {
		return c.all
	}
	r := info.all
	return grab.Rect{L: r.L - c.left, T: r.T - c.top, R: r.R - c.left, B: r.B - c.top}.Within(c.all)
}

func (c *cover) paint(dc uintptr) {
	r, drawn := c.meant()
	c.dim.copyTo(c.back.dc, c.all)
	c.seen.copyTo(c.back.dc, r)
	for _, e := range []grab.Rect{{L: r.L, T: r.T, R: r.R, B: r.T + 2}, {L: r.L, T: r.B - 2, R: r.R, B: r.B}, {L: r.L, T: r.T, R: r.L + 2, B: r.B}, {L: r.R - 2, T: r.T, R: r.R, B: r.B}} {
		call(user32.NewProc("FillRect"), c.back.dc, ptr(&e), c.red)
	}
	say, s := "Draw around it, or click a window. Enter takes the whole screen, Esc leaves", c.screenAt()
	if c.words {
		say = "Draw around the words to copy them, or click a window. Esc leaves"
	}
	box := grab.Rect{L: (s.L+s.R)/2 - 340, T: s.T + 40, R: (s.L+s.R)/2 + 340, B: s.T + 84}
	if drawn {
		say = fmt.Sprintf("%d × %d", r.W(), r.H())
		box = grab.Rect{L: r.L, T: r.B + 8, R: r.L + 130, B: r.B + 42}
		if box.B > s.B {
			box.T, box.B = r.B-42, r.B-8
		}
	}
	call(user32.NewProc("FillRect"), c.back.dc, ptr(&box), c.panel)
	call(gdi32.NewProc("SelectObject"), c.back.dc, c.bigFont)
	call(gdi32.NewProc("SetBkMode"), c.back.dc, 1)
	call(gdi32.NewProc("SetTextColor"), c.back.dc, 0x00E8ECEE)
	text, _ := windows.UTF16FromString(say)
	call(user32.NewProc("DrawTextW"), c.back.dc, uintptr(unsafe.Pointer(&text[0])), ^uintptr(0), ptr(&box), 0x25) // one line, in the middle both ways
	c.back.copyTo(dc, c.all)
}

var coverProc = windows.NewCallback(func(w windows.HWND, msg uint32, wp, lp uintptr) uintptr {
	c := covering
	if c == nil {
		r, _ := call(user32.NewProc("DefWindowProcW"), uintptr(w), uintptr(msg), wp, lp)
		return r
	}
	at := func() { c.x, c.y = int32(int16(lp)), int32(int16(lp>>16)) }
	end := func(r grab.Rect) { c.chosen, c.done = r, true }
	again := func() { call(user32.NewProc("InvalidateRect"), uintptr(w), 0, 0) }
	switch msg {
	case 0x000F: // paint
		p := struct {
			dc   uintptr
			rest [64]byte
		}{}
		dc, _ := call(user32.NewProc("BeginPaint"), uintptr(w), ptr(&p))
		c.paint(dc)
		call(user32.NewProc("EndPaint"), uintptr(w), ptr(&p))
		return 0
	case 0x0014: // paint does all of it
		return 1
	case 0x0200: // moved
		if x, y := c.x, c.y; true {
			if at(); c.x != x || c.y != y {
				again()
			}
		}
		return 0
	case 0x0201: // the button goes down
		at()
		c.x0, c.y0, c.down = c.x, c.y, true
		call(user32.NewProc("SetCapture"), uintptr(w))
		again()
		return 0
	case 0x0202: // and up
		if c.down {
			at()
			r, _ := c.meant()
			end(r)
		}
		return 0
	case 0x0204, 0x0113, 0x0010: // the other button, nobody there for a minute, or asked to close
		end(grab.Rect{})
		return 0
	case 0x0100:
		switch wp {
		case 0x1B:
			end(grab.Rect{})
		case 0x0D:
			end(c.screenAt())
		}
		return 0
	case 0x0006: // another program came to the front
		if wp&0xFFFF == 0 {
			end(grab.Rect{})
		}
		return 0
	}
	r, _ := call(user32.NewProc("DefWindowProcW"), uintptr(w), uintptr(msg), wp, lp)
	return r
})

// chosenPart covers the screens until a part is chosen. It gives nothing when the person left.
func chosenPart(words bool) (pix []byte, w, h int, err error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	failed := errors.New("Windows did not give a picture of the screen")
	metric := func(n uintptr) int32 { v, _ := call(user32.NewProc("GetSystemMetrics"), n); return int32(v) }
	c := &cover{left: metric(76), top: metric(77), words: words}
	c.all = grab.Rect{R: metric(78), B: metric(79)}
	if c.all.R <= 0 || c.all.B <= 0 {
		return nil, 0, 0, failed
	}
	screen, _ := call(user32.NewProc("GetDC"), 0)
	defer call(user32.NewProc("ReleaseDC"), 0, screen)
	for _, v := range []*canvas{&c.seen, &c.dim, &c.back} {
		made, ok := newCanvas(screen, c.all.W(), c.all.H())
		if !ok {
			return nil, 0, 0, failed
		}
		*v = made
		defer v.free()
	}
	if ok, _ := call(gdi32.NewProc("BitBlt"), c.seen.dc, 0, 0, uintptr(c.all.R), uintptr(c.all.B), screen, uintptr(c.left), uintptr(c.top), 0x40CC0020); ok == 0 { // see-through windows too
		return nil, 0, 0, failed
	}
	call(gdi32.NewProc("GdiFlush"))
	grab.Dim(c.dim.pix, c.seen.pix)
	for _, t := range topWindows() {
		var r grab.Rect
		if !onTaskbar(t) || long(t, -16)&0x20000000 != 0 { // put away
			continue
		}
		if at, ok := call(dwm.NewProc("DwmGetWindowAttribute"), uintptr(t), 9, ptr(&r), 16); !ok || at != 0 {
			call(user32.NewProc("GetWindowRect"), uintptr(t), ptr(&r))
		}
		c.windows = append(c.windows, grab.Rect{L: r.L - c.left, T: r.T - c.top, R: r.R - c.left, B: r.B - c.top})
	}
	var at struct{ x, y int32 }
	call(user32.NewProc("GetCursorPos"), ptr(&at))
	c.x, c.y = at.x-c.left, at.y-c.top
	c.red, _ = call(gdi32.NewProc("CreateSolidBrush"), 0x003B3BE0)
	c.panel, _ = call(gdi32.NewProc("CreateSolidBrush"), 0x001A1C1F)
	c.bigFont, _ = call(gdi32.NewProc("CreateFontW"), ^uintptr(17), 0, 0, 0, 400, 0, 0, 0, 1, 0, 0, 5, 0, uintptr(unsafe.Pointer(u16("Segoe UI"))))
	defer func() {
		call(gdi32.NewProc("SelectObject"), c.back.dc, c.back.bitmap)
		for _, o := range []uintptr{c.red, c.panel, c.bigFont} {
			call(gdi32.NewProc("DeleteObject"), o)
		}
	}()

	covering = c
	defer func() { covering = nil }()
	var inst windows.Handle
	windows.GetModuleHandleEx(0, nil, &inst)
	cross, _ := call(user32.NewProc("LoadCursorW"), 0, 32515)
	wc := wndClass{proc: coverProc, name: u16(coverClass), instance: uintptr(inst), cursor: cross}
	wc.size = uint32(unsafe.Sizeof(wc))
	call(user32.NewProc("RegisterClassExW"), ptr(&wc)) // the second time it is there already
	before := windows.GetForegroundWindow()
	title := "Choose a part of the screen. Enter takes all of it, Escape leaves"
	wnd, _ := call(user32.NewProc("CreateWindowExW"), 0x8|wsExTool, uintptr(unsafe.Pointer(u16(coverClass))), uintptr(unsafe.Pointer(u16(title))), wsPopup|0x10000000,
		uintptr(c.left), uintptr(c.top), uintptr(c.all.R), uintptr(c.all.B), 0, 0, uintptr(inst), 0)
	if wnd == 0 {
		return nil, 0, 0, failed
	}
	mayTakeFront()
	call(user32.NewProc("SetForegroundWindow"), wnd)
	call(user32.NewProc("SetTimer"), wnd, 1, 60000, 0) // it never stays over the screen by itself
	var m message
	for !c.done {
		if r, _ := call(user32.NewProc("GetMessageW"), ptr(&m), 0, 0, 0); int32(r) <= 0 {
			break
		}
		call(user32.NewProc("TranslateMessage"), ptr(&m))
		call(user32.NewProc("DispatchMessageW"), ptr(&m))
	}
	front := uintptr(windows.GetForegroundWindow()) == wnd
	covering = nil
	call(user32.NewProc("ReleaseCapture"))
	call(user32.NewProc("DestroyWindow"), wnd)
	if front && before != 0 {
		call(user32.NewProc("SetForegroundWindow"), uintptr(before))
	}
	if r := c.chosen.Within(c.all); r.W() > 0 {
		return grab.Cut(c.seen.pix, c.all.W(), r), r.W(), r.H(), nil
	}
	return nil, 0, 0, nil
}

/* ---------- reading words ---------- */

// readWords asks the reader that comes with Windows, which works on this PC and in the languages Windows has.
func readWords(pix []byte, w, h int) (string, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if r, ok := call(combase.NewProc("RoInitialize"), 1); ok && int32(r) >= 0 {
		defer call(combase.NewProc("RoUninitialize"))
	}
	missing := errors.New("This Windows has no reader for words. Its language settings can add one, as Optical character recognition")
	readers := factory("Windows.Media.Ocr.OcrEngine", "{5BFFA85A-3384-3540-9940-699120D428A8}")
	if readers == nil {
		return "", missing
	}
	defer readers.release()
	reader := readers.give(10) // for the languages the person has
	if reader == nil {
		return "", missing
	}
	defer reader.release()
	if most := int(readers.number(6)); most > 0 && (w > most || h > most) {
		return "", errors.New("That part is too large to read at once. Draw around a smaller one")
	}
	if big, bw, bh, ok := grab.Larger(pix, w, h); ok {
		pix, w, h = big, bw, bh
	}
	failed := errors.New("Windows did not read it")
	buffers := factory("Windows.Security.Cryptography.CryptographicBuffer", "{320B7E22-3CB0-4CDF-8663-1D28910065EB}")
	pictures := factory("Windows.Graphics.Imaging.SoftwareBitmap", "{DF0385DB-672F-4A9D-806E-C2442F343E86}")
	defer buffers.release()
	defer pictures.release()
	if buffers == nil || pictures == nil {
		return "", failed
	}
	var buffer, picture *object
	if !buffers.call(9, uintptr(len(pix)), uintptr(unsafe.Pointer(&pix[0])), uintptr(unsafe.Pointer(&buffer))) || buffer == nil {
		return "", failed
	}
	defer buffer.release()
	const blueGreenRed = 87
	if !pictures.call(9, uintptr(unsafe.Pointer(buffer)), blueGreenRed, uintptr(w), uintptr(h), uintptr(unsafe.Pointer(&picture))) || picture == nil {
		return "", failed
	}
	defer picture.release()
	read := wait(reader.give(6, uintptr(unsafe.Pointer(picture))))
	if read == nil {
		return "", failed
	}
	defer read.release()
	lines := read.give(6)
	if lines == nil {
		return "", failed
	}
	defer lines.release()
	var l []string
	for i := range lines.number(7) {
		if line := lines.give(6, uintptr(i)); line != nil {
			l = append(l, line.said(7))
			line.release()
		}
	}
	return grab.Words(slices.Clip(l)), nil
}
