//go:build windows

package clip

import (
	"errors"
	"runtime"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	user32   = windows.NewLazySystemDLL("user32.dll")
	kernel32 = windows.NewLazySystemDLL("kernel32.dll")

	openClipboard  = user32.NewProc("OpenClipboard")
	closeClipboard = user32.NewProc("CloseClipboard")
	getData        = user32.NewProc("GetClipboardData")
	hasFormat      = user32.NewProc("IsClipboardFormatAvailable")
	registerFormat = user32.NewProc("RegisterClipboardFormatW")
	globalLock     = kernel32.NewProc("GlobalLock")
	globalUnlock   = kernel32.NewProc("GlobalUnlock")
	globalSize     = kernel32.NewProc("GlobalSize")
)

const (
	unicodeText = 13
	wmUpdate    = 0x031D
	wmClose     = 0x0010
	wmDestroy   = 0x0002
)

// The marks with which a program says that its copy is not to be remembered. The first two are Microsoft's
// (learn.microsoft.com/windows/win32/dataxchg/clipboard-formats), the third is what older clipboard tools agreed on.
const (
	markExclude = "ExcludeClipboardContentFromMonitorProcessing"
	markHistory = "CanIncludeInClipboardHistory" // a number; 0 means no
	markIgnore  = "Clipboard Viewer Ignore"
)

func format(name string) uintptr {
	p, _ := windows.UTF16PtrFromString(name)
	f, _, _ := registerFormat.Call(uintptr(unsafe.Pointer(p)))
	return f
}

func has(format uintptr) bool {
	r, _, _ := hasFormat.Call(format)
	return r != 0
}

// bytes copies one format out of the open clipboard, up to most bytes.
func bytes(format uintptr, most int) []byte {
	h, _, _ := getData.Call(format)
	if h == 0 {
		return nil
	}
	n, _, _ := globalSize.Call(h)
	p, _, _ := globalLock.Call(h)
	if p == 0 || n == 0 || int(n) > most {
		return nil
	}
	defer globalUnlock.Call(h)
	b := make([]byte, n)
	windows.ReadProcessMemory(windows.CurrentProcess(), p, &b[0], n, nil)
	return b
}

// read gives the text on the clipboard, or false when there is none or it is marked as private.
func read(owner uintptr) (string, bool) {
	runtime.LockOSThread() // the clipboard is opened and closed by one thread
	defer runtime.UnlockOSThread()
	open := false
	for range 10 { // the program that copied may still hold it
		if r, _, _ := openClipboard.Call(owner); r != 0 {
			open = true
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if !open {
		return "", false
	}
	defer closeClipboard.Call()
	if has(format(markExclude)) || has(format(markIgnore)) {
		return "", false
	}
	if f := format(markHistory); has(f) {
		if b := bytes(f, 64); len(b) < 4 || b[0]|b[1]|b[2]|b[3] == 0 {
			return "", false
		}
	}
	if !has(unicodeText) {
		return "", false
	}
	b := bytes(unicodeText, 2*longest+2)
	if len(b) < 2 {
		return "", false
	}
	return windows.UTF16ToString(unsafe.Slice((*uint16)(unsafe.Pointer(&b[0])), len(b)/2)), true
}

type class struct {
	size, style                        uint32
	proc                               uintptr
	classExtra, windowExtra            int32
	instance, icon, cursor, background uintptr
	menu, name                         *uint16
	smallIcon                          uintptr
}

type message struct {
	window  uintptr
	id      uint32
	w, l    uintptr
	time    uint32
	x, y    int32
	private uint32
}

// Listen calls f with every text that is copied, until stop is called. Windows says when something was copied, so nothing
// watches the keyboard or any program. f must be quick.
func Listen(f func(text string)) (stop func(), err error) {
	ready := make(chan uintptr, 1)
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		name, _ := windows.UTF16PtrFromString("DuskgrassCopies")
		proc := windows.NewCallback(func(w uintptr, msg uint32, wp, lp uintptr) uintptr {
			switch msg {
			case wmUpdate:
				if s, ok := read(w); ok {
					f(s)
				}
				return 0
			case wmDestroy:
				user32.NewProc("RemoveClipboardFormatListener").Call(w)
				user32.NewProc("PostQuitMessage").Call(0)
				return 0
			}
			r, _, _ := user32.NewProc("DefWindowProcW").Call(w, uintptr(msg), wp, lp)
			return r
		})
		var inst windows.Handle
		windows.GetModuleHandleEx(0, nil, &inst)
		c := class{proc: proc, instance: uintptr(inst), name: name}
		c.size = uint32(unsafe.Sizeof(c))
		user32.NewProc("RegisterClassExW").Call(uintptr(unsafe.Pointer(&c)))
		defer user32.NewProc("UnregisterClassW").Call(uintptr(unsafe.Pointer(name)), uintptr(inst))
		const onlyMessages = ^uintptr(2) // a window that is never seen
		w, _, _ := user32.NewProc("CreateWindowExW").Call(0, uintptr(unsafe.Pointer(name)), 0, 0, 0, 0, 0, 0, onlyMessages, 0, uintptr(inst), 0)
		if w != 0 {
			if r, _, _ := user32.NewProc("AddClipboardFormatListener").Call(w); r == 0 {
				user32.NewProc("DestroyWindow").Call(w)
				w = 0
			}
		}
		ready <- w
		if w == 0 {
			return
		}
		var m message
		for {
			if r, _, _ := user32.NewProc("GetMessageW").Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0); int32(r) <= 0 {
				return
			}
			user32.NewProc("DispatchMessageW").Call(uintptr(unsafe.Pointer(&m)))
		}
	}()
	w := <-ready
	if w == 0 {
		return nil, errors.New("Windows does not say when something is copied")
	}
	return func() { user32.NewProc("PostMessageW").Call(w, wmClose, 0, 0) }, nil
}

// Put copies a text. A private one is marked, so that nothing else remembers it either.
func Put(text string, private bool) error {
	u, err := windows.UTF16FromString(text)
	if err != nil {
		return errPut
	}
	l := []form{{unicodeText, unsafe.Slice((*byte)(unsafe.Pointer(&u[0])), 2*len(u))}}
	if private {
		l = append([]form{{format(markExclude), make([]byte, 4)}}, l...)
	}
	return put(l)
}

// PutPicture copies a picture, as a PNG for the programs that take one and as dib for the others.
func PutPicture(png, dib []byte) error {
	const deviceIndependent = 8
	return put([]form{{format("PNG"), png}, {deviceIndependent, dib}})
}

var errPut = errors.New("It could not be copied")

// form is what is copied in one of the forms that programs ask for.
type form struct {
	kind uintptr
	b    []byte
}

// put replaces what is on the clipboard.
func put(l []form) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	for i := 0; ; i++ {
		if r, _, _ := openClipboard.Call(0); r != 0 {
			break
		}
		if i == 10 {
			return errPut
		}
		time.Sleep(20 * time.Millisecond)
	}
	defer closeClipboard.Call()
	user32.NewProc("EmptyClipboard").Call()
	for _, f := range l {
		const movable = 2
		h, _, _ := kernel32.NewProc("GlobalAlloc").Call(movable, uintptr(len(f.b)))
		if h == 0 {
			return errPut
		}
		p, _, _ := globalLock.Call(h)
		if p == 0 {
			kernel32.NewProc("GlobalFree").Call(h)
			return errPut
		}
		windows.WriteProcessMemory(windows.CurrentProcess(), p, &f.b[0], uintptr(len(f.b)), nil)
		globalUnlock.Call(h)
		if r, _, _ := user32.NewProc("SetClipboardData").Call(f.kind, h); r == 0 { // Windows owns it only after it was taken
			kernel32.NewProc("GlobalFree").Call(h)
			return errPut
		}
	}
	return nil
}

// Count goes up each time something is copied, so that a look costs nothing while nothing changes.
func Count() uint32 {
	n, _, _ := user32.NewProc("GetClipboardSequenceNumber").Call()
	return uint32(n)
}

// Read gives the text copied now, unless it is marked as private.
func Read() (string, bool) { return read(0) }
