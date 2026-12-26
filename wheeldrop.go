//go:build windows

package main

import (
	"encoding/json"
	"path/filepath"
	"time"
	"unsafe"

	"field/dropfiles"
	"field/wheel"

	"golang.org/x/sys/windows"
)

/* Files dragged onto the wheel. While something is being held, a window of our own that can hardly be seen lies over the
   wheel and takes the drop: the web view's own windows belong to another process, which nothing of ours can take a drop
   from. Windows asks it again and again while the files rest there, so no hook and no watching of the mouse is needed. */

const dropClass = "FieldWheelDrop"

// dropAnswer is what the program dragging is told: a copy, or a link when it offers no copy. Never a move, or it would
// delete its own file.
func dropAnswer(allowed uint32) uint32 {
	if allowed&1 != 0 {
		return 1
	}
	return allowed & 4
}

var dropping struct {
	wnd   windows.HWND
	open  bool
	drag  *wheel.Drag // set while files are over it
	upAt  time.Time   // when the button was seen let go
	files []string
}

// The object Windows calls: a table of the seven things an IDropTarget does. It stays where it is for good.
var dropTarget struct{ methods *[7]uintptr }
var dropMethods [7]uintptr

func dropSetup() {
	// IUnknown and IDropTarget are all it answers to
	unknown, _ := windows.GUIDFromString("{00000000-0000-0000-C000-000000000046}")
	target, _ := windows.GUIDFromString("{00000122-0000-0000-C000-000000000046}")
	dropMethods = [7]uintptr{
		windows.NewCallback(func(this uintptr, iid *windows.GUID, out *uintptr) uintptr {
			if *iid != unknown && *iid != target {
				*out = 0
				return 0x80004002 // E_NOINTERFACE
			}
			*out = this
			return 0
		}),
		windows.NewCallback(func(uintptr) uintptr { return 1 }),
		windows.NewCallback(func(uintptr) uintptr { return 1 }),
		windows.NewCallback(func(_ uintptr, data *object, _, at uintptr, effect *uint32) uintptr {
			dropEnter(filesIn(data))
			dropOver(at, effect)
			return 0
		}),
		windows.NewCallback(func(_, _, at uintptr, effect *uint32) uintptr {
			dropOver(at, effect)
			return 0
		}),
		windows.NewCallback(func(uintptr) uintptr {
			if dropping.drag != nil {
				dropping.drag.At = -2
				wheelEval("light(-1)")
			}
			return 0
		}),
		windows.NewCallback(func(_ uintptr, _ *object, _, at uintptr, effect *uint32) uintptr {
			dropDone(at, effect)
			return 0
		}),
	}
	dropTarget.methods = &dropMethods
}

// filesIn reads the list of files that a drag carries, as File Explorer gives it. Anything else gives nothing.
func filesIn(data *object) []string {
	format := struct {
		cf     uint16
		device uintptr
		aspect uint32
		index  int32
		medium uint32
	}{cf: 15, aspect: 1, index: -1, medium: 1} // CF_HDROP, its content, in global memory
	var got struct {
		medium        uint32
		memory, owner uintptr
	}
	if data == nil || !data.call(3, uintptr(unsafe.Pointer(&format)), uintptr(unsafe.Pointer(&got))) || got.memory == 0 {
		return nil
	}
	defer windows.NewLazySystemDLL("ole32.dll").NewProc("ReleaseStgMedium").Call(uintptr(unsafe.Pointer(&got)))
	kernel := windows.NewLazySystemDLL("kernel32.dll")
	size, _ := call(kernel.NewProc("GlobalSize"), got.memory)
	at, _ := call(kernel.NewProc("GlobalLock"), got.memory)
	if at == 0 || size == 0 || size > 4<<20 {
		return nil
	}
	defer call(kernel.NewProc("GlobalUnlock"), got.memory)
	b := make([]byte, size)
	if windows.ReadProcessMemory(windows.CurrentProcess(), at, &b[0], size, nil) != nil {
		return nil
	}
	return dropfiles.Paths(b)
}

// openDrop lays the window over the wheel, at the same place and in the same shape.
func openDrop(left, top, size int32) {
	if dropping.wnd == 0 && !makeDrop() {
		return
	}
	w := uintptr(dropping.wnd)
	round, _ := call(windows.NewLazySystemDLL("gdi32.dll").NewProc("CreateEllipticRgn"), 0, 0, uintptr(size+1), uintptr(size+1))
	call(user32.NewProc("SetWindowRgn"), w, round, 0)
	call(user32.NewProc("SetWindowPos"), w, ^uintptr(0), uintptr(left), uintptr(top), uintptr(size), uintptr(size), withoutFocus|0x0040)
	dropping.open, dropping.drag, dropping.files, dropping.upAt = true, nil, nil, time.Time{}
}

func makeDrop() bool {
	call(windows.NewLazySystemDLL("ole32.dll").NewProc("OleInitialize"), 0)
	if dropTarget.methods == nil {
		dropSetup()
	}
	proc := windows.NewCallback(func(w windows.HWND, msg uint32, wp, lp uintptr) uintptr {
		if msg == 0x0021 { // a click takes the focus from no program
			return 3
		}
		r, _ := call(user32.NewProc("DefWindowProcW"), uintptr(w), uintptr(msg), wp, lp)
		return r
	})
	c := wndClass{proc: proc, instance: uintptr(wheelUI.inst), name: u16(dropClass)}
	c.size = uint32(unsafe.Sizeof(c))
	call(user32.NewProc("RegisterClassExW"), uintptr(unsafe.Pointer(&c)))
	const topmost, layered, noActivate = 8, 0x80000, 0x08000000
	w, _ := call(user32.NewProc("CreateWindowExW"), topmost|layered|noActivate|wsExTool, uintptr(unsafe.Pointer(u16(dropClass))), uintptr(unsafe.Pointer(u16("Duskgrass wheel drop"))), wsPopup, 0, 0, 1, 1, 0, 0, uintptr(wheelUI.inst), 0)
	if w == 0 {
		return false
	}
	call(user32.NewProc("SetLayeredWindowAttributes"), w, 0, 1, 2) // 1 of 255: not seen, and still hit
	if r, ok := call(windows.NewLazySystemDLL("ole32.dll").NewProc("RegisterDragDrop"), w, uintptr(unsafe.Pointer(&dropTarget))); !ok || int32(r) < 0 {
		call(user32.NewProc("DestroyWindow"), w)
		return false
	}
	dropping.wnd = windows.HWND(w)
	return true
}

func closeDrop() {
	if dropping.open {
		call(user32.NewProc("ShowWindow"), uintptr(dropping.wnd), 0)
		dropping.open, dropping.drag, dropping.files = false, nil, nil
	}
}

// dropEnter draws what can be done with the files that have come over the wheel.
func dropEnter(files []string) {
	dropping.drag = nil
	if len(files) == 0 || wheelUI.h.hidden() {
		return
	}
	model := wheel.Dragged(wheelNow(wheelUI.target, files))
	dropping.drag, dropping.files = wheel.NewDrag(model), files
	wheelUI.mu.Lock()
	wheelUI.model, wheelUI.files = model, files
	wheelUI.mu.Unlock()
	wheelShow(model)
}

// dropPoint turns a point on the screen, as OLE gives it in one number, into one on the wheel as it is drawn.
func dropPoint(at uintptr) (x, y float64) {
	p := struct{ x, y int32 }{int32(uint32(at)), int32(uint32(uint64(at) >> 32))}
	call(user32.NewProc("ScreenToClient"), uintptr(dropping.wnd), uintptr(unsafe.Pointer(&p)))
	scale := wheel.Width / float64(wheelUI.size)
	return float64(p.x) * scale, float64(p.y) * scale
}

func dropOver(at uintptr, effect *uint32) {
	allowed := *effect
	*effect = 0
	if dropping.drag == nil {
		return
	}
	x, y := dropPoint(at)
	if dropping.drag.Over(x, y, time.Now()) {
		path, _ := json.Marshal(append([]int{}, dropping.drag.Path...))
		under, _ := json.Marshal(dropping.drag.At)
		wheelEval("drag(" + string(path) + "," + string(under) + ")")
	}
	if _, ok := dropping.drag.Choice(); ok {
		*effect = dropAnswer(allowed)
	}
}

func dropDone(at uintptr, effect *uint32) {
	dropOver(at, effect)
	if dropping.drag == nil {
		closeWheel()
		return
	}
	run, ok := dropping.drag.Choice()
	if !ok || *effect == 0 {
		*effect = 0
		closeWheel()
		return
	}
	h, target, files := wheelUI.h, wheelUI.target, dropping.files
	closeWheel()
	go noted("wheel", func() { // the program dragging waits until this returns
		if err := h.wheelRun(run, target, files); err != nil {
			h.send("flash", filepath.Base(files[0])+": "+err.Error())
		}
	})
}

// dropTick is asked while the wheel is up, and says whether something is still held: then nothing else closes it. Once
// the button has been up for a moment with no drop, the wheel is an ordinary one again, or closes if the pointer left.
func dropTick(held, outside bool) bool {
	if !dropping.open {
		return false
	}
	if held {
		dropping.upAt = time.Time{}
		return true
	}
	if dropping.upAt.IsZero() {
		dropping.upAt = time.Now()
	}
	if time.Since(dropping.upAt) < 300*time.Millisecond { // the drop itself may still be on its way
		return true
	}
	dragged := dropping.drag != nil
	closeDrop()
	if outside {
		closeWheel()
		return true
	}
	wheelUI.clicking = false
	if dragged {
		wheelShow(wheel.Build(wheelNow(wheelUI.target, nil)))
	}
	return false
}
