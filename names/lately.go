package names

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// The names are read again only now and then, so a file saved a moment ago would not be found. Windows is asked to say
// what is new in the person's own folders, and those few names are searched beside the rest.

const mostLately = 500

// saw keeps one new path under root, unless a full reading would leave it out.
func (f *Finder) saw(root, path string) {
	rel, err := filepath.Rel(root, path)
	if err != nil || rel == "." || strings.HasPrefix(rel, "..") {
		return
	}
	for _, part := range strings.Split(rel, string(filepath.Separator)) {
		if skip(part) {
			return
		}
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.lately = append(slices.DeleteFunc(f.lately, func(p string) bool { return p == path }), path)
	if len(f.lately) > mostLately {
		f.lately = slices.Delete(f.lately, 0, len(f.lately)-mostLately)
	}
}

// watching begins to listen on each of the folders once.
func (f *Finder) watching(roots []string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, r := range outer(roots) {
		if !f.watched[key(r)] {
			if f.watched == nil {
				f.watched = map[string]bool{}
			}
			f.watched[key(r)] = watch(r, func(path string) { f.saw(r, path) })
		}
	}
}

// recent is a list of the new names that are still there, to be searched like any other.
func (f *Finder) recent() *list {
	f.mu.Lock()
	paths := slices.Clone(f.lately)
	f.mu.Unlock()
	l, in := &list{}, map[string]int32{}
	for _, p := range paths {
		i, err := os.Lstat(p)
		if err != nil || !i.IsDir() && !i.Mode().IsRegular() {
			continue
		}
		dir := filepath.Dir(p)
		d, ok := in[dir]
		if !ok {
			d = l.add(dir, -1, 0, true)
			in[dir] = d
		}
		l.add(filepath.Base(p), d, i.ModTime().Unix(), i.IsDir())
	}
	return l
}

// once drops a file that was found both among the new names and in the last reading.
func once(found []File) []File {
	seen := map[string]bool{}
	return slices.DeleteFunc(found, func(x File) bool {
		k := key(filepath.Join(x.Dir, x.Name))
		was := seen[k]
		seen[k] = true
		return was
	})
}
