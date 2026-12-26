//go:build windows

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"syscall"
	"time"

	"golang.org/x/sys/windows"

	"field/askdata"
	"field/vitals"
)

/* Asking about a spreadsheet (package askdata). One is open at a time. It and the question stay on this PC: the model
   asked is the one here, and DuckDB is run with no way to a file or the network. Nothing about it is logged. */

var sheetOpen struct {
	sync.Mutex // one thing at a time: a load or a question
	data       *askdata.Data
	name       string
}

// duckdb finds the DuckDB program, which winget puts in its Links folder before a running program's PATH knows of it.
func duckdb() string {
	if p, err := exec.LookPath("duckdb.exe"); err == nil && filepath.IsAbs(p) {
		return p
	}
	if p := filepath.Join(os.Getenv("LOCALAPPDATA"), `Microsoft\WinGet\Links\duckdb.exe`); exists(p) {
		return p
	}
	l, _ := filepath.Glob(filepath.Join(os.Getenv("LOCALAPPDATA"), `Microsoft\WinGet\Packages\DuckDB.cli*\duckdb.exe`))
	if len(l) > 0 {
		return l[0]
	}
	return ""
}

// forgetSheet closes what is open and removes its copy from the disk.
func forgetSheet() {
	sheetOpen.Lock()
	defer sheetOpen.Unlock()
	sheetOpen.data, sheetOpen.name = nil, ""
	os.RemoveAll(data("sheet"))
}

type sheetView struct {
	Engine bool     `json:"engine"` // DuckDB is on this PC
	Name   string   `json:"name,omitempty"`
	Rows   int      `json:"rows,omitempty"`
	Cols   []string `json:"cols,omitempty"`
	Notes  []string `json:"notes,omitempty"`
}

// shown is called with the lock held.
func shownSheet() sheetView {
	v := sheetView{Engine: duckdb() != ""}
	if d := sheetOpen.data; d != nil {
		v.Name, v.Rows, v.Notes = sheetOpen.name, d.Rows, d.Notes
		for _, c := range d.Cols {
			v.Cols = append(v.Cols, c.Name)
		}
	}
	return v
}

func openSheet(ctx context.Context, name string, f io.ReaderAt, size int64) (sheetView, error) {
	sheetOpen.Lock()
	defer sheetOpen.Unlock()
	path := duckdb()
	if path == "" {
		return sheetView{}, errors.New("This needs DuckDB, which is not on this PC yet")
	}
	s, err := askdata.Read(name, f, size)
	if err != nil {
		return sheetView{}, err
	}
	hide := func(c *exec.Cmd) {
		c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
	}
	sheetOpen.data, sheetOpen.name = nil, ""
	ctx, stop := context.WithTimeout(ctx, 60*time.Second)
	defer stop()
	d, err := askdata.Engine{Path: path, Prepare: hide}.Load(ctx, data("sheet"), s)
	if err != nil {
		return sheetView{}, err
	}
	sheetOpen.data, sheetOpen.name = d, name
	return shownSheet(), nil
}

func askSheet(ctx context.Context, q string) (*askdata.Answer, error) {
	sheetOpen.Lock()
	defer sheetOpen.Unlock()
	if sheetOpen.data == nil {
		return nil, errors.New("Open the spreadsheet again")
	}
	if playing() {
		return nil, errGame
	}
	ctx, stop := context.WithTimeout(ctx, 5*time.Minute) // up to three or more asks of the model
	defer stop()
	m, err := model(ctx) // the one on this PC, whatever answers the box
	if err != nil {
		return nil, err
	}
	began := time.Now()
	a, err := sheetOpen.data.Ask(ctx, q, func(ctx context.Context, system, user string, schema json.RawMessage, room int) (string, error) {
		return chat(ctx, m, system, user, schema, room)
	})
	vitals.Took("sheet.ask", time.Since(began))
	return a, err
}

func sheetRoutes(mux *http.ServeMux, hidden func(http.ResponseWriter) bool, give func(http.ResponseWriter, any, error)) {
	mux.HandleFunc("GET /sheet", func(w http.ResponseWriter, r *http.Request) {
		if hidden(w) {
			forgetSheet()
			return
		}
		sheetOpen.Lock()
		defer sheetOpen.Unlock()
		give(w, shownSheet(), nil)
	})
	mux.HandleFunc("POST /sheet/file", func(w http.ResponseWriter, r *http.Request) { // one from the Files page
		if hidden(w) {
			return
		}
		var b struct{ Dir, Name string }
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&b) != nil {
			http.Error(w, "bad request", 400)
			return
		}
		p, i, err := oneFile(b.Dir, b.Name)
		if err != nil || !i.Mode().IsRegular() {
			http.Error(w, "That file is not there any more", 422)
			return
		}
		f, err := openShared(p)
		if err != nil {
			give(w, nil, err)
			return
		}
		defer f.Close()
		v, err := openSheet(r.Context(), b.Name, f, i.Size())
		give(w, v, err)
	})
	mux.HandleFunc("POST /sheet/drop", func(w http.ResponseWriter, r *http.Request) { // one dropped on the page
		if hidden(w) {
			return
		}
		name := filepath.Base(r.URL.Query().Get("name"))
		b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, askdata.MostBytes))
		if err != nil {
			http.Error(w, "This file is over 50 MB, which is too large for this yet", 422)
			return
		}
		v, err := openSheet(r.Context(), name, bytes.NewReader(b), int64(len(b)))
		give(w, v, err)
	})
	mux.HandleFunc("POST /sheet/ask", func(w http.ResponseWriter, r *http.Request) {
		if hidden(w) {
			return
		}
		var b struct{ Q string }
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&b) != nil {
			http.Error(w, "bad request", 400)
			return
		}
		a, err := askSheet(r.Context(), b.Q)
		give(w, a, err)
	})
	mux.HandleFunc("POST /sheet/close", func(w http.ResponseWriter, r *http.Request) { forgetSheet() })
}
