//go:build windows

package main

import (
	"errors"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"field/space"

	"golang.org/x/sys/windows"
)

/* What fills a drive. It is read only when somebody looks, stops soon after they leave, and is forgotten after ten minutes. */

var taken struct {
	sync.Mutex
	scan    *space.Scan
	stopped bool // left before the end
	rest    *time.Timer
	forget  *time.Timer
}

type spaceDrive struct {
	Path  string `json:"path"`
	Label string `json:"label"`
	Size  uint64 `json:"size"`
	Free  uint64 `json:"free"`
}

// ownDrives are the disks in this PC and plugged into it. A cloud or network drive would be fetched to be measured.
func ownDrives() []spaceDrive {
	l := []spaceDrive{}
	all := drives()
	cloud := cloudDrive(all)
	for _, d := range all {
		root := d.Letter + `:\`
		kind := windows.GetDriveType(windows.StringToUTF16Ptr(root))
		if (cloud == nil || d.Letter != cloud.Letter) && (kind == windows.DRIVE_FIXED || kind == windows.DRIVE_REMOVABLE) {
			l = append(l, spaceDrive{root, d.Label, d.Size, d.Free})
		}
	}
	return l
}

// lookAt gives a folder of one of this PC's drives, and reads that drive first if it has not been.
func lookAt(path string) (space.View, error) {
	path = filepath.Clean(path)
	root := strings.ToUpper(filepath.VolumeName(path)) + `\`
	if !slices.ContainsFunc(ownDrives(), func(d spaceDrive) bool { return d.Path == root }) {
		return space.View{}, errUnknown
	}
	taken.Lock()
	defer taken.Unlock()
	if taken.scan == nil || !strings.EqualFold(taken.scan.Root(), root) || taken.stopped && path == root {
		if taken.scan != nil {
			taken.scan.Stop()
		}
		taken.scan, taken.stopped = space.Start(root), false
	}
	s := taken.scan
	v, ok := s.View(path)
	if !ok {
		return v, errors.New("That folder has not been read")
	}
	if taken.rest != nil {
		taken.rest.Stop()
		taken.forget.Stop()
	}
	done := v.Done
	taken.rest = time.AfterFunc(15*time.Second, func() { // nobody has looked for a while
		taken.Lock()
		defer taken.Unlock()
		if taken.scan == s && !done {
			s.Stop()
			taken.stopped = true
		}
	})
	taken.forget = time.AfterFunc(10*time.Minute, func() {
		taken.Lock()
		defer taken.Unlock()
		if taken.scan == s {
			s.Stop()
			taken.scan = nil
		}
	})
	return v, nil
}

func spaceRoutes(mux *http.ServeMux, hidden func(http.ResponseWriter) bool, give func(http.ResponseWriter, any, error)) {
	mux.HandleFunc("GET /space", func(w http.ResponseWriter, r *http.Request) {
		if hidden(w) {
			return
		}
		path := r.URL.Query().Get("path")
		if path == "" {
			give(w, map[string]any{"drives": ownDrives()}, nil)
			return
		}
		v, err := lookAt(path)
		give(w, v, err)
	})
}
