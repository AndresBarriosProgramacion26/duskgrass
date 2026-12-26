// Package space finds what fills a drive or a folder: how large each folder in it is, all of its own folders counted in.
// It only reads names and sizes. It opens no file, changes nothing, and does not follow a link to somewhere else.
package space

import (
	"cmp"
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
)

const (
	workers = 8   // folders read at the same time
	listed  = 200 // lines a view gives
)

type folder struct {
	up    *folder
	size  int64 // of everything below, as far as it has been read
	files int64 // of the files directly in it
	sub   map[string]*folder
}

// Scan is one reading of a folder and everything below it.
type Scan struct {
	root   string
	mu     sync.Mutex
	top    folder
	count  int
	unread int // folders that could not be opened
	done   bool
	stop   context.CancelFunc
}

// Start reads root in the background until it is done or stopped.
func Start(root string) *Scan {
	ctx, stop := context.WithCancel(context.Background())
	s := &Scan{root: filepath.Clean(root), stop: stop}
	go s.read(ctx)
	return s
}

// Stop ends the reading. What was read stays.
func (s *Scan) Stop() { s.stop() }

// Root is the folder that is being read.
func (s *Scan) Root() string { return s.root }

func (s *Scan) read(ctx context.Context) {
	type task struct {
		path string
		at   *folder
	}
	var mu sync.Mutex
	more := sync.NewCond(&mu)
	wait, going := []task{{s.root, &s.top}}, 0
	context.AfterFunc(ctx, func() { mu.Lock(); more.Broadcast(); mu.Unlock() })
	var all sync.WaitGroup
	for range workers {
		all.Add(1)
		go func() {
			defer all.Done()
			for {
				mu.Lock()
				for len(wait) == 0 && going > 0 && ctx.Err() == nil {
					more.Wait()
				}
				if len(wait) == 0 || ctx.Err() != nil {
					mu.Unlock()
					more.Broadcast()
					return
				}
				t := wait[len(wait)-1]
				wait = wait[:len(wait)-1]
				going++
				mu.Unlock()

				entries, err := os.ReadDir(t.path)
				var files int64
				var n int
				var below []task
				for _, e := range entries {
					switch {
					case link(e.Type()):
					case e.IsDir():
						below = append(below, task{filepath.Join(t.path, e.Name()), &folder{up: t.at}})
					default:
						if i, err := e.Info(); err == nil {
							files += i.Size()
							n++
						}
					}
				}
				s.mu.Lock()
				if err != nil {
					s.unread++
				}
				t.at.files = files
				s.count += n
				for _, b := range below {
					if t.at.sub == nil {
						t.at.sub = map[string]*folder{}
					}
					t.at.sub[filepath.Base(b.path)] = b.at
				}
				for f := t.at; f != nil; f = f.up {
					f.size += files
				}
				s.mu.Unlock()

				mu.Lock()
				wait = append(wait, below...)
				going--
				mu.Unlock()
				more.Broadcast()
			}
		}()
	}
	all.Wait()
	s.mu.Lock()
	s.done = ctx.Err() == nil
	s.mu.Unlock()
}

// link says if an entry only points somewhere else. Windows reports a junction as irregular.
func link(t fs.FileMode) bool { return t&(fs.ModeSymlink|fs.ModeIrregular) != 0 }

// Item is one folder or file in a view.
type Item struct {
	Name   string `json:"name"`
	Size   int64  `json:"size"`
	Folder bool   `json:"folder,omitempty"`
}

// View is what one folder holds, the largest first.
type View struct {
	Path   string `json:"path"`
	Size   int64  `json:"size"`
	Items  []Item `json:"items"`
	More   int    `json:"more,omitempty"` // smaller ones that are not listed
	Done   bool   `json:"done"`
	Files  int    `json:"files"`            // read so far, in all of the reading
	Unread int    `json:"unread,omitempty"` // folders that could not be opened
}

// View gives a folder of the reading. ok is false when the folder is not part of it, or has not been reached.
func (s *Scan) View(path string) (v View, ok bool) {
	path = filepath.Clean(path)
	rel, err := filepath.Rel(s.root, path)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return v, false
	}
	s.mu.Lock()
	at := &s.top
	if rel != "." {
		for _, name := range strings.Split(rel, string(filepath.Separator)) {
			if at = at.sub[name]; at == nil {
				s.mu.Unlock()
				return v, false
			}
		}
	}
	v = View{Path: path, Size: at.size, Items: []Item{}, Done: s.done, Files: s.count, Unread: s.unread}
	for name, f := range at.sub {
		v.Items = append(v.Items, Item{name, f.size, true})
	}
	s.mu.Unlock()
	entries, _ := os.ReadDir(path) // the files are read again: only folders are remembered
	for _, e := range entries {
		if !e.IsDir() && !link(e.Type()) {
			if i, err := e.Info(); err == nil {
				v.Items = append(v.Items, Item{Name: e.Name(), Size: i.Size()})
			}
		}
	}
	slices.SortFunc(v.Items, func(a, b Item) int { return cmp.Or(cmp.Compare(b.Size, a.Size), cmp.Compare(a.Name, b.Name)) })
	if len(v.Items) > listed {
		v.More, v.Items = len(v.Items)-listed, v.Items[:listed]
	}
	return v, true
}
