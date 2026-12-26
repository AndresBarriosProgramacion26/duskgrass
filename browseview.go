//go:build windows

package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

/* How the DevTools protocol is spoken to a WebView2 page, without opening a port: browse.Conn. */

const wmCall = 0x8000 + 40 // WM_APP: run what is waiting on the window's own thread

// webConn is browse.Conn over WebView2. The web view may only be spoken to from its own thread, and answers there.
type webConn struct {
	wnd  uintptr
	view unsafe.Pointer // ICoreWebView2, set on the window's thread once the first page is there
	todo chan func()
}

type devtoolsReply struct {
	json string
	err  error
}

type devtoolsHandler struct {
	vtbl *[4]uintptr // QueryInterface, AddRef, Release, Invoke
	done chan devtoolsReply
}

var (
	handlers sync.Map // *devtoolsHandler, kept while the web view holds it
	vtable   = sync.OnceValue(func() *[4]uintptr {
		one := func(uintptr) uintptr { return 1 }
		return &[4]uintptr{
			windows.NewCallback(func(this uintptr, _ uintptr, out *uintptr) uintptr { *out = this; return 0 }),
			windows.NewCallback(one),
			windows.NewCallback(one),
			windows.NewCallback(func(this *devtoolsHandler, code uintptr, result *uint16) uintptr {
				r := devtoolsReply{json: windows.UTF16PtrToString(result)}
				if int32(code) < 0 {
					r.err = fmt.Errorf("The web view refused: %#x %s", uint32(code), r.json)
				}
				this.done <- r
				handlers.Delete(this)
				return 0
			}),
		}
	})
)

func (c *webConn) Call(ctx context.Context, method string, params any) (json.RawMessage, error) {
	p, err := json.Marshal(params)
	if err != nil {
		return nil, err
	}
	h := &devtoolsHandler{vtbl: vtable(), done: make(chan devtoolsReply, 1)}
	m, a := u16(method), u16(string(p))
	do := func() {
		if c.view == nil {
			h.done <- devtoolsReply{err: errors.New("No page is open yet")}
			return
		}
		handlers.Store(h, true)
		slot := *(*[64]uintptr)(*(*unsafe.Pointer)(c.view)) // CallDevToolsProtocolMethod is the 37th of ICoreWebView2
		r, _, _ := syscall.SyscallN(slot[36], uintptr(c.view), uintptr(unsafe.Pointer(m)), uintptr(unsafe.Pointer(a)), uintptr(unsafe.Pointer(h)))
		if int32(r) < 0 {
			handlers.Delete(h)
			h.done <- devtoolsReply{err: fmt.Errorf("The web view refused: %#x", uint32(r))}
		}
	}
	select {
	case c.todo <- do:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	call(user32.NewProc("PostMessageW"), c.wnd, wmCall, 0, 0)
	select {
	case r := <-h.done:
		return json.RawMessage(r.json), r.err
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}
