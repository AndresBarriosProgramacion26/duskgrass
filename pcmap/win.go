//go:build windows

package pcmap

import (
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	kernel32 = windows.NewLazySystemDLL("kernel32.dll")
	user32   = windows.NewLazySystemDLL("user32.dll")
	pdhDLL   = windows.NewLazySystemDLL("pdh.dll")
	iphlp    = windows.NewLazySystemDLL("iphlpapi.dll")
	powrprof = windows.NewLazySystemDLL("powrprof.dll")
	nvmlDLL  = windows.NewLazySystemDLL("nvml.dll")
	ole32    = windows.NewLazySystemDLL("ole32.dll")
	setupapi = windows.NewLazySystemDLL("setupapi.dll")
)

// call runs a DLL function, or reports ok=false when this Windows does not have it.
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

func ansi(b []byte) string {
	for i, c := range b {
		if c == 0 {
			b = b[:i]
			break
		}
	}
	r := make([]rune, len(b))
	for i, c := range b {
		r[i] = rune(c)
	}
	return string(r)
}

// comObj is a bare COM pointer; method i is slot i of its vtable.
type comObj uintptr

func (o comObj) call(i int, a ...uintptr) uintptr {
	vt := *(*uintptr)(unsafe.Pointer(o))
	fn := *(*uintptr)(unsafe.Pointer(vt + uintptr(i)*8))
	r, _, _ := syscall.SyscallN(fn, append([]uintptr{uintptr(o)}, a...)...)
	return r
}
func (o comObj) release() {
	if o != 0 {
		o.call(2)
	}
}
func (o comObj) query(iid *windows.GUID) (n comObj) {
	if o.call(0, ptr(iid), ptr(&n)) != 0 {
		return 0
	}
	return n
}

func guid(s string) windows.GUID { g, _ := windows.GUIDFromString(s); return g }
