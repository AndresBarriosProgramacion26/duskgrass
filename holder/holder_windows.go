package holder

import (
	"io/fs"
	"os"
	"path/filepath"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Windows' Restart Manager keeps the list of who has a file open. It is what installers ask.
var (
	manager  = windows.NewLazySystemDLL("rstrtmgr.dll")
	start    = manager.NewProc("RmStartSession")
	register = manager.NewProc("RmRegisterResources")
	list     = manager.NewProc("RmGetList")
	end      = manager.NewProc("RmEndSession")
)

type process struct {
	id                                       uint32
	began                                    windows.Filetime
	name                                     [256]uint16
	service                                  [64]uint16
	kind, status, session, canBeStartedAgain uint32
}

const most = 500 // files of a folder that are asked about

// Of names the programs that have any of these files open, or a file inside one of these folders.
func Of(paths []string) []string {
	var files []*uint16
	for _, p := range paths {
		filepath.WalkDir(p, func(path string, e fs.DirEntry, err error) error {
			if len(files) >= most {
				return fs.SkipAll
			}
			if err == nil && !e.IsDir() && e.Type()&(os.ModeSymlink|os.ModeIrregular) == 0 {
				if w, err := windows.UTF16PtrFromString(path); err == nil {
					files = append(files, w)
				}
			}
			return nil
		})
	}
	if len(files) == 0 || list.Find() != nil {
		return nil
	}
	var session uint32
	var key [33]uint16
	if r, _, _ := start.Call(uintptr(unsafe.Pointer(&session)), 0, uintptr(unsafe.Pointer(&key[0]))); r != 0 {
		return nil
	}
	defer end.Call(uintptr(session))
	if r, _, _ := register.Call(uintptr(session), uintptr(len(files)), uintptr(unsafe.Pointer(&files[0])), 0, 0, 0, 0); r != 0 {
		return nil
	}
	found := make([]process, 16)
	var needed, reasons uint32
	n := uint32(len(found))
	r, _, _ := list.Call(uintptr(session), uintptr(unsafe.Pointer(&needed)), uintptr(unsafe.Pointer(&n)), uintptr(unsafe.Pointer(&found[0])), uintptr(unsafe.Pointer(&reasons)))
	if r != 0 || int(n) > len(found) { // more than 16 is not worth naming
		return nil
	}
	var names []string
	for _, p := range found[:n] {
		names = append(names, windows.UTF16ToString(p.name[:]))
	}
	return names
}
