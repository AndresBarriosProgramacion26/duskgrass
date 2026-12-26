//go:build windows

package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"
	"time"

	"field/arch"
	"field/peek"

	"golang.org/x/sys/windows"
)

/* Unpacking and making archives on the Files page. Everything is written beside its place first and gets its name at the end,
   so a stopped or broken one leaves nothing behind, and nothing that is there is ever written over. */

const zone = ":Zone.Identifier" // Windows' note that a file came from the internet

func freeRoom(dir string) int64 {
	var free uint64
	if windows.GetDiskFreeSpaceEx(u16(dir), &free, nil, nil) != nil {
		return 0
	}
	return int64(free) - 1<<30 // Windows needs some for itself
}

// settle gives something its final name. A virus scanner may still hold it for a moment.
func settle(from, to string) (err error) {
	for i := 0; i < 20; i++ {
		if err = os.Rename(from, to); err == nil || errors.Is(err, fs.ErrExist) {
			return err
		}
		time.Sleep(150 * time.Millisecond)
	}
	return err
}

func plainly(err error, other string) error {
	var p *fs.PathError
	if errors.As(err, &p) || errors.Is(err, fs.ErrPermission) {
		return errors.New(other)
	}
	return err
}

func extract(dir, name, password string) error {
	from, i, err := oneFile(dir, name)
	if err != nil {
		return err
	}
	if !i.Mode().IsRegular() || !peek.Archive(name) {
		return errUnknown
	}
	if dir, err = folderPath(dir); err != nil {
		return err
	}
	if password != "" { // said at once, not after the wait
		ctx, stop := context.WithTimeout(context.Background(), 10*time.Second)
		defer stop()
		if l, err := arch.List(ctx, from, password, 0); err != nil || l.Locked {
			return arch.ErrWrong
		}
	}
	jobs.startAs("extract", 0, "Extracting "+name, dir, func(ctx context.Context, progress func(int64, int64)) (outcome, error) {
		defer debug.FreeOSMemory()
		base := arch.Base(name)
		to, err := os.MkdirTemp(dir, "Duskgrass is unpacking ")
		if err != nil {
			return outcome{}, errors.New("Windows does not let Duskgrass write into this folder")
		}
		defer os.RemoveAll(to)
		note, _ := os.ReadFile(from + zone)
		r, err := arch.Job{From: from, Password: password, Room: freeRoom(dir), Progress: progress, Mark: func(p string) {
			if len(note) > 0 { // what comes out of a downloaded archive is downloaded too, and Windows should know
				os.WriteFile(p+zone, note, 0o644)
			}
		}}.Extract(ctx, to)
		if err != nil {
			return outcome{}, plainly(err, "Windows did not let Duskgrass write one of its files")
		}
		if r.Files == 0 {
			return outcome{}, errors.New("There are no files in it")
		}
		it, end := arch.Lift(to), ""
		if it != to {
			base = filepath.Base(it)
			if s, err := os.Stat(it); err == nil && !s.IsDir() {
				end = filepath.Ext(base)
				base = strings.TrimSuffix(base, end)
			}
		}
		out := arch.Free(dir, base, end)
		if settle(it, out) != nil {
			return outcome{}, errors.New("It was extracted, but Windows did not let Duskgrass give it its name")
		}
		said := "Extracted to " + filepath.Base(out)
		if r.Links > 0 {
			said += ". Links in it were left out"
		}
		return outcome{said, []string{out}, made("extract", out)}, nil
	})
	return nil
}

func makeZip(dir string, names []string) error {
	if len(names) == 0 || len(names) > mostItems {
		return errUnknown
	}
	for _, n := range names {
		if _, _, err := oneFile(dir, n); err != nil {
			return err
		}
	}
	dir, err := folderPath(dir)
	if err != nil {
		return err
	}
	base := filepath.Base(dir)
	if len(names) == 1 {
		if base = names[0]; filepath.Ext(base) != "" {
			if i, err := os.Stat(filepath.Join(dir, base)); err == nil && !i.IsDir() {
				base = strings.TrimSuffix(base, filepath.Ext(base))
			}
		}
	}
	if base = strings.Trim(base, `:\ `); !goodName(base + ".zip") {
		base = "Files"
	}
	jobs.startAs("zip", 0, "Making "+base+".zip", dir, func(ctx context.Context, progress func(int64, int64)) (outcome, error) {
		defer debug.FreeOSMemory()
		tmp := arch.Free(dir, "Duskgrass is packing "+base, ".part")
		r, err := arch.Zip(ctx, tmp, dir, names, progress)
		if err != nil {
			os.Remove(tmp)
			return outcome{}, plainly(err, "Not packed: Windows did not let Duskgrass read or write one of the files")
		}
		out := arch.Free(dir, base, ".zip")
		if settle(tmp, out) != nil {
			os.Remove(tmp)
			return outcome{}, errors.New("Windows did not let Duskgrass give it its name")
		}
		if r.Files == 1 {
			return outcome{filepath.Base(out) + " is ready", []string{out}, made("make", out)}, nil
		}
		return outcome{fmt.Sprintf("%s is ready, with %d files", filepath.Base(out), r.Files), []string{out}, made("make", out)}, nil
	})
	return nil
}

func (h *hub) archiveRoutes(mux *http.ServeMux, hidden func(http.ResponseWriter) bool) {
	mux.HandleFunc("POST /archive", func(w http.ResponseWriter, r *http.Request) {
		if hidden(w) {
			return
		}
		var b struct {
			What     string   `json:"what"`
			Dir      string   `json:"dir"`
			Names    []string `json:"names"`
			Password string   `json:"password"`
		}
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&b) != nil {
			http.Error(w, "bad request", 400)
			return
		}
		err := errUnknown
		if b.What == "extract" && len(b.Names) == 1 {
			err = extract(b.Dir, b.Names[0], b.Password)
		} else if b.What == "zip" {
			err = makeZip(b.Dir, b.Names)
		}
		if err != nil {
			http.Error(w, err.Error(), 422)
		}
	})
}
