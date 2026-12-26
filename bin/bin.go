// Package bin reads Windows' Recycle Bin and puts things back from it.
//
// Every deleted thing is a pair in <drive>:\$Recycle.Bin\<user>: $R… is the thing itself, $I… says where it was.
package bin

import (
	"encoding/binary"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode/utf16"
)

// Item is one deleted file or folder.
type Item struct {
	ID     string `json:"id"` // the pair's own name, with its drive
	Name   string `json:"name"`
	From   string `json:"from"` // the folder it was in
	Size   int64  `json:"size"`
	Time   int64  `json:"time"` // when it was deleted
	Folder bool   `json:"folder,omitempty"`
	dir    string // the bin it lies in
	tail   string // what follows $I and $R
}

func (i Item) thing() string { return filepath.Join(i.dir, "$R"+i.tail) }
func (i Item) note() string  { return filepath.Join(i.dir, "$I"+i.tail) }

// Was is the full path it had.
func (i Item) Was() string { return i.From + `\` + i.Name }

var ErrGone = errors.New("It is not in the Recycle Bin any more")

// parse reads a $I file: a version, the size, the time of deletion and the old path.
func parse(b []byte) (path string, size, ms int64, ok bool) {
	if len(b) < 28 {
		return
	}
	size = int64(binary.LittleEndian.Uint64(b[8:]))
	ms = int64(binary.LittleEndian.Uint64(b[16:]))/10000 - 11644473600000
	text := b[24:]
	switch binary.LittleEndian.Uint64(b) {
	case 1: // before Windows 10: always 260 letters
	case 2:
		n := int(binary.LittleEndian.Uint32(text))
		if text = text[4:]; n < 1 || n > 33000 || len(text) < n*2 {
			return
		}
		text = text[:n*2]
	default:
		return
	}
	var u []uint16
	for ; len(text) >= 2; text = text[2:] {
		c := binary.LittleEndian.Uint16(text)
		if c == 0 {
			break
		}
		u = append(u, c)
	}
	path = string(utf16.Decode(u))
	return path, size, ms, len(path) > 3 && path[1] == ':' && path[2] == '\\'
}

// List reads the bins, newest first. bins are the user's own folders in $Recycle.Bin, one for each drive.
func List(bins []string) []Item {
	l := []Item{}
	for _, d := range bins {
		es, _ := os.ReadDir(d)
		for _, e := range es {
			tail, ok := strings.CutPrefix(e.Name(), "$I")
			if !ok || e.IsDir() {
				continue
			}
			i := Item{dir: d, tail: tail, ID: filepath.VolumeName(d) + e.Name()}
			b, err := os.ReadFile(i.note())
			if err != nil || len(b) > 1<<17 {
				continue
			}
			p, size, at, ok := parse(b)
			if !ok {
				continue
			}
			s, err := os.Lstat(i.thing())
			if err != nil {
				continue // Windows sometimes leaves a note behind
			}
			cut := strings.LastIndex(p, `\`)
			i.From, i.Name, i.Size, i.Time, i.Folder = p[:cut], p[cut+1:], size, at, s.IsDir()
			if i.Name == "" {
				continue
			}
			l = append(l, i)
		}
	}
	slices.SortStableFunc(l, func(a, b Item) int { return int(max(-1, min(1, b.Time-a.Time))) })
	return l
}

// Pick finds the items with these ids.
func Pick(l []Item, ids []string) ([]Item, error) {
	var out []Item
	for _, id := range ids {
		i := slices.IndexFunc(l, func(x Item) bool { return x.ID == id })
		if i < 0 {
			return nil, ErrGone
		}
		out = append(out, l[i])
	}
	return out, nil
}

// Back puts one thing where it was. free gives a name nothing has yet, for when its old one is taken.
func Back(i Item, free func(dir, base, ext string) string) (string, error) {
	if _, err := os.Lstat(i.thing()); err != nil {
		return "", ErrGone
	}
	dir := i.From
	if len(dir) == 2 {
		dir += `\`
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", errors.New("The folder it was in can't be made again")
	}
	to := filepath.Join(dir, i.Name)
	if _, err := os.Lstat(to); !errors.Is(err, fs.ErrNotExist) {
		ext := filepath.Ext(i.Name)
		if i.Folder || ext == i.Name {
			ext = ""
		}
		to = free(dir, strings.TrimSuffix(i.Name, ext), ext)
	}
	if os.Rename(i.thing(), to) != nil {
		return "", errors.New("Windows did not let Duskgrass put it back")
	}
	os.Remove(i.note())
	return to, nil
}

// Destroy deletes these for good, and nothing else.
func Destroy(l []Item) (left int) {
	for _, i := range l {
		if err := os.RemoveAll(i.thing()); err != nil {
			filepath.WalkDir(i.thing(), func(p string, d fs.DirEntry, _ error) error { // write-protected files refuse at first
				os.Chmod(p, 0o666)
				return nil
			})
			if os.RemoveAll(i.thing()) != nil {
				left++
				continue
			}
		}
		os.Remove(i.note())
	}
	return left
}

// Since finds what was deleted from these paths at or after t.
func Since(l []Item, paths []string, t time.Time) (out []Item) {
	for _, p := range paths {
		i := slices.IndexFunc(l, func(x Item) bool { return x.Time >= t.UnixMilli()-2000 && strings.EqualFold(x.Was(), p) })
		if i >= 0 {
			out = append(out, l[i])
		}
	}
	return out
}
