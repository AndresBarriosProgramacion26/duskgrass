//go:build windows

package main

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"unsafe"

	"field/pad"

	"golang.org/x/sys/windows"
)

/* Writing in a text file on the Files page. It is saved only when the person says so, only over what they were shown,
   and the last step can be taken back there. */

type writing struct {
	Dir  string `json:"dir"`
	Name string `json:"name"`
	Text string `json:"text"`
	Undo int    `json:"undo,omitempty"` // the step that takes a save back
	Mark string `json:"mark"`           // of what the file held when it was opened, and of what it holds after saving
}

var errChanged = errors.New("Something else changed this file since you opened it")

func readText(dir, name string) (p string, b []byte, err error) {
	p, i, err := oneFile(dir, name)
	if err != nil {
		return "", nil, err
	}
	if !i.Mode().IsRegular() {
		return "", nil, errUnknown
	}
	f, err := openShared(p)
	if err != nil {
		return "", nil, err
	}
	defer f.Close()
	if b, err = io.ReadAll(io.LimitReader(f, pad.Most+1)); err != nil {
		return "", nil, errors.New("It could not be read")
	}
	return p, b, nil
}

func openText(dir, name string) (*writing, error) {
	_, b, err := readText(dir, name)
	if err != nil {
		return nil, err
	}
	text, err := pad.Open(b)
	if err != nil {
		return nil, err
	}
	return &writing{Text: text, Mark: pad.Mark(b)}, nil
}

func (t writing) save() (*writing, error) {
	p, was, err := readText(t.Dir, t.Name)
	if err != nil {
		return nil, err
	}
	if pad.Mark(was) != t.Mark {
		return nil, errChanged
	}
	b, err := pad.Save(was, t.Text)
	if err != nil {
		return nil, err
	}
	undo := 0
	if string(b) != string(was) {
		if err := writeText(p, b); err != nil {
			return nil, err
		}
		if at, ok := leftAt("", p); ok {
			undo = keepStep(step{what: "edit", list: []placed{at}, was: was})
		}
	}
	return &writing{Mark: pad.Mark(b), Undo: undo}, nil
}

// writeText writes a file of its own first and then puts it in the place of p, so that p is never half written. Windows
// keeps what else belongs to p: who may read it, and where it was downloaded from.
func writeText(p string, b []byte) error {
	if a, err := windows.GetFileAttributes(u16(p)); err == nil && a&windows.FILE_ATTRIBUTE_READONLY != 0 {
		return errors.New("This file may only be read")
	}
	if at, err := filepath.EvalSymlinks(p); err == nil {
		p = at // a link stays a link
	}
	f, err := os.CreateTemp(filepath.Dir(p), "~Duskgrass *.tmp")
	if err != nil {
		return errors.New("Windows does not let you change files here")
	}
	defer os.Remove(f.Name())
	_, err = f.Write(b)
	if err == nil {
		err = f.Sync()
	}
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		return errors.New("It could not be saved. The disk may be full")
	}
	const evenWithoutItsRights = 2
	r, _ := call(kernel32.NewProc("ReplaceFileW"), uintptr(unsafe.Pointer(u16(p))), uintptr(unsafe.Pointer(u16(f.Name()))), 0, evenWithoutItsRights, 0, 0)
	if r == 0 {
		return errors.New("It could not be saved. Another program may be using it")
	}
	return nil
}

func writeRoutes(mux *http.ServeMux, hidden func(http.ResponseWriter) bool, give func(http.ResponseWriter, any, error)) {
	mux.HandleFunc("GET /text", func(w http.ResponseWriter, r *http.Request) {
		if !hidden(w) {
			t, err := openText(r.URL.Query().Get("dir"), r.URL.Query().Get("name"))
			give(w, t, err)
		}
	})
	mux.HandleFunc("POST /text", func(w http.ResponseWriter, r *http.Request) {
		if hidden(w) {
			return
		}
		var t writing
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 6*pad.Most)).Decode(&t) != nil {
			http.Error(w, "This is too long to save here", 422)
			return
		}
		s, err := t.save()
		give(w, s, err)
	})
}
