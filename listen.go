//go:build windows

package main

import (
	"math"
	"math/cmplx"
	"runtime"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

/* What the grass moves to: how strong each pitch is in whatever the PC plays, sixteen times a second. It hears the
   speakers' own signal, never the microphone, keeps none of it, and only listens while the page can be seen. */

const (
	pitches   = 128
	stretch   = 1024 // samples in one reading
	heardWait = 62 * time.Millisecond
)

func (h *hub) listen() {
	runtime.LockOSThread()
	windows.CoInitializeEx(0, windows.COINIT_MULTITHREADED)
	for {
		if h.seen() {
			h.hear()
		}
		time.Sleep(2 * time.Second)
	}
}

func (h *hub) seen() bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.open
}

// hear returns when the page is hidden, when the output changes, and after half a minute, to follow the output in use.
func (h *hub) hear() {
	maker, _ := windows.GUIDFromString("{BCDE0395-E52F-467C-8E3D-C4579291692E}")
	list, _ := windows.GUIDFromString("{A95664D2-9614-4F35-A746-DE8DB63617E6}")
	stream, _ := windows.GUIDFromString("{1CB9AD4C-DBFA-4C32-B178-C2F568A703B2}")
	reader, _ := windows.GUIDFromString("{C8ADBD64-E71E-48A0-A4DE-185C395CD317}")
	var all, device, client, read *object
	r, ok := call(windows.NewLazySystemDLL("ole32.dll").NewProc("CoCreateInstance"), uintptr(unsafe.Pointer(&maker)), 0, 23, uintptr(unsafe.Pointer(&list)), uintptr(unsafe.Pointer(&all)))
	if !ok || int32(r) < 0 || all == nil {
		return
	}
	defer all.call(2)
	if !all.call(4, 0, 1, uintptr(unsafe.Pointer(&device))) || device == nil {
		return
	}
	defer device.call(2)
	if !device.call(3, uintptr(unsafe.Pointer(&stream)), 23, 0, uintptr(unsafe.Pointer(&client))) || client == nil {
		return
	}
	defer client.call(2)
	var f *struct {
		tag, channels uint16
		rate, bytes   uint32
		block, bits   uint16
	}
	if !client.call(8, uintptr(unsafe.Pointer(&f))) || f == nil {
		return
	}
	defer windows.CoTaskMemFree(unsafe.Pointer(f))
	const loopback, second = 0x00020000, 10_000_000
	channels := int(f.channels)
	if f.bits != 32 || channels == 0 || !client.call(3, 0, loopback, second/5, 0, uintptr(unsafe.Pointer(f)), 0) {
		return
	}
	if !client.call(14, uintptr(unsafe.Pointer(&reader)), uintptr(unsafe.Pointer(&read))) || read == nil {
		return
	}
	defer read.call(2)
	if !client.call(10) {
		return
	}
	defer client.call(11)

	var ring [stretch]float64
	at, fresh := 0, false
	for end := time.Now().Add(30 * time.Second); time.Now().Before(end) && h.seen(); time.Sleep(heardWait) {
		for {
			var n uint32
			if !read.call(5, uintptr(unsafe.Pointer(&n))) {
				return
			}
			if n == 0 {
				break
			}
			var from *float32
			var frames, flags uint32
			if !read.call(3, uintptr(unsafe.Pointer(&from)), uintptr(unsafe.Pointer(&frames)), uintptr(unsafe.Pointer(&flags)), 0, 0) {
				return
			}
			if silent := flags&2 != 0; from != nil && !silent {
				for s := unsafe.Slice(from, int(frames)*channels); len(s) >= channels; s = s[channels:] {
					sum := 0.0
					for _, v := range s[:channels] {
						sum += float64(v)
					}
					ring[at%stretch] = sum / float64(channels)
					at++
				}
				fresh = true
			}
			read.call(4, uintptr(frames))
		}
		if fresh {
			h.send("heard", spectrum(&ring, at))
			fresh = false
		}
	}
}

// spectrum gives the strength of the lowest pitches in thousandths, oldest sample first.
func spectrum(ring *[stretch]float64, at int) []int {
	x := make([]complex128, stretch)
	for i := range x {
		w := .5 - .5*math.Cos(2*math.Pi*float64(i)/stretch)
		x[i] = complex(ring[(at+i)%stretch]*w, 0)
	}
	fourier(x)
	out := make([]int, pitches)
	for i := range out {
		out[i] = int(math.Round(cmplx.Abs(x[i]) * 4 / stretch * 1000))
	}
	return out
}

func fourier(x []complex128) {
	n := len(x)
	for i, j := 1, 0; i < n; i++ {
		bit := n >> 1
		for ; j&bit != 0; bit >>= 1 {
			j ^= bit
		}
		if j ^= bit; i < j {
			x[i], x[j] = x[j], x[i]
		}
	}
	for size := 2; size <= n; size *= 2 {
		turn := cmplx.Rect(1, -2*math.Pi/float64(size))
		for i := 0; i < n; i += size {
			w := complex(1, 0)
			for k := i; k < i+size/2; k++ {
				a, b := x[k], x[k+size/2]*w
				x[k], x[k+size/2] = a+b, a-b
				w *= turn
			}
		}
	}
}
