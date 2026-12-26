package main

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// source is the dragging side as any program has it: it goes on while the left button is down.
func source() *object {
	methods := &[5]uintptr{
		windows.NewCallback(func(this uintptr, _ *windows.GUID, out *uintptr) uintptr { *out = this; return 0 }),
		windows.NewCallback(func(uintptr) uintptr { return 1 }),
		windows.NewCallback(func(uintptr) uintptr { return 1 }),
		windows.NewCallback(func(_, escaped, keys uintptr) uintptr {
			if uint32(keys)&1 == 0 {
				return 0x40100 // drop
			}
			return 0
		}),
		windows.NewCallback(func(_, _ uintptr) uintptr { return 0x40102 }), // the usual pointers
	}
	o := &struct{ m *[5]uintptr }{methods}
	return (*object)(unsafe.Pointer(o))
}

func pump() {
	var m message
	for end := time.Now().Add(200 * time.Millisecond); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		for {
			if r, _ := call(user32.NewProc("PeekMessageW"), uintptr(unsafe.Pointer(&m)), 0, 0, 0, 1); r == 0 {
				break
			}
			call(user32.NewProc("DispatchMessageW"), uintptr(unsafe.Pointer(&m)))
		}
	}
}

// dragged hands back the data object File Explorer would hand a drag of these files.
func dragged(t *testing.T, paths ...string) *object {
	shell := windows.NewLazySystemDLL("shell32.dll")
	named := func(p string) (id uintptr) {
		call(shell.NewProc("SHParseDisplayName"), uintptr(unsafe.Pointer(u16(p))), 0, uintptr(unsafe.Pointer(&id)), 0, 0)
		if id == 0 {
			t.Fatal("Windows does not know", p)
		}
		return id
	}
	// the folder's own object for these files, which is what Explorer drags
	shellFolder, _ := windows.GUIDFromString("{000214E6-0000-0000-C000-000000000046}")
	iid, _ := windows.GUIDFromString("{0000010E-0000-0000-C000-000000000046}")
	var folder, data *object
	var ids []uintptr
	for _, p := range paths {
		var last uintptr
		if r, _ := call(shell.NewProc("SHBindToParent"), named(p), uintptr(unsafe.Pointer(&shellFolder)), uintptr(unsafe.Pointer(&folder)), uintptr(unsafe.Pointer(&last))); int32(r) < 0 {
			t.Fatalf("no folder: %#x", uint32(r))
		}
		ids = append(ids, last)
	}
	if !folder.call(10, 0, uintptr(len(ids)), uintptr(unsafe.Pointer(&ids[0])), uintptr(unsafe.Pointer(&iid)), 0, uintptr(unsafe.Pointer(&data))) || data == nil {
		t.Fatal("no data object")
	}
	return data
}

func picture(t *testing.T, name string) string {
	p := filepath.Join(t.TempDir(), name)
	f, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	png.Encode(f, image.NewGray(image.Rect(0, 0, 8, 8)))
	f.Close()
	return p
}

// TestAFileDraggedOntoTheWheel makes a real drag with the mouse and drops it on the top place, which makes a PDF of a
// picture. It moves the pointer, so it runs only when asked: DUSKGRASS_DRAG=1.
func TestAFileDraggedOntoTheWheel(t *testing.T) {
	if os.Getenv("DUSKGRASS_DRAG") == "" {
		t.Skip("moves the pointer: set DUSKGRASS_DRAG=1")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	h := &hub{subs: map[*sub]bool{}, last: map[string][]byte{}}
	wheelUI.h, wheelUI.size, jobs.send = h, wheelSize, h.send
	if !makeDrop() {
		t.Fatal("no window would take a drop")
	}
	openDrop(100, 100, wheelSize)
	file := picture(t, "a.png")
	if got := filesIn(dragged(t, file)); !slices.Equal(got, []string{file}) {
		t.Fatal("the drag carries", got)
	}

	move := func(x, y int) { call(user32.NewProc("SetCursorPos"), uintptr(x), uintptr(y)) }
	button := func(flags uint32) {
		var in struct {
			kind, _     uint32
			x, y        int32
			data, flags uint32
			time, _     uint32
			extra       uintptr
		}
		in.flags = flags
		call(user32.NewProc("SendInput"), 1, uintptr(unsafe.Pointer(&in)), unsafe.Sizeof(in))
	}
	move(320, 170) // the top place
	button(2)      // left down
	go func() {
		for i := range 10 {
			time.Sleep(50 * time.Millisecond)
			move(320+i%2, 170)
		}
		button(4) // left up
	}()
	pump() // until this thread has seen the button go down
	data := dragged(t, file)
	var went uint32
	r, _ := call(windows.NewLazySystemDLL("ole32.dll").NewProc("DoDragDrop"), uintptr(unsafe.Pointer(data)), uintptr(unsafe.Pointer(source())), 1|4, uintptr(unsafe.Pointer(&went)))
	if went != 1 {
		t.Fatalf("the drop came back as %d, not a copy (%#x)", went, uint32(r))
	}
	pdf := file[:len(file)-3] + "pdf"
	for end := time.Now().Add(10 * time.Second); !exists(pdf); time.Sleep(50 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("no PDF was made")
		}
	}
	if !exists(file) {
		t.Fatal("the dragged file is gone")
	}
}
