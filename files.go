//go:build windows

package main

import (
	"errors"
	"field/holder"
	"field/rename"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unicode/utf16"
	"unsafe"

	"field/away"
	"field/clip"

	"golang.org/x/sys/windows"
)

/* Files. The page names a folder and things in it; every path is checked here before anything is done.
   Copying, moving and deleting go through Windows itself, so its own questions, progress and undo stay.
   Deleting always means the Recycle Bin. */

type item struct {
	Name   string `json:"name"`
	Folder bool   `json:"folder,omitempty"`
	Size   int64  `json:"size"`
	Time   int64  `json:"time"`
}
type spot struct {
	Name  string `json:"name"`
	Path  string `json:"path"`
	Cloud bool   `json:"cloud,omitempty"` // what is put there is uploaded
}
type folder struct {
	Path    string    `json:"path"`
	Up      string    `json:"up"`
	Items   []item    `json:"items"`
	Cut     bool      `json:"cut,omitempty"` // more is there than is shown
	Places  []spot    `json:"places"`
	Put     []spot    `json:"put,omitempty"` // the person's own places, from places.json
	Out     []spot    `json:"out,omitempty"` // drives that are plugged in and can be taken out
	Missing []Missing `json:"missing,omitempty"`
	Undo    string    `json:"undo,omitempty"`   // the last step here that can be taken back, in words
	UndoID  int       `json:"undoId,omitempty"` // and its number
}
type fileJob struct {
	What  string   `json:"what"`
	Dir   string   `json:"dir"`
	Names []string `json:"names"`
	To    string   `json:"to"`
	Tos   []string `json:"tos"` // for renames: the new name of each of Names
	ID    int      `json:"id"`  // for undo: which step; the last one when it is 0
}

const mostItems = 4000

func places() []spot { return placesOn(drives()) }

func placesOn(ds []Drive) []spot {
	l := []spot{}
	for _, k := range []struct {
		name string
		id   *windows.KNOWNFOLDERID
	}{{"Desktop", windows.FOLDERID_Desktop}, {"Downloads", windows.FOLDERID_Downloads}, {"Documents", windows.FOLDERID_Documents}, {"Pictures", windows.FOLDERID_Pictures}} {
		if p, err := windows.KnownFolderPath(k.id, 0); err == nil && exists(p) {
			l = append(l, spot{Name: k.name, Path: p})
		}
	}
	for _, d := range ds {
		if d.cloud {
			l = append(l, spot{Name: "Google Drive", Path: d.Letter + `:\My Drive`})
			continue
		}
		name := d.Label
		if name == "" {
			name = "Drive"
		}
		l = append(l, spot{Name: name + " " + d.Letter + ":", Path: d.Letter + `:\`})
	}
	return l
}

// ownPlaces are the folders where the person keeps each kind of file, such as the one of an area.
func ownPlaces() (l []spot) {
	known, _ := away.Places(mine()) // a list that can't be read is said on the page that puts files away
	cloud := cloudDrive(drives())
	for _, p := range known {
		if exists(p.Folder) {
			l = append(l, spot{Name: p.Name, Path: p.Folder, Cloud: cloud != nil && strings.EqualFold(filepath.VolumeName(p.Folder), cloud.Letter+":")})
		}
	}
	return l
}

// folderPath accepts a full path on a drive of this PC and nothing else.
func folderPath(p string) (string, error) {
	p = filepath.Clean(filepath.FromSlash(p))
	if len(p) < 3 || p[1] != ':' || p[2] != '\\' || strings.ContainsRune(p[2:], ':') {
		return "", errors.New("That is not a folder on this PC")
	}
	if i, err := os.Stat(p); err != nil || !i.IsDir() {
		return "", errors.New("That folder is not there any more")
	}
	return p, nil
}

func listFolder(p string) (*folder, error) {
	ds := drives()
	f := &folder{Items: []item{}, Places: placesOn(ds), Missing: missing(ds), Put: ownPlaces(), Out: removable(ds)}
	f.Undo, f.UndoID = canUndo()
	if p == "" {
		if len(f.Places) == 0 {
			return f, nil
		}
		p = f.Places[min(1, len(f.Places)-1)].Path
	}
	p, err := folderPath(p)
	if err != nil {
		return nil, err
	}
	f.Path = p
	if up := filepath.Dir(p); up != p {
		f.Up = up
	}
	l, err := os.ReadDir(p)
	if err != nil {
		return nil, errors.New("Windows does not let you look into that folder")
	}
	for _, e := range l {
		i, err := e.Info()
		if err != nil {
			continue
		}
		if a, ok := i.Sys().(*syscall.Win32FileAttributeData); ok && a.FileAttributes&(windows.FILE_ATTRIBUTE_HIDDEN|windows.FILE_ATTRIBUTE_SYSTEM) != 0 {
			continue
		}
		if len(f.Items) == mostItems {
			f.Cut = true
			break
		}
		x := item{Name: e.Name(), Folder: e.IsDir(), Time: i.ModTime().UnixMilli()}
		if !x.Folder {
			x.Size = i.Size()
		} else if s, err := os.Stat(filepath.Join(p, x.Name)); err != nil || !s.IsDir() {
			x.Folder = false
		}
		f.Items = append(f.Items, x)
	}
	return f, nil
}

func goodName(n string) bool { return rename.Good(n) }

// pathsIn gives the full paths of things named in one folder, after checking every name.
func pathsIn(dir string, names []string) ([]string, error) {
	if len(names) == 0 || len(names) > mostItems {
		return nil, errUnknown
	}
	paths := make([]string, len(names))
	for i, n := range names {
		if n != filepath.Base(n) || strings.ContainsAny(n, `\/:*?"<>|`) || n == "." || n == ".." {
			return nil, errUnknown
		}
		paths[i] = filepath.Join(dir, n)
		if _, err := os.Lstat(paths[i]); err != nil {
			return nil, errors.New(n + " is not there any more")
		}
	}
	return paths, nil
}

// paste brings what is on Windows' clipboard into a folder, as an ordinary copy or move, so that Undo works on it too.
func (j fileJob) paste() (int, error) {
	from, cut := clip.Files()
	if len(from) == 0 {
		return 0, errors.New("There are no files on the clipboard")
	}
	in := fileJob{What: "copy", Dir: filepath.Dir(from[0]), To: j.Dir}
	if cut {
		in.What = "move"
	}
	for _, p := range from {
		if !strings.EqualFold(filepath.Dir(p), in.Dir) {
			return 0, errors.New("Those files are from more than one folder. Copy them from one at a time")
		}
		in.Names = append(in.Names, filepath.Base(p))
	}
	return in.do()
}

// run does it; do, in undo.go, also remembers how to take it back. When Windows would not let a thing be renamed,
// moved or deleted, the program that has it open is named.
func (j fileJob) run() error {
	err := j.try()
	if err == nil || j.What != "rename" && j.What != "renames" && j.What != "move" && j.What != "delete" {
		return err
	}
	var paths []string
	for _, n := range j.Names {
		if goodName(n) {
			paths = append(paths, filepath.Join(j.Dir, n))
		}
	}
	if who := holder.Of(paths); len(who) > 0 {
		return errors.New(holder.Words(err.Error(), who))
	}
	return err
}

func (j fileJob) try() error {
	dir, err := folderPath(j.Dir)
	if err != nil {
		return err
	}
	if j.What == "new" {
		if !goodName(j.To) {
			return errors.New("Windows does not allow that name")
		}
		if os.Mkdir(filepath.Join(dir, j.To), 0o755) != nil {
			return errors.New("That folder could not be made. The name may be taken")
		}
		return nil
	}
	if j.What == "text" {
		if !goodName(j.To) {
			return errors.New("Windows does not allow that name")
		}
		f, err := os.OpenFile(filepath.Join(dir, j.To), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
		if err != nil {
			return errors.New("That file could not be made. The name may be taken")
		}
		return f.Close()
	}
	if j.What == "show" && len(j.Names) == 0 {
		return open(dir)
	}
	paths, err := pathsIn(dir, j.Names)
	if err != nil {
		return err
	}
	if j.What == "clip" { // Copy or Move was chosen: other programs can paste them too
		return clip.PutFiles(paths, j.To == "move")
	}
	const (
		move, copy, remove                = 1, 2, 3
		beside, silent, undo, warnForever = 0x08, 0x10, 0x40, 0x4000
	)
	switch j.What {
	case "renames":
		if err := rename.Check(dir, j.Names, j.Tos); err != nil {
			return err
		}
		return rename.Do(dir, j.Names, j.Tos)
	case "open":
		return openOutside(paths[0])
	case "show":
		return reveal(paths[0])
	case "rename":
		to := filepath.Join(dir, j.To)
		if !goodName(j.To) {
			return errors.New("Windows does not allow that name")
		}
		if _, err := os.Lstat(to); err == nil && !strings.EqualFold(to, paths[0]) {
			return errors.New("Something here already has that name")
		}
		if os.Rename(paths[0], to) != nil {
			return errors.New("It could not be renamed. It may be open in a program")
		}
		return nil
	case "delete":
		return shellFiles(remove, paths, "", silent|undo|warnForever)
	case "copy", "move":
		to, err := folderPath(j.To)
		if err != nil {
			return err
		}
		for _, p := range paths {
			if strings.EqualFold(p, to) || strings.HasPrefix(strings.ToLower(to)+`\`, strings.ToLower(p)+`\`) {
				return errors.New("A folder can't go into itself")
			}
		}
		same := strings.EqualFold(dir, to)
		if j.What == "move" {
			if same {
				return nil
			}
			return shellFiles(move, paths, to, undo)
		}
		if same {
			return shellFiles(copy, paths, to, undo|beside)
		}
		return shellFiles(copy, paths, to, undo)
	}
	return errUnknown
}

// shellFiles asks Windows to do it; its own window asks when a name is taken and shows long copies.
func shellFiles(what uint32, from []string, to string, flags uint16) error {
	list := func(l []string) *uint16 { return &append(utf16.Encode([]rune(strings.Join(l, "\x00"))), 0, 0)[0] }
	op := struct {
		wnd      uintptr
		what     uint32
		from, to *uint16
		flags    uint16
		stopped  int32
		names    uintptr
		title    *uint16
	}{wnd: field.Load(), what: what, from: list(from), flags: flags}
	if to != "" {
		op.to = list([]string{to})
	}
	r, ok := call(windows.NewLazySystemDLL("shell32.dll").NewProc("SHFileOperationW"), uintptr(unsafe.Pointer(&op)))
	if op.stopped != 0 {
		return errors.New("Stopped. Part of it may be done")
	}
	if !ok || r != 0 {
		return errors.New("Windows could not finish that")
	}
	return nil
}
