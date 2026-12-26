package procs

import (
	"runtime"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Snapshot reads Windows' own list of processes. It keeps its buffer for the next reading; the zero value is ready.
// Nothing in a process is opened for it.
type Snapshot struct{ buf []byte }

// Read gives every process, without its path, windows or graphics use.
func (s *Snapshot) Read() (l []Proc) {
	if s.buf == nil {
		s.buf = make([]byte, 1<<20)
	}
	for {
		var n uint32
		if windows.NtQuerySystemInformation(windows.SystemProcessInformation, unsafe.Pointer(&s.buf[0]), uint32(len(s.buf)), &n) == nil {
			break
		}
		if len(s.buf) > 1<<26 {
			return nil
		}
		s.buf = make([]byte, max(len(s.buf)*2, int(n)+1<<16))
	}
	for off := 0; off < len(s.buf); {
		e := s.buf[off:]
		p := Proc{Threads: at[uint32](e, 4), Mem: at[uint64](e, 8), Start: at[int64](e, 32), CPU: at[int64](e, 40) + at[int64](e, 48), PID: uint32(at[uint64](e, 80)), Parent: uint32(at[uint64](e, 88)), Session: at[uint32](e, 100), Moved: at[uint64](e, 232) + at[uint64](e, 240)}
		if n, name := at[uint16](e, 56), at[*uint16](e, 64); name != nil && n > 0 {
			p.Name = windows.UTF16ToString(unsafe.Slice(name, n/2))
		}
		if p.Mem == 0 {
			p.Mem = at[uint64](e, 144)
		}
		if p.PID != 0 { // 0 is the processor resting
			l = append(l, p)
		}
		next := at[uint32](e, 0)
		if next == 0 {
			break
		}
		off += int(next)
	}
	runtime.KeepAlive(s.buf)
	return l
}

// at reads a value out of a Windows buffer, returning zero past the end.
func at[T any](b []byte, off int) (v T) {
	if off < 0 || off+int(unsafe.Sizeof(v)) > len(b) {
		return v
	}
	return *(*T)(unsafe.Pointer(&b[off]))
}
