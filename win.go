//go:build windows

package main

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	kernel32 = windows.NewLazySystemDLL("kernel32.dll")
	user32   = windows.NewLazySystemDLL("user32.dll")
	wscDLL   = windows.NewLazySystemDLL("wscapi.dll")
	dwm      = windows.NewLazySystemDLL("dwmapi.dll")
	nvmlDLL  = windows.NewLazySystemDLL("nvml.dll")
)

// call runs a DLL function, or reports ok=false when this Windows does not have it.
//
//go:uintptrescapes
func call(p *windows.LazyProc, a ...uintptr) (r uintptr, ok bool) {
	if p.Find() != nil {
		return 0, false
	}
	r, _, _ = p.Call(a...)
	return r, true
}

var kept struct {
	never bool
	v     any
}

// ptr is the address of v for Windows. The assignment that never runs makes Go keep v in one place:
// on the stack it could move while Windows still writes to the old address.
func ptr[T any](v *T) uintptr {
	if kept.never {
		kept.v = v
	}
	return uintptr(unsafe.Pointer(v))
}

func u16(s string) *uint16 {
	p, err := windows.UTF16PtrFromString(s)
	if err != nil {
		p, _ = windows.UTF16PtrFromString("")
	}
	return p
}

// at reads a value out of a Windows buffer, returning zero past the end.
func at[T any](b []byte, off int) (v T) {
	if off < 0 || off+int(unsafe.Sizeof(v)) > len(b) {
		return v
	}
	return *(*T)(unsafe.Pointer(&b[off]))
}
