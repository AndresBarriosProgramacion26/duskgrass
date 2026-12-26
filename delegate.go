//go:build windows

package main

import (
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

/* Functions of Duskgrass that Windows calls when something happens, for the parts of Windows that work that way. */

type delegate struct {
	methods *[4]uintptr
	kind    windows.GUID
	refs    int32
	f       func(from, what *object)
}

var delegates struct {
	sync.Mutex
	once    sync.Once
	methods [4]uintptr
	live    map[*delegate]bool // Windows holds these; without this Go would throw them away
}

var anyThread, anything = guid("{94EA2B94-E9CC-49E0-C0FF-EE64CA8F5B90}"), guid("{00000000-0000-0000-C000-000000000046}")

// whenTold makes f a function that Windows can call. kind is its number in Windows. Whoever made it lets go of it with letGo.
func whenTold(kind string, f func(from, what *object)) *delegate {
	delegates.once.Do(func() {
		delegates.live = map[*delegate]bool{}
		delegates.methods = [4]uintptr{
			syscall.NewCallback(func(d *delegate, kind *windows.GUID, out **delegate) uintptr {
				if out == nil {
					return 0x80004003
				}
				if *kind != d.kind && *kind != *anyThread && *kind != *anything {
					*out = nil
					return 0x80004002 // it isn't that
				}
				d.count(1)
				*out = d
				return 0
			}),
			syscall.NewCallback(func(d *delegate) uintptr { return d.count(1) }),
			syscall.NewCallback(func(d *delegate) uintptr { return d.count(-1) }),
			syscall.NewCallback(func(d *delegate, from, what *object) uintptr { d.f(from, what); return 0 }),
		}
	})
	d := &delegate{methods: &delegates.methods, kind: *guid(kind), f: f}
	d.count(1)
	return d
}

func (d *delegate) count(by int32) uintptr {
	delegates.Lock()
	defer delegates.Unlock()
	if d.refs += by; d.refs > 0 {
		delegates.live[d] = true
	} else {
		delete(delegates.live, d)
	}
	return uintptr(d.refs)
}

func (d *delegate) letGo() { d.count(-1) }

// factory gives the part of Windows with that name.
func factory(name, kind string) *object {
	h := winText(name)
	defer freeText(h)
	var o *object
	r, ok := call(combase.NewProc("RoGetActivationFactory"), h, ptr(guid(kind)), uintptr(unsafe.Pointer(&o)))
	if !ok || int32(r) < 0 {
		return nil
	}
	return o
}

// as gives the same thing with other methods.
func (o *object) as(kind string) *object {
	if o == nil {
		return nil
	}
	return o.give(0, ptr(guid(kind)))
}

func (o *object) release() {
	if o != nil {
		o.call(2)
	}
}

func (o *object) number(n int) (v int32) {
	o.call(n, uintptr(unsafe.Pointer(&v)))
	return v
}
