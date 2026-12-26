//go:build windows

package main

import (
	"bytes"
	"image"
	"image/png"
	"net/http"
	"runtime"
	"slices"
	"strings"
	"sync"
	"unsafe"

	"field/icons"

	"golang.org/x/sys/windows"
)

/* A program's mark, see package icons. It is made when the page first asks and kept only in memory, so a newly
   installed program needs no step of its own and removing the OS leaves nothing behind. Windows' own icons are not changed. */

var marks struct {
	sync.Mutex
	by map[string]mark
}

type mark struct {
	kind string
	data []byte
}

// knownMark is the icon-table name for a common program that the table knows by another name.
var knownMark = map[string]string{
	"Mozilla Firefox":     "Firefox",
	"Mozilla Thunderbird": "Thunderbird",
}

// markOf finds the mark of a program by the name the bar or the lists show for it.
func markOf(name string) (mark, bool) {
	marks.Lock()
	defer marks.Unlock()
	if m, ok := marks.by[name]; ok {
		return m, true
	}
	var m mark
	svg, ok := icons.Glyph(name)
	if !ok {
		if a, has := knownMark[name]; has {
			svg, ok = icons.Glyph(a)
		}
	}
	if ok {
		m = mark{"image/svg+xml", svg}
	} else if own := ownIcon(whereIs(name)); own != nil {
		icons.OneInk(own)
		var out bytes.Buffer
		if png.Encode(&out, own) != nil {
			return mark{}, false
		}
		m = mark{"image/png", out.Bytes()}
	} else {
		return mark{}, false
	}
	if marks.by == nil || len(marks.by) >= 500 {
		marks.by = map[string]mark{}
	}
	marks.by[name] = m
	return m, true
}

// whereIs is what Windows' shell knows the program by: its entry in the list of apps, or the file of an open window.
func whereIs(name string) string {
	l := installedApps()
	if i := slices.IndexFunc(l, func(a installed) bool { return strings.EqualFold(a.name, name) }); i >= 0 {
		return `shell:AppsFolder\` + l[i].id
	}
	shown.Lock()
	defer shown.Unlock()
	if i := slices.IndexFunc(shown.list, func(w Win) bool { return w.App == name }); i >= 0 {
		return exeOf(shown.list[i].wnd)
	}
	return ""
}

// ownIcon asks the shell for the program's icon at 64 points, on a thread set up the way the shell wants.
func ownIcon(of string) (m *image.NRGBA) {
	if of == "" {
		return nil
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		if windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED) == nil {
			defer windows.CoUninitialize()
		}
		iid, _ := windows.GUIDFromString("{BCC18B79-BA16-442F-80C4-8A59C30C463B}") // IShellItemImageFactory
		var item *object
		r, ok := call(windows.NewLazySystemDLL("shell32.dll").NewProc("SHCreateItemFromParsingName"), uintptr(unsafe.Pointer(u16(of))), 0, uintptr(unsafe.Pointer(&iid)), uintptr(unsafe.Pointer(&item)))
		if !ok || int32(r) < 0 || item == nil {
			return
		}
		defer item.call(2)
		const size, iconOnly, biggerToo = 64, 0x4, 0x1
		var bmp uintptr
		if !item.call(3, size|size<<32, iconOnly|biggerToo, uintptr(unsafe.Pointer(&bmp))) || bmp == 0 { // GetImage takes both sides in one word
			return
		}
		gdi := windows.NewLazySystemDLL("gdi32.dll")
		defer call(gdi.NewProc("DeleteObject"), bmp)
		m = pixels(gdi, bmp)
	}()
	<-done
	return m
}

// pixels reads a 32 bit bitmap, whose colours come already scaled by how solid each point is.
func pixels(gdi *windows.LazyDLL, bmp uintptr) *image.NRGBA {
	var b struct {
		kind, w, h, stride int32
		planes, bits       uint16
		data               uintptr
	}
	if n, _ := call(gdi.NewProc("GetObjectW"), bmp, unsafe.Sizeof(b), uintptr(unsafe.Pointer(&b))); n == 0 || b.w <= 0 || b.h <= 0 || b.w > 1024 || b.h > 1024 {
		return nil
	}
	head := struct {
		size          uint32
		w, h          int32
		planes, bits  uint16
		compress, img uint32
		x, y          int32
		used, key     uint32
	}{size: 40, w: b.w, h: -b.h, planes: 1, bits: 32}
	dc, _ := call(gdi.NewProc("CreateCompatibleDC"), 0)
	if dc == 0 {
		return nil
	}
	defer call(gdi.NewProc("DeleteDC"), dc)
	px := make([]byte, int(b.w)*int(b.h)*4)
	if n, _ := call(gdi.NewProc("GetDIBits"), dc, bmp, 0, uintptr(b.h), uintptr(unsafe.Pointer(&px[0])), uintptr(unsafe.Pointer(&head)), 0); n == 0 {
		return nil
	}
	m, solid := image.NewNRGBA(image.Rect(0, 0, int(b.w), int(b.h))), false
	for i := 3; i < len(px); i += 4 {
		solid = solid || px[i] != 0
	}
	for i := 0; i < len(px); i += 4 {
		a := int(px[i+3])
		if !solid { // an old icon that says nothing about it
			a = 255
		}
		if a == 0 {
			continue
		}
		full := func(v byte) uint8 { return uint8(min(255, int(v)*255/a)) }
		m.Pix[i], m.Pix[i+1], m.Pix[i+2], m.Pix[i+3] = full(px[i+2]), full(px[i+1]), full(px[i]), uint8(a)
	}
	return m
}

func iconRoutes(mux *http.ServeMux, hidden func(http.ResponseWriter) bool) {
	mux.HandleFunc("GET /appicon", func(w http.ResponseWriter, r *http.Request) {
		if hidden(w) { // which programs there are is a detail
			return
		}
		name := r.URL.Query().Get("name")
		m, ok := mark{}, false
		if name != "" && len(name) <= 200 {
			m, ok = markOf(name)
		}
		if !ok {
			w.WriteHeader(http.StatusNoContent) // the page leaves the place empty
			return
		}
		w.Header().Set("Content-Type", m.kind)
		w.Header().Set("Cache-Control", "private, max-age=600")
		w.Write(m.data)
	})
}
