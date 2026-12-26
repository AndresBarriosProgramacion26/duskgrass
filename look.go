//go:build windows

package main

import (
	"context"
	"errors"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"
	"time"

	"field/arch"
	"field/convert"
	"field/peek"

	"golang.org/x/sys/windows"
)

/* Looking into a file on the Files page without opening its program. It only reads. */

type lookView struct {
	peek.View
	Name  string `json:"name"`
	Size  int64  `json:"size"`
	Time  int64  `json:"time"`
	What  string `json:"what,omitempty"`  // what a program says it is
	Items int    `json:"items,omitempty"` // in a folder
	More  bool   `json:"more,omitempty"`  // the folder was too big to count to the end
	Far   bool   `json:"far,omitempty"`   // it has to come from the internet first

	Archive *arch.Listing `json:"archive,omitempty"`
}

const farMost = 20 << 20 // a larger file on the cloud drive is fetched only when asked for

// oneFile checks a folder and a name from the page and gives the full path.
func oneFile(dir, name string) (string, fs.FileInfo, error) {
	d, err := folderPath(dir)
	if err != nil {
		return "", nil, err
	}
	if name == "" || name != filepath.Base(name) || strings.ContainsAny(name, `\/:*?"<>|`) || name == "." || name == ".." {
		return "", nil, errUnknown
	}
	p := filepath.Join(d, name)
	i, err := os.Stat(p)
	if err != nil {
		return "", nil, errors.New(name + " is not there any more")
	}
	return p, i, nil
}

// openShared reads a file without standing in the way of renaming, moving or deleting it.
func openShared(p string) (*os.File, error) {
	h, err := windows.CreateFile(u16(p), windows.GENERIC_READ, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, nil, windows.OPEN_EXISTING, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		return nil, errors.New("Another program is using it")
	}
	return os.NewFile(uintptr(h), p), nil
}

func onCloud(p string) bool {
	d := cloudDrive(drives())
	return d != nil && strings.EqualFold(filepath.VolumeName(p), d.Letter+":")
}

func lookInto(dir, name string, all bool) (*lookView, error) {
	p, i, err := oneFile(dir, name)
	if err != nil {
		return nil, err
	}
	v := &lookView{Name: name, Size: i.Size(), Time: i.ModTime().UnixMilli()}
	if i.IsDir() {
		v.Kind = "folder"
		v.Items, v.Size, v.More = count(p)
		return v, nil
	}
	if !i.Mode().IsRegular() {
		v.Kind = "none"
		return v, nil
	}
	if !all && v.Size > farMost && onCloud(p) {
		v.Kind, v.Far = "none", true
		return v, nil
	}
	if e := strings.ToLower(filepath.Ext(name)); e == ".exe" || e == ".dll" || e == ".msi" {
		v.Kind, v.What = "none", describe(p)
		return v, nil
	}
	f, err := openShared(p)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if peek.Raw(name) == "" && convert.CanPreview(name) {
		v.Kind, v.Made = "picture", true // /raw draws it
		return v, nil
	}
	if v.View = peek.Look(name, f, v.Size); v.Kind == "archive" {
		ctx, stop := context.WithTimeout(context.Background(), 2500*time.Millisecond)
		defer stop()
		l, err := arch.List(ctx, p, "", 400)
		if err != nil {
			v.Note = err.Error()
		}
		v.Archive = &l
	}
	return v, nil
}

// wholeTable replaces the first rows of a table with all of them that are read.
func wholeTable(dir, name string, v *lookView) error {
	p, i, err := oneFile(dir, name)
	if err != nil {
		return err
	}
	f, err := openShared(p)
	if err != nil {
		return err
	}
	defer f.Close()
	all, ok := peek.Whole(name, f, i.Size())
	if !ok {
		return errors.New("This table is too large to show whole. Open it instead")
	}
	v.View = all
	return nil
}

// count adds up a folder for at most a second and a half.
func count(p string) (n int, size int64, more bool) {
	end := time.Now().Add(1500 * time.Millisecond)
	filepath.WalkDir(p, func(at string, e fs.DirEntry, err error) error {
		if err != nil || at == p {
			return nil
		}
		if time.Now().After(end) {
			more = true
			return fs.SkipAll
		}
		if e.IsDir() {
			return nil
		}
		n++
		if i, err := e.Info(); err == nil {
			size += i.Size()
		}
		return nil
	})
	return n, size, more
}

func (h *hub) lookRoutes(mux *http.ServeMux, hidden func(http.ResponseWriter) bool, give func(http.ResponseWriter, any, error)) {
	mux.HandleFunc("GET /peek", func(w http.ResponseWriter, r *http.Request) {
		if hidden(w) {
			return
		}
		q := r.URL.Query()
		v, err := lookInto(q.Get("dir"), q.Get("name"), q.Has("all"))
		if err == nil && q.Has("whole") && v.Kind == "table" {
			err = wholeTable(q.Get("dir"), q.Get("name"), v)
		}
		give(w, v, err)
	})
	// The file itself, for the kinds the web view draws. The list in peek decides; nothing that can hold a page or a script is on it.
	mux.HandleFunc("GET /raw", func(w http.ResponseWriter, r *http.Request) {
		if hidden(w) {
			return
		}
		p, i, err := oneFile(r.URL.Query().Get("dir"), r.URL.Query().Get("name"))
		typ := ""
		if err == nil {
			typ = peek.Raw(p)
		}
		if err == nil && typ == "" && i.Mode().IsRegular() && convert.CanPreview(p) {
			defer debug.FreeOSMemory()
			data, kind, err := convert.Preview(p)
			if err != nil {
				http.Error(w, err.Error(), 422)
				return
			}
			w.Header().Set("Content-Type", kind)
			w.Header().Set("Cache-Control", "no-store")
			w.Write(data)
			return
		}
		if typ == "" || !i.Mode().IsRegular() {
			http.Error(w, "nothing to show", 404)
			return
		}
		f, err := openShared(p)
		if err != nil {
			http.Error(w, err.Error(), 422)
			return
		}
		defer f.Close()
		w.Header().Set("Content-Type", typ)
		w.Header().Set("Cache-Control", "no-store")
		if typ == "image/svg+xml" { // a picture may not load or run anything
			w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; img-src data:; sandbox")
		}
		http.ServeContent(w, r, "", i.ModTime(), f)
	})
}
