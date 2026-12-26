// Package versions keeps earlier copies of the person's own files on this PC, so that one that was overwritten, spoiled or
// deleted can come back. Each copy is a line in a record of the same form as package history, in a folder of its own, and
// the contents are packed and named by their sum, so the same contents are never stored twice.
package versions

import (
	"cmp"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"field/history"
)

const (
	Each = 100 << 20 // the largest file that is kept
	All  = 2 << 30   // the most all copies take, packed
)

var (
	ErrLarge = errors.New("It is over 100 MB, so no copy of it is kept")
	ErrFull  = errors.New("The room for earlier versions is full")
)

// Version is one copy of one file.
type Version struct {
	ID   string    `json:"id"`
	Path string    `json:"-"`
	At   time.Time `json:"at"`
	Size int64     `json:"size"`
	sum  string
	mod  string // the file's own time when it was copied, so that an unchanged file is not read again
}

// File is one file and its copies, newest first.
type File struct {
	Path     string    `json:"path"`
	Gone     bool      `json:"gone,omitempty"` // no longer where it was
	Versions []Version `json:"versions"`
}

// Store is the copies in one folder.
type Store struct {
	Dir       string
	Each, All int64

	mu    sync.Mutex
	files map[string][]Version // oldest first
	blobs map[string]int64     // sum to packed size
	used  int64
}

// New opens the store in dir.
func New(dir string) *Store { return &Store{Dir: dir, Each: Each, All: All} }

func (s *Store) blob(sum string) string { return filepath.Join(s.Dir, "objects", sum[:2], sum+".gz") }

func (s *Store) load() { // locked
	if s.files != nil {
		return
	}
	s.files, s.blobs, s.used = map[string][]Version{}, map[string]int64{}, 0
	events := history.Read(s.Dir)
	slices.Reverse(events)
	for _, e := range events {
		if e.Kind != "file" || len(e.Kept) != 1 || len(e.Kept[0].Sum) != sha256.Size*2 {
			continue
		}
		c := e.Kept[0]
		if _, ok := s.blobs[c.Sum]; !ok {
			i, err := os.Stat(s.blob(c.Sum))
			if err != nil {
				continue // dropped to make room
			}
			s.blobs[c.Sum], s.used = i.Size(), s.used+i.Size()
		}
		s.files[e.Key] = append(s.files[e.Key], Version{ID: e.ID, Path: e.Key, At: e.At, Size: c.Size, sum: c.Sum, mod: e.From})
	}
}

// Keep copies the file as it is now, unless the newest copy already holds the same. It says whether it made one.
func (s *Store) Keep(path string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.load()
	return s.keep(path, s.All)
}

func stamp(i fs.FileInfo) string { return i.ModTime().UTC().Format(time.RFC3339Nano) }

func (s *Store) keep(path string, most int64) (bool, error) {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() {
		return false, err
	}
	var last Version
	if l := s.files[path]; len(l) > 0 {
		last = l[len(l)-1]
	}
	if last.mod == stamp(info) && last.Size == info.Size() {
		return false, nil
	}
	if info.Size() > s.Each {
		return false, ErrLarge
	}
	objects := filepath.Join(s.Dir, "objects")
	if err := os.MkdirAll(objects, 0o700); err != nil {
		return false, err
	}
	tmp, err := os.CreateTemp(objects, "*.new")
	if err != nil {
		return false, err
	}
	defer os.Remove(tmp.Name()) // it has its own name by then, when all went well
	defer tmp.Close()
	in, err := os.Open(path)
	if err != nil {
		return false, err
	}
	defer in.Close()
	h, z := sha256.New(), gzip.NewWriter(tmp)
	size, err := io.Copy(io.MultiWriter(z, h), io.LimitReader(in, s.Each+1))
	if err = cmp.Or(err, z.Close()); err != nil {
		return false, err
	}
	packed, err := tmp.Stat()
	if err = cmp.Or(err, tmp.Close()); err != nil {
		return false, err
	}
	after, err := os.Lstat(path)
	if err != nil || stamp(after) != stamp(info) || after.Size() != size {
		return false, errors.New("It changed while it was being copied")
	}
	sum := hex.EncodeToString(h.Sum(nil))
	if sum == last.sum {
		s.files[path][len(s.files[path])-1].mod = stamp(info) // saved again unchanged: not read again until its time moves
		return false, nil
	}
	_, had := s.blobs[sum]
	if !had {
		if !s.room(packed.Size(), most) {
			return false, ErrFull
		}
		if err := os.MkdirAll(filepath.Dir(s.blob(sum)), 0o700); err != nil {
			return false, err
		}
		if err := os.Rename(tmp.Name(), s.blob(sum)); err != nil {
			return false, err
		}
	}
	at := time.Now()
	id, err := history.Add(s.Dir, history.Event{At: at, Who: "you", Source: "duskgrass", Kind: "file", Name: filepath.Base(path), Key: path,
		From: stamp(info), Kept: []history.Copy{{Path: s.blob(sum), Size: size, Sum: sum}}})
	if err != nil {
		if !had {
			os.Remove(s.blob(sum))
		}
		return false, err
	}
	if !had {
		s.blobs[sum], s.used = packed.Size(), s.used+packed.Size()
	}
	s.files[path] = append(s.files[path], Version{ID: id, Path: path, At: at, Size: size, sum: sum, mod: stamp(info)})
	return true, nil
}

// room drops the oldest copies until more bytes fit. The newest copy of a file is never dropped.
func (s *Store) room(more, most int64) bool {
	if s.used+more <= most {
		return true
	}
	newest := map[string]bool{}
	var older []Version
	for _, l := range s.files {
		newest[l[len(l)-1].sum] = true
		older = append(older, l[:len(l)-1]...)
	}
	slices.SortFunc(older, func(a, b Version) int { return a.At.Compare(b.At) })
	for _, v := range older {
		if s.used+more <= most {
			break
		}
		if size, ok := s.blobs[v.sum]; ok && !newest[v.sum] && os.Remove(s.blob(v.sum)) == nil {
			delete(s.blobs, v.sum)
			s.used -= size
			for path, l := range s.files {
				s.files[path] = slices.DeleteFunc(l, func(o Version) bool { return o.sum == v.sum })
			}
		}
	}
	return s.used+more <= most
}

// List gives the files whose path holds query, the most lately changed first, at most most of them.
func (s *Store) List(query string, most int) []File {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.load()
	query = strings.ToLower(query)
	out := []File{}
	for path, l := range s.files {
		if len(l) == 0 || !strings.Contains(strings.ToLower(path), query) {
			continue
		}
		v := slices.Clone(l)
		slices.Reverse(v)
		out = append(out, File{Path: path, Versions: v})
	}
	slices.SortFunc(out, func(a, b File) int {
		return cmp.Or(b.Versions[0].At.Compare(a.Versions[0].At), strings.Compare(a.Path, b.Path))
	})
	out = out[:min(len(out), most)]
	for i := range out {
		_, err := os.Lstat(out[i].Path)
		out[i].Gone = errors.Is(err, fs.ErrNotExist)
	}
	return out
}

// Find gives the version with this id.
func (s *Store) Find(id string) (Version, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.load()
	for _, l := range s.files {
		if i := slices.IndexFunc(l, func(v Version) bool { return v.ID == id }); i >= 0 {
			return l[i], true
		}
	}
	return Version{}, false
}

// Restore puts a version back where it was. What is there now is copied first, so this can be taken back too; when it
// can't be copied, nothing is changed.
func (s *Store) Restore(id string) error {
	v, ok := s.Find(id)
	if !ok {
		return errors.New("That version is no longer kept")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := os.MkdirAll(filepath.Dir(v.Path), 0o700); err != nil {
		return err
	}
	// Unpacked and checked before today's file is copied, as making room for that copy may drop the one asked for.
	in, err := os.Open(s.blob(v.sum))
	if err != nil {
		return errors.New("That version is no longer kept")
	}
	defer in.Close()
	z, err := gzip.NewReader(in)
	if err != nil {
		return errors.New("The kept copy is damaged, so nothing was changed")
	}
	tmp, err := os.CreateTemp(filepath.Dir(v.Path), "~$back-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	h := sha256.New()
	_, err = io.Copy(io.MultiWriter(tmp, h), io.LimitReader(z, s.Each+1))
	if err != nil || hex.EncodeToString(h.Sum(nil)) != v.sum {
		return errors.New("The kept copy is damaged, so nothing was changed")
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	// Today's file may go over the limit for this once: going back must be able to be taken back.
	if _, err := s.keep(v.Path, s.All+s.Each); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return errors.New("Today's " + filepath.Base(v.Path) + " could not be copied first, so nothing was changed: " + err.Error())
	}
	if err := os.Rename(tmp.Name(), v.Path); err != nil {
		return errors.New(filepath.Base(v.Path) + " is open in a program or can't be written. Close it and ask again")
	}
	return nil
}

// Skip says whether a file or folder of this name is left alone: hidden ones, what programs write for themselves, and
// what is half written.
func Skip(name string, dir bool) bool {
	n := strings.ToLower(name)
	if strings.HasPrefix(n, ".") || strings.HasPrefix(n, "~$") {
		return true
	}
	if dir {
		return slices.Contains([]string{"node_modules", "appdata", "$recycle.bin", "system volume information", "__pycache__"}, n)
	}
	return slices.Contains([]string{".tmp", ".crdownload", ".part", ".lock"}, filepath.Ext(n)) || n == "desktop.ini" || n == "thumbs.db"
}

// Left is what a scan could not keep.
type Left struct {
	Large, Full, Unread int
}

// Scan keeps every file under the folders that has changed since its newest copy. away says which files are not here to be
// read, such as ones that are only in a cloud drive.
func (s *Store) Scan(folders []string, away func(fs.FileInfo) bool, stop func() bool) (left Left) {
	for _, root := range folders {
		filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			switch {
			case stop != nil && stop():
				return filepath.SkipAll
			case err != nil:
				left.Unread++
				return nil
			case path != root && Skip(d.Name(), d.IsDir()):
				if d.IsDir() {
					return filepath.SkipDir
				}
				return nil
			case !d.Type().IsRegular():
				return nil
			}
			if i, err := d.Info(); err != nil || away != nil && away(i) {
				return nil
			}
			switch _, err := s.Keep(path); {
			case errors.Is(err, ErrLarge):
				left.Large++
			case errors.Is(err, ErrFull):
				left.Full++
			case err != nil:
				left.Unread++
			}
			return nil
		})
	}
	return left
}

// Clear removes every copy and the record of them.
func (s *Store) Clear() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.files = nil
	return cmp.Or(history.Clear(s.Dir), os.RemoveAll(filepath.Join(s.Dir, "objects")))
}
