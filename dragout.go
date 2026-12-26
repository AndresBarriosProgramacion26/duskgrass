//go:build windows

package main

import (
	"errors"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

/*
Dragging chosen files out of Duskgrass into another program. The page says which ones as the drag begins, and the window's own
thread, which holds the mouse, hands Windows the same data object File Explorer would. Only copies and links are offered, so
a drop can never take a file away from where it is.
*/
const wmDrag = 0x800C

var dragging struct {
	sync.Mutex
	paths []string
	done  chan struct{}
}

func dragOut(paths []string) error {
	dragging.Lock()
	if dragging.done != nil {
		dragging.Unlock()
		return errors.New("Something is being dragged already")
	}
	done := make(chan struct{})
	dragging.paths, dragging.done = paths, done
	dragging.Unlock()
	if field.Load() == 0 {
		drag(0)
		return errGone
	}
	ask(wmDrag)
	<-done
	return nil
}

// drag runs on the window's thread and returns when the files are dropped or the drag is given up.
func drag(w windows.HWND) {
	dragging.Lock()
	paths, done := dragging.paths, dragging.done
	dragging.Unlock()
	if done == nil {
		return
	}
	defer func() {
		dragging.Lock()
		dragging.paths, dragging.done = nil, nil
		dragging.Unlock()
		close(done)
	}()
	if w == 0 || !down(1) && !down(2) { // the button was let go before we got here, so there is nothing to drag
		return
	}
	call(windows.NewLazySystemDLL("ole32.dll").NewProc("OleInitialize"), 0)
	shell := windows.NewLazySystemDLL("shell32.dll")
	var ids []uintptr
	defer func() {
		for _, id := range ids {
			call(windows.NewLazySystemDLL("ole32.dll").NewProc("CoTaskMemFree"), id)
		}
	}()
	for _, p := range paths {
		var id uintptr
		if r, ok := call(shell.NewProc("SHParseDisplayName"), uintptr(unsafe.Pointer(u16(p))), 0, uintptr(unsafe.Pointer(&id)), 0, 0); ok && int32(r) >= 0 && id != 0 {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return
	}
	iid, _ := windows.GUIDFromString("{0000010E-0000-0000-C000-000000000046}") // IDataObject
	var data *object
	r, ok := call(shell.NewProc("SHCreateDataObject"), 0, uintptr(len(ids)), uintptr(unsafe.Pointer(&ids[0])), 0, uintptr(unsafe.Pointer(&iid)), uintptr(unsafe.Pointer(&data)))
	if !ok || int32(r) < 0 || data == nil {
		return
	}
	defer data.call(2)
	var went uint32
	const copying, linking = 1, 4
	call(shell.NewProc("SHDoDragDrop"), uintptr(w), uintptr(unsafe.Pointer(data)), 0, copying|linking, uintptr(unsafe.Pointer(&went)))
}
