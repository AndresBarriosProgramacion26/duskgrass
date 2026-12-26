//go:build windows

package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"field/changes"
	"field/guests"
	"field/names"
	"field/within"
)

/* Every program that is installed, as Windows' own list of apps has them (what the Start menu shows), so that any of them
   can be opened by its name. Only names and ids are read. */

type installed struct{ name, id string }

// programsSeen are the names that have ever been in the list on this PC. They are kept on disk, because a program with
// only a shortcut leaves no other trace, and it may be taken off while Duskgrass is not running.
var programsSeen sync.Map

var seenRead sync.Once

func seenPath() string { return data("programs-seen.json") }

func noteSeen(l []installed) {
	seenRead.Do(readSeen)
	added := false
	for _, a := range l {
		if _, had := programsSeen.LoadOrStore(strings.ToLower(a.name), true); !had {
			added = true
		}
	}
	if !added {
		return
	}
	var names []string
	programsSeen.Range(func(k, _ any) bool { names = append(names, k.(string)); return true })
	slices.Sort(names)
	if b, err := json.Marshal(names); err == nil {
		writeFile(seenPath(), b)
	}
}

func readSeen() {
	var names []string
	if b, err := os.ReadFile(seenPath()); err == nil && json.Unmarshal(b, &names) == nil {
		for _, n := range names {
			programsSeen.Store(n, true)
		}
	}
}

// removed says whether a program of exactly this name was here and is gone. Its name is then not taken as a part of
// another one's: "Paint" must not open "Paint Shop Pro" because Paint has just been taken off.
func removed(want string) bool {
	if _, ok := programsSeen.Load(want); ok {
		return true
	}
	return slices.ContainsFunc(changes.List(changesPath()), func(c changes.Change) bool {
		return (c.Kind == "Program" || c.Kind == "Store app") && strings.ToLower(c.Name) == want
	})
}

var programsHere struct {
	sync.Mutex
	list []installed
	at   time.Time
}

func installedApps() []installed {
	programsHere.Lock()
	defer programsHere.Unlock()
	if time.Since(programsHere.at) > 5*time.Minute {
		if l := readApps(); len(l) > 0 {
			programsHere.list, programsHere.at = l, time.Now()
			noteSeen(l)
		}
	}
	return programsHere.list
}

func readApps() (l []installed) {
	done := make(chan struct{})
	go func() { // a thread of its own, because the shell wants it set up its way
		defer close(done)
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		if windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED) == nil {
			defer windows.CoUninitialize()
		}
		item, _ := windows.GUIDFromString("{43826D1E-E718-42EE-BC55-A1E261C37BFE}")
		items, _ := windows.GUIDFromString("{94F60519-2850-4924-AA5A-D15E84868039}")
		each, _ := windows.GUIDFromString("{70629033-E363-4A28-A567-0DB78006E6D7}")
		var folder, list *object
		r, ok := call(windows.NewLazySystemDLL("shell32.dll").NewProc("SHCreateItemFromParsingName"), uintptr(unsafe.Pointer(u16("shell:AppsFolder"))), 0, uintptr(unsafe.Pointer(&item)), uintptr(unsafe.Pointer(&folder)))
		if !ok || int32(r) < 0 || folder == nil {
			return
		}
		defer folder.call(2)
		if !folder.call(3, 0, uintptr(unsafe.Pointer(&items)), uintptr(unsafe.Pointer(&each)), uintptr(unsafe.Pointer(&list))) || list == nil {
			return
		}
		defer list.call(2)
		text := func(o *object, kind uintptr) string {
			var p *uint16
			if !o.call(5, kind, uintptr(unsafe.Pointer(&p))) || p == nil {
				return ""
			}
			defer windows.CoTaskMemFree(unsafe.Pointer(p))
			return windows.UTF16PtrToString(p)
		}
		for range 3000 {
			var o *object
			var n uint32
			if !list.call(3, 1, uintptr(unsafe.Pointer(&o)), uintptr(unsafe.Pointer(&n))) || n == 0 || o == nil {
				break
			}
			a := installed{strings.TrimSpace(text(o, 0)), text(o, 0x80018001)}
			o.call(2)
			if a.name != "" && a.id != "" && !notAnApp(a) {
				l = append(l, a)
			}
		}
	}()
	<-done
	slices.SortFunc(l, func(a, b installed) int { return strings.Compare(strings.ToLower(a.name), strings.ToLower(b.name)) })
	return slices.CompactFunc(l, func(a, b installed) bool { return strings.EqualFold(a.name, b.name) })
}

// notAnApp leaves out what the Start menu also holds: removers, manuals and web addresses.
func notAnApp(a installed) bool {
	n, id := strings.ToLower(a.name), strings.ToLower(a.id)
	if strings.Contains(id, "://") || strings.Contains(id, `\field.exe`) {
		return true
	}
	for _, w := range []string{"uninstall", "deinstall", "readme", "release notes", "documentation", "website", "manual", "changelog"} {
		if strings.Contains(n, w) {
			return true
		}
	}
	return false
}

func installedNames() []string {
	l := []string{}
	for _, a := range installedApps() {
		l = append(l, a.name)
	}
	return l
}

// startAny opens one of the modes' apps, or any installed one by its name.
func startAny(name string) error {
	if _, cmd := appCommands(); cmd[name] != "" {
		return startApp(cmd[name])
	}
	want, l := strings.ToLower(strings.TrimSpace(name)), installedApps()
	if want == "" {
		return errUnknown
	}
	i := slices.IndexFunc(l, func(a installed) bool { return strings.ToLower(a.name) == want })
	if i < 0 { // a part of the name is enough when only one has it
		for k, a := range l {
			if strings.Contains(strings.ToLower(a.name), want) {
				if i >= 0 {
					return errors.New("More than one program has that in its name")
				}
				i = k
			}
		}
		if i >= 0 && removed(want) {
			return errors.New(name + " is not installed any more, so nothing was opened")
		}
	}
	if i < 0 {
		if err := openKnownPhoneApp(name); !errors.Is(err, guests.ErrNone) {
			return err
		}
		if s, ok := namedService(name); ok {
			return open(s.URL) // in the browser the person chose
		}
		return errors.New("No program with that name is installed")
	}
	return run(filepath.Join(os.Getenv("SystemRoot"), "explorer.exe"), `shell:AppsFolder\`+l[i].id)
}

/* ---------- files by name ---------- */

var finder names.Finder

func searchRoots() (l []string) {
	for _, p := range places() {
		if len(p.Path) > 3 { // whole drives are too much to read each time
			l = append(l, p.Path)
		}
	}
	for _, a := range profile().Areas {
		l = append(l, a.Folders...)
	}
	return l
}

// wholeDrives are the disks in or on this PC. A letter that only stands for a folder, a server or Google Drive is left out:
// its files are on a disk already, or far away.
func wholeDrives() (l []string) {
	mask, _ := windows.GetLogicalDrives()
	for i := 0; i < 26; i++ {
		if mask>>i&1 == 0 {
			continue
		}
		d := string(rune('A'+i)) + ":"
		to := make([]uint16, 1024)
		if n, err := windows.QueryDosDevice(u16(d), &to[0], uint32(len(to))); err != nil || n == 0 {
			continue
		}
		if onDisk(windows.UTF16ToString(to)) {
			l = append(l, d+`\`)
		}
	}
	return l
}

func onDisk(device string) bool { return strings.HasPrefix(device, `\Device\HarddiskVolume`) }

/* ---------- words inside files ---------- */

var insideFiles within.Search

func insideSource() within.Source {
	roots, cloud := searchRoots(), ""
	if d := cloudDrive(drives()); d != nil {
		cloud = d.Letter + ":"
	}
	return within.Source{
		Own:    func() ([]names.File, bool) { return finder.Own(roots, within.Can) },
		Drives: func() ([]names.File, bool) { return finder.Drives(roots, wholeDrives(), within.Can) },
		Open: func(f names.File) (within.Opened, int64, error) {
			p := filepath.Join(f.Dir, f.Name)
			if cloud != "" && strings.EqualFold(filepath.VolumeName(p), cloud) || elsewhere(p) {
				return nil, 0, errors.New("it is not on this PC")
			}
			r, err := openShared(p)
			if err != nil {
				return nil, 0, err
			}
			i, err := r.Stat()
			if err != nil {
				r.Close()
				return nil, 0, err
			}
			return r, i.Size(), nil
		},
		Calm: func() { // the thread is not given back, so it ends with its goroutine
			runtime.LockOSThread()
			call(kernel32.NewProc("SetThreadPriority"), uintptr(windows.CurrentThread()), ^uintptr(1)) // -2, the lowest that still goes on beside a busy program
		},
	}
}

// elsewhere says that only the name is on this PC, and reading the file would download it.
func elsewhere(p string) bool {
	a, err := windows.GetFileAttributes(u16(p))
	return err != nil || a&(windows.FILE_ATTRIBUTE_OFFLINE|windows.FILE_ATTRIBUTE_RECALL_ON_OPEN|windows.FILE_ATTRIBUTE_RECALL_ON_DATA_ACCESS) != 0
}
